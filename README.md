# 📚✨ Manual Library Downloader ✨📚

> 👋 **Welcome!** Whether you're fixing a 40-year-old lathe, learning electronics, or just curious, you're in the right place.

This small Go program downloads PDF manuals from [Igor's index of metalworking and electrical manuals](https://manuals.chudov.com/) and saves them to your computer.

## 🧭 Contents

1. 💛 Please read first
2. 🌍 What is this collection?
3. 🙋 Who can benefit?
4. ⭐ Front-page highlights
5. 🚀 Getting started
6. 🔍 How it works
7. 📖 Getting value from a manual
8. 🦺 Safety and fair use
9. 🩹 Troubleshooting
10. 🤝 Contributing

---

## 💛 Please read first

The collection is one person's work, served from a **home DSL connection**. The owner welcomes downloads but asks visitors **not to download everything**, only what they need.

✅ Pick the folder you need.
✅ Keep the delay between requests.
❌ Don't run it on the whole site, even though the program does that unless you change its start address.

---

## 🌍 What is this collection?

A personal library of manuals, some of them hard to find. It includes user manuals, service manuals, parts lists, brochures, datasheets and handbooks.

📊 **At a glance** (front page, 27 December 2026):

- 🗂️ **101** topic folders
- 📄 Hundreds of PDFs listed directly on the front page, plus more inside the folders
- 🏭 Topics from machine tools and welding to trucks, generators and electronics
- 📡 An [RSS feed](https://manuals.chudov.com/rss.xml) for news about the page

---

## 🙋 Who can benefit?

**Anyone** who owns, repairs, studies or wonders about equipment.

| You are...                 | You can...                                     | Try                                         |
| -------------------------- | ---------------------------------------------- | ------------------------------------------- |
| 🎓 A student               | See how real machines are built and documented | Fundamentals Of Machine Tools, NEETS        |
| 🔧 A repair technician     | Find part numbers and service steps            | Detroit Diesel, Onan                        |
| 🏠 A homeowner             | Look up a pump, compressor or generator        | Zoeller M137, Campbell Hausfeld             |
| 🛠️ A hobby machinist       | Set up and maintain a used machine             | Bridgeport, Clausing, South Bend lathe book |
| 🔥 A welder                | Compare processes and filler materials         | Welding, Miller, Lincoln                    |
| 🚛 A driver                | Study vehicle and trucking material            | Trucking, Freightliner                      |
| ♻️ A repair-café volunteer | Keep old equipment out of the scrap pile       | Anything on your bench!                     |
| 👩‍🏫 A teacher               | Show students real technical writing           | Speeds and Feeds                            |

### 🌱 Why it matters

- 💰 **Save money** by maintaining what you already own.
- ♻️ **Reduce waste** by repairing instead of replacing.
- 🧠 **Build skills** with original technical material.
- 🕰️ **Preserve knowledge** about equipment that may be out of production.
- 🤲 **Help neighbours** by looking things up for them.

### 🏔️ Far from the manufacturer?

Where a dealer or service centre is hard to reach, a saved PDF works offline and can be printed for the workshop.

---

## ⭐ Front-page highlights

These sit at the top level of the site.

| 📄 Document                                                                                        | 💡 Useful for              |
| -------------------------------------------------------------------------------------------------- | -------------------------- |
| [South Bend first-year lathe book](https://manuals.chudov.com/First-Year-Lathe-Book.SouthBend.pdf) | Learning the lathe         |
| [Drill and tap table](https://manuals.chudov.com/Drill-Tap-Table.pdf)                              | Choosing a drill size      |
| [Basic bearing dimensions](https://manuals.chudov.com/Basic-Bearing-Dimensions.pdf)                | Identifying bearings       |
| [Electric motors](https://manuals.chudov.com/ElectricMotors.pdf)                                   | Motor basics               |
| [Vickers hydraulics manual](https://manuals.chudov.com/Vickers-Industrial-Hydraulics-Manual.pdf)   | Understanding hydraulics   |
| [Rigging handbook](https://manuals.chudov.com/Rigging-Handbook.fm5-125.pdf)                        | Lifting and rigging study  |
| [Spark testing](https://manuals.chudov.com/Spark-Testing-for-Mystery-Metals.pdf)                   | Identifying unknown metals |
| [Miller stick handbook](https://manuals.chudov.com/Miller-Stick-Handbook.pdf)                      | Stick welding              |

---

## 🚀 Getting started

**1️⃣ Install Go** 1.21 or newer from [go.dev](https://go.dev/dl/). No extra libraries are needed.

**2️⃣ Save the program** as `main.go`.

**3️⃣ Choose what to download.** Open `main.go` and set the two values near the top:

```go
startAddress    = "https://manuals.chudov.com/Kinney/"
outputDirectory = "PDFs/Kinney"
```

⚠️ As shipped, `startAddress` is the whole site, so change it **before** you run.

**4️⃣ Run it:**

```bash
go run main.go
```

💡 Need just one front-page file? Click it in your browser instead.

---

## 🔍 How it works

1. 🌐 Reads a folder page.
2. 🔗 Collects `.pdf` links and child folders.
3. 🚧 Stays within the starting address.
4. 📥 Downloads one file at a time.
5. 🔏 Checks for the PDF signature.
6. 🧩 Writes a `.part` file, then renames it when finished.
7. ⏭️ Skips PDFs you already have.
8. 🔁 Tries temporary failures up to three times.
9. 📝 Logs progress and lists failures at the end.

---

## 📖 Getting value from a manual

- 🏷️ Match the **model and serial number** on your equipment.
- 📑 Start with the contents page and safety section.
- 🔎 Search for part numbers and error codes (scanned pages may not be searchable).
- 🖨️ Print the pages you need for the bench.
- ✍️ Keep a note of what you changed or replaced.

---

## 🦺 Safety and fair use

- ⚠️ Some documents are old. Check current standards and the manufacturer's latest guidance.
- ⚡ Get qualified help for mains electricity, lifting, pressure and fuel systems.
- ©️ Manuals may belong to their publishers. Use them for yourself and check the rights before sharing or selling.
- 🙏 This project is independent and not run by the site's owner.

---

## 🩹 Troubleshooting

| 😕 Problem                                 | ✅ What to do                                               |
| ------------------------------------------ | ----------------------------------------------------------- |
| Some items failed                          | Run the same command again                                  |
| Stopped with Ctrl+C                        | Run again; finished files are skipped                       |
| A file is missing                          | Search the log for `ignoring external or repeated link`     |
| `start must be a full address ending in /` | Add the trailing slash to `startAddress`                    |
| `not a PDF`                                | The server sent something else; check the link in a browser |

---

## 🤝 Contributing

Ideas, bug reports and kind words are welcome! 🌟 You can help by improving these instructions, reporting broken links, or showing a friend how to find the manual they need.

**Happy fixing, learning and making!** 🛠️📚💛
