// Command main downloads every PDF from manuals.chudov.com and its category folders.
package main // The entry package of an executable program.

import ( // Only the standard library is needed.
	"bytes"         // Searches byte slices for the PDF signature.
	"context"       // Carries cancellation and timeouts.
	"errors"        // Inspects wrapped errors.
	"flag"          // Parses command line options.
	"fmt"           // Formats error messages.
	"hash/fnv"      // Builds short hashes for colliding file names.
	"html"          // Decodes HTML entities inside links.
	"io"            // Streams response bodies.
	"log/slog"      // Writes structured, leveled logs.
	"net"           // Configures the connection timeout.
	"net/http"      // Performs web requests.
	"net/url"       // Parses and resolves addresses.
	"os"            // Works with files and the console.
	"os/signal"     // Catches Ctrl+C.
	"path"          // Handles extensions in slash separated paths.
	"path/filepath" // Builds operating system file paths.
	"regexp"        // Finds links in HTML.
	"strings"       // Manipulates text.
	"syscall"       // Names the termination signal.
	"time"          // Defines durations.
) // End of the imports.

const ( // Fixed settings for the program.
	defaultStartAddress    = "https://manuals.chudov.com/"                                                                                    // First page to visit.
	userAgent              = "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/150.0.0.0 Safari/537.36" // Requested browser identity.
	connectTimeout         = 30 * time.Second                                                                                                 // Limit for connecting and for the TLS handshake.
	responseHeaderTimeout  = 60 * time.Second                                                                                                 // Limit for the server to start answering.
	stallTimeout           = 60 * time.Second                                                                                                 // Limit for a transfer that stops sending data.
	pageTimeout            = 2 * time.Minute                                                                                                  // Total limit for one folder page.
	documentTimeout        = 2 * time.Hour                                                                                                    // Total limit for one PDF on a slow line.
	maximumAttempts        = 3                                                                                                                // Tries per address.
	maximumPageBytes       = 10 << 20                                                                                                         // Largest accepted HTML page (10 MiB).
	maximumRedirects       = 10                                                                                                               // Longest accepted redirect chain.
	signatureSearchLength  = 1024                                                                                                             // A PDF signature must appear this early.
	temporaryFileExtension = ".part"                                                                                                          // Marks an unfinished download.
) // End of the constants.

var linkPattern = regexp.MustCompile(`(?is)<a\s[^>]*?href\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`) // Captures the target of each anchor tag.

var unsafeCharacters = regexp.MustCompile(`[<>:"|?*\x00-\x1f]`) // Characters that some file systems reject.

type responseConsumer interface { // Anything that can process a successful response.
	consume(response *http.Response, body io.Reader) error // Reads the body and uses it.
} // End of responseConsumer.

type temporaryError struct { // Marks a failure that is worth retrying.
	cause error // The underlying failure.
} // End of temporaryError.

func (failure temporaryError) Error() string { return failure.cause.Error() } // Makes temporaryError an error.

func (failure temporaryError) Unwrap() error { return failure.cause } // Exposes the cause to the errors package.

type pageConsumer struct { // Keeps an HTML page in memory, never on disk.
	content      []byte   // The page text.
	finalAddress *url.URL // The address after redirects.
} // End of pageConsumer.

func (page *pageConsumer) consume(response *http.Response, body io.Reader) error { // Reads one folder page.
	contentType := response.Header.Get("Content-Type")           // Ask what the server sent.
	if !strings.Contains(strings.ToLower(contentType), "html") { // Only HTML can contain links.
		return fmt.Errorf("expected an HTML page, received %q", contentType) // Report the surprise.
	} // End of the type check.
	content, problem := io.ReadAll(io.LimitReader(body, maximumPageBytes+1)) // Read with a size limit.
	if problem != nil {                                                      // The transfer failed.
		return problem // Pass the failure up.
	} // End of the read check.
	if len(content) > maximumPageBytes { // The page was cut off by the limit.
		return errors.New("page is larger than the allowed size") // Refuse a partial page.
	} // End of the size check.
	page.content = content                   // Remember the text.
	page.finalAddress = response.Request.URL // Remember the base for relative links.
	return nil                               // The page was read.
} // End of consume for pages.

type documentConsumer struct { // Saves a PDF to disk.
	destination string // Final file path.
} // End of documentConsumer.

func (document documentConsumer) consume(response *http.Response, body io.Reader) (result error) { // Saves one PDF safely.
	header := make([]byte, signatureSearchLength)      // Space for the start of the file.
	headerLength, problem := io.ReadFull(body, header) // Read the start of the file.
	switch {                                           // Decide whether the read is usable.
	case problem == nil, errors.Is(problem, io.EOF): // A full header, or an empty body.
	case errors.Is(problem, io.ErrUnexpectedEOF) && !errors.As(problem, new(temporaryError)): // A file shorter than the buffer.
	default: // The network failed.
		return problem // Pass the failure up.
	} // End of the read decision.
	header = header[:headerLength]                // Keep only the bytes received.
	if !bytes.Contains(header, []byte("%PDF-")) { // HTML error pages lack this signature.
		return fmt.Errorf("not a PDF (content type %q)", response.Header.Get("Content-Type")) // Do not save it.
	} // End of the signature check.
	if problem = os.MkdirAll(filepath.Dir(document.destination), 0o755); problem != nil { // Create the category folder.
		return problem // The folder could not be made.
	} // End of the folder check.
	temporaryPath := document.destination + temporaryFileExtension // Write to a side file first.
	file, problem := os.Create(temporaryPath)                      // Create or overwrite the side file.
	if problem != nil {                                            // Creation failed.
		return problem // Pass the failure up.
	} // End of the creation check.
	defer func() { // Clean up however the function ends.
		if result != nil { // Something failed.
			file.Close()             // Release the file (harmless if already closed).
			os.Remove(temporaryPath) // Delete the partial data.
		} // End of the failure cleanup.
	}() // Register the cleanup.
	if _, problem = file.Write(header); problem != nil { // Write the start of the file.
		return problem // The disk failed.
	} // End of the header write.
	if _, problem = io.Copy(file, body); problem != nil { // Stream the rest to disk.
		return problem // The network or disk failed.
	} // End of the copy.
	if problem = file.Close(); problem != nil { // Flush and close before renaming.
		return problem // The data may not be saved.
	} // End of the close check.
	return os.Rename(temporaryPath, document.destination) // Publish the finished file.
} // End of consume for documents.

type stallReader struct { // Wraps a body to detect silent connections.
	source io.Reader   // The real body.
	timer  *time.Timer // Cancels the request when it expires.
} // End of stallReader.

func (reader stallReader) Read(buffer []byte) (int, error) { // Reads and restarts the countdown.
	count, problem := reader.source.Read(buffer) // Read from the network.
	if count > 0 {                               // Data is still arriving.
		reader.timer.Reset(stallTimeout) // Restart the countdown.
	} // End of the progress check.
	if problem != nil && problem != io.EOF { // A real network failure.
		problem = temporaryError{problem} // Allow a retry.
	} // End of the failure check.
	return count, problem // Report what was read.
} // End of Read.

type application struct { // Holds the state of one run.
	client          *http.Client      // Shared web client.
	logger          *slog.Logger      // Console logger.
	rootAddress     *url.URL          // Boundary of the crawl.
	outputDirectory string            // Where PDFs are stored.
	delay           time.Duration     // Pause before each request.
	seenDocuments   map[string]bool   // Removes duplicate PDF addresses.
	usedPaths       map[string]string // Detects file names that differ only by case.
	downloaded      int               // Count of new files.
	skipped         int               // Count of files already present.
	failed          []string          // Addresses that could not be processed.
} // End of application.

func (crawler *application) pause(runContext context.Context, duration time.Duration) error { // Waits unless cancelled.
	select { // Take whichever happens first.
	case <-runContext.Done(): // The user stopped the program.
		return runContext.Err() // Report the cancellation.
	case <-time.After(duration): // The wait finished.
		return nil // Continue.
	} // End of the select.
} // End of pause.

func (crawler *application) attemptFetch(runContext context.Context, address string, limit time.Duration, consumer responseConsumer) error { // Makes one request.
	if problem := crawler.pause(runContext, crawler.delay); problem != nil { // Be gentle with a home DSL server.
		return problem // Stop when cancelled.
	} // End of the pause.
	requestContext, cancel := context.WithTimeout(runContext, limit)                             // Enforce the total limit.
	defer cancel()                                                                               // Release the timer resources.
	request, problem := http.NewRequestWithContext(requestContext, http.MethodGet, address, nil) // Build the request.
	if problem != nil {                                                                          // The address is invalid.
		return problem // Retrying cannot help.
	} // End of the build check.
	request.Header.Set("User-Agent", userAgent)     // Send the requested identity.
	response, problem := crawler.client.Do(request) // Send the request.
	if problem != nil {                             // No response arrived.
		return temporaryError{problem} // Network trouble may pass.
	} // End of the send check.
	defer response.Body.Close()             // Always release the connection.
	switch status := response.StatusCode; { // Classify the status.
	case status == http.StatusOK: // Success.
		timer := time.AfterFunc(stallTimeout, cancel)                                       // Start the silence countdown.
		defer timer.Stop()                                                                  // Stop it when finished.
		return consumer.consume(response, stallReader{source: response.Body, timer: timer}) // Process the body.
	case status == http.StatusRequestTimeout: // The server gave up waiting.
		fallthrough // Treat like the next case.
	case status == http.StatusTooManyRequests: // The server asked us to slow down.
		fallthrough // Treat like the next case.
	case status >= http.StatusInternalServerError: // The server had a problem.
		return temporaryError{fmt.Errorf("server returned %s", response.Status)} // Retry later.
	default: // Errors such as 404.
		return fmt.Errorf("server returned %s", response.Status) // Retrying cannot help.
	} // End of the status switch.
} // End of attemptFetch.

func (crawler *application) fetch(runContext context.Context, address string, limit time.Duration, consumer responseConsumer) error { // Requests with retries.
	attempt := 1      // Count the tries.
	var problem error // Holds the latest failure.
tryAgain: // Retry point.
	crawler.logger.Debug("requesting", "address", address, "attempt", attempt)                                             // Log the request.
	problem = crawler.attemptFetch(runContext, address, limit, consumer)                                                   // Try once.
	if problem != nil && runContext.Err() == nil && errors.As(problem, new(temporaryError)) && attempt < maximumAttempts { // Retry only temporary trouble.
		crawler.logger.Warn("temporary failure, will retry", "address", address, "error", problem)              // Explain the retry.
		if waitProblem := crawler.pause(runContext, time.Duration(attempt)*5*time.Second); waitProblem != nil { // Back off.
			return waitProblem // Stop when cancelled.
		} // End of the back off.
		attempt++     // Count the next try.
		goto tryAgain // Go around again.
	} // End of the retry check.
	return problem // Success or final failure.
} // End of fetch.

func (crawler *application) extractLinks(page *pageConsumer) (documents []string, folders []string) { // Sorts links on a page.
	seenOnPage := map[string]bool{}                                                     // Removes repeats on this page.
	for _, match := range linkPattern.FindAllStringSubmatch(string(page.content), -1) { // Visit every anchor.
		target := strings.TrimSpace(html.UnescapeString(match[1] + match[2] + match[3])) // Only one group is filled.
		reference, problem := url.Parse(target)                                          // Parse the link.
		if problem != nil {                                                              // The link is malformed.
			crawler.logger.Warn("ignoring bad link", "link", target, "error", problem) // Report it.
			continue                                                                   // Move to the next link.
		} // End of the parse check.
		address := page.finalAddress.ResolveReference(reference)                                                                                                                           // Make relative links absolute.
		address.Fragment, address.RawFragment = "", ""                                                                                                                                     // Fragments do not change the file.
		isInside := address.Scheme == crawler.rootAddress.Scheme && strings.EqualFold(address.Host, crawler.rootAddress.Host) && strings.HasPrefix(address.Path, crawler.rootAddress.Path) // Stay on this site.
		text := address.String()                                                                                                                                                           // Canonical text form.
		if !isInside || seenOnPage[text] {                                                                                                                                                 // Outside the site or already listed.
			crawler.logger.Debug("ignoring external or repeated link", "address", text) // Record the decision.
			continue                                                                    // Move to the next link.
		} // End of the boundary check.
		seenOnPage[text] = true // Remember this link.
		switch {                // Decide what kind of link it is.
		case strings.EqualFold(path.Ext(address.Path), ".pdf"): // A PDF in any letter case.
			documents = append(documents, text) // Queue the download.
		case address.RawQuery == "" && strings.HasSuffix(address.Path, "/") && strings.HasPrefix(address.Path, page.finalAddress.Path) && address.Path != page.finalAddress.Path: // A child folder.
			folders = append(folders, text) // Queue the visit.
		default: // HTML pages, images and other files.
			crawler.logger.Debug("not downloading", "address", text) // Record the skip.
		} // End of the kind switch.
	} // End of the link loop.
	return documents, folders // Hand back both lists.
} // End of extractLinks.

func (crawler *application) localPath(address string) (string, error) { // Maps an address to a safe file path.
	parsed, problem := url.Parse(address) // Split the address.
	if problem != nil {                   // The address is invalid.
		return "", problem // Report it.
	} // End of the parse check.
	relative := strings.TrimPrefix(parsed.EscapedPath(), crawler.rootAddress.EscapedPath()) // Drop the site prefix.
	parts := []string{crawler.outputDirectory}                                              // Start inside the output folder.
	for _, escaped := range strings.Split(relative, "/") {                                  // Check each path segment.
		segment, problem := url.PathUnescape(escaped)                                                                   // Decode characters such as %20.
		if problem != nil || segment == "" || segment == "." || segment == ".." || strings.ContainsAny(segment, `/\`) { // Block path escapes.
			return "", fmt.Errorf("unsafe path in %q", address) // Refuse the address.
		} // End of the safety check.
		parts = append(parts, unsafeCharacters.ReplaceAllString(segment, "_")) // Keep a clean name.
	} // End of the segment loop.
	destination := filepath.Join(parts...)                                 // Build the full path.
	key := strings.ToLower(destination)                                    // Some systems ignore letter case.
	if other, found := crawler.usedPaths[key]; found && other != address { // Another file has this name.
		hasher := fnv.New32a()                                                                                        // Create a small hash.
		hasher.Write([]byte(address))                                                                                 // Hash the unique address.
		extension := filepath.Ext(destination)                                                                        // Keep the extension.
		destination = fmt.Sprintf("%s-%08x%s", strings.TrimSuffix(destination, extension), hasher.Sum32(), extension) // Make it unique.
	} else { // The name is free.
		crawler.usedPaths[key] = address // Reserve it.
	} // End of the collision check.
	return destination, nil // Hand back the path.
} // End of localPath.

func isDownloaded(destination string) bool { // Checks for a finished PDF on disk.
	file, problem := os.Open(destination) // Try to open it.
	if problem != nil {                   // Usually it does not exist.
		return false // Download it.
	} // End of the open check.
	defer file.Close()                                     // Close when done.
	header := make([]byte, signatureSearchLength)          // Space for the start of the file.
	count, _ := io.ReadFull(file, header)                  // Short files are fine here.
	return bytes.Contains(header[:count], []byte("%PDF-")) // Empty or broken files are fetched again.
} // End of isDownloaded.

func (crawler *application) recordFailure(address string, problem error) { // Notes a failure and carries on.
	crawler.logger.Error("failed", "address", address, "error", problem) // Log it now.
	crawler.failed = append(crawler.failed, address)                     // Keep it for the summary.
} // End of recordFailure.

func (crawler *application) downloadAll(runContext context.Context, documents []string) { // Downloads one page's list, in order.
	for _, address := range documents { // One file at a time.
		if runContext.Err() != nil { // The user stopped the program.
			break // Leave the loop.
		} // End of the cancel check.
		if crawler.seenDocuments[address] { // Listed on an earlier page.
			continue // Skip the duplicate.
		} // End of the duplicate check.
		crawler.seenDocuments[address] = true              // Remember it.
		destination, problem := crawler.localPath(address) // Choose the file path.
		if problem != nil {                                // The path is unsafe.
			crawler.recordFailure(address, problem) // Note it.
			continue                                // Try the next file.
		} // End of the path check.
		if isDownloaded(destination) { // Already on disk.
			crawler.skipped++                                               // Count it.
			crawler.logger.Debug("already downloaded", "file", destination) // Log it.
			continue                                                        // Try the next file.
		} // End of the existing file check.
		if problem = crawler.fetch(runContext, address, documentTimeout, documentConsumer{destination}); problem != nil { // Download it.
			crawler.recordFailure(address, problem) // Note it.
			continue                                // Try the next file.
		} // End of the download check.
		crawler.downloaded++                                   // Count it.
		crawler.logger.Info("downloaded", "file", destination) // Log it.
	} // End of the document loop.
} // End of downloadAll.

func (crawler *application) run(runContext context.Context) error { // Visits folders breadth first.
	queue := []string{crawler.rootAddress.String()}                          // The start page goes first.
	visited := map[string]bool{crawler.rootAddress.String(): true}           // Prevents loops.
	for index := 0; index < len(queue) && runContext.Err() == nil; index++ { // The queue grows as folders appear.
		page := &pageConsumer{}                                                                    // Holds this page.
		if problem := crawler.fetch(runContext, queue[index], pageTimeout, page); problem != nil { // Read the page.
			crawler.recordFailure(queue[index], problem) // Note it.
			continue                                     // Visit the next folder.
		} // End of the page check.
		documents, folders := crawler.extractLinks(page)                                                                                        // Collect unique links.
		crawler.logger.Info("page scanned", "address", queue[index], "position", index+1, "documents", len(documents), "folders", len(folders)) // Log the totals.
		crawler.downloadAll(runContext, documents)                                                                                              // Finish this page before the next.
		for _, folder := range folders {                                                                                                        // Look at each subfolder.
			if !visited[folder] { // It is new.
				visited[folder] = true        // Mark it.
				queue = append(queue, folder) // Visit it later.
			} // End of the new folder check.
		} // End of the folder loop.
	} // End of the queue loop.
	crawler.logger.Info("summary", "downloaded", crawler.downloaded, "skipped", crawler.skipped, "failed", len(crawler.failed)) // Report the totals.
	for _, address := range crawler.failed {                                                                                    // List what went wrong.
		crawler.logger.Error("not processed", "address", address) // One line each.
	} // End of the failure list.
	if runContext.Err() != nil { // The run was cut short.
		return runContext.Err() // Report that.
	} // End of the cancel check.
	if len(crawler.failed) > 0 { // Some items failed.
		return fmt.Errorf("%d items failed, run again to retry them", len(crawler.failed)) // Report that.
	} // End of the failure check.
	return nil // Everything worked.
} // End of run.

func main() { // Program entry point.
	startAddress := flag.String("start", defaultStartAddress, "folder page to start from")           // Optional start page.
	outputDirectory := flag.String("output", "PDFs", "download folder")                              // Optional output folder.
	delay := flag.Duration("delay", 2*time.Second, "pause before each request")                      // Optional politeness delay.
	flag.Parse()                                                                                     // Read the options.
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})) // Log everything to the console.
	rootAddress, problem := url.Parse(*startAddress)                                                 // Parse the start page.
	if problem != nil || rootAddress.Host == "" || !strings.HasSuffix(rootAddress.Path, "/") {       // It must be a folder address.
		logger.Error("start must be a full address ending in /", "start", *startAddress) // Explain the mistake.
		os.Exit(2)                                                                       // Exit for bad usage.
	} // End of the start check.
	transport := http.DefaultTransport.(*http.Transport).Clone()                                          // Keep proxy support.
	transport.DialContext = (&net.Dialer{Timeout: connectTimeout, KeepAlive: connectTimeout}).DialContext // Limit connecting.
	transport.TLSHandshakeTimeout = connectTimeout                                                        // Limit the handshake.
	transport.ResponseHeaderTimeout = responseHeaderTimeout                                               // Limit waiting for an answer.
	client := &http.Client{                                                                               // Build the web client.
		Transport: transport, // Use the timeouts above.
		CheckRedirect: func(request *http.Request, previous []*http.Request) error { // Police redirects.
			if len(previous) >= maximumRedirects || request.URL.Scheme != rootAddress.Scheme || !strings.EqualFold(request.URL.Host, rootAddress.Host) { // Block loops and other sites.
				return fmt.Errorf("blocked redirect to %s", request.URL) // Refuse it.
			} // End of the redirect check.
			return nil // Follow it.
		}, // End of the redirect function.
	} // End of the client.
	crawler := &application{client: client, logger: logger, rootAddress: rootAddress, outputDirectory: *outputDirectory, delay: *delay, seenDocuments: map[string]bool{}, usedPaths: map[string]string{}} // Set up the state.
	runContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)                                                                                                         // Cancel on Ctrl+C.
	finished := make(chan error, 1)                                                                                                                                                                       // Receives the result.
	go func() { finished <- crawler.run(runContext) }()                                                                                                                                                   // One worker while main only waits.
	select {                                                                                                                                                                                              // Wait for the end or a signal.
	case problem = <-finished: // The work ended.
	case <-runContext.Done(): // A stop was requested.
		logger.Warn("stopping, please wait") // Tell the user.
		problem = <-finished                 // Let the worker clean up.
	} // End of the select.
	stop()              // Release the signal handler.
	if problem != nil { // The run did not fully succeed.
		logger.Error("finished with problems", "error", problem) // Say why.
		os.Exit(1)                                               // Signal failure to the shell.
	} // End of the result check.
	logger.Info("finished successfully") // Report success.
} // End of main.
