# Installation and first start

Use the `v1.0.8` release packages and checksums from the project release. The combined package is recommended when preparing a portable collection for several computers.


The combined user ZIP contains exactly five launchers and README.txt. Each individual ZIP contains its launcher and README.txt. Setup instructions appear first in README.txt; complete offline licence notices follow in the same file. Full technical/source documentation remains in the source archive. Verify compact downloads with SHA256SUMS.

## Keep all launchers together

Download `CarryOnDrive-all-platforms.zip` to carry all five launchers. Extract it and copy its contents to the USB root or one internal folder, keeping every launcher beside the same `CarryOnData` folder. This lets you switch computers without preparing another library. Open only the launcher matching the current computer. The standard Mac, Windows x64 and Linux launchers include their matching E5 indexing runtime; prepare the shared model before going offline. Chat engines and models are separate choices.

For a USB drive shared across Mac, Windows and Linux, use **exFAT**. Formatting erases existing files, so back up what you want to keep before formatting. Internal storage can keep its existing file system. FAT32 is unsuitable for files larger than 4 GB.

Prefer an internal SSD or an external USB 3.x SSD for AI/indexing. Good USB 3.x flash drives can work; compare measured sustained read and write speeds. Slow USB 2.0 drives, basic promotional sticks and slow memory cards are poor choices for large libraries or AI. The USB version printed on a device does not establish its actual speed, and fast storage cannot compensate for limited CPU/RAM.

## Individual targets

| Your computer | ZIP | Launcher inside the extracted folder |
|---|---|---|
| Mac with Apple Silicon or Intel | `CarryOnDrive-macos-universal.zip` | `Start macOS` |
| Windows x64 | `CarryOnDrive-windows-x64.zip` | `Start Windows.exe` |
| Windows ARM64, experimental | `CarryOnDrive-windows-arm64.zip` | `Start Windows ARM64.exe` |
| Linux x64 | `CarryOnDrive-linux-x64.zip` | `Start Linux x64` |
| Linux ARM64 | `CarryOnDrive-linux-arm64.zip` | `Start Linux ARM64` |

These are the platform-specific asset names; the combined package includes every launcher. The published release notes must confirm the final names, supported system versions and remaining platform limitations. macOS Intel tests through Rosetta do not replace testing on an Intel Mac. See [known limitations](KNOWN-LIMITATIONS.md) and the [platform test record](PLATFORM-STATUS.md).

## Prepare a folder or drive

1. Download the ZIP for your computer from the project's published GitHub release. Compare its SHA-256 with the checksum published for that exact asset.
2. Extract the complete ZIP into a writable folder on your computer or external drive. Run the extracted launcher, not a file inside the ZIP.
3. Keep the launcher and `CarryOnData` together. If preparing for several computers, put their launchers beside the same data folder.
4. Open the appropriate launcher. It starts a local service and opens your default browser. Keep its process or terminal window running while using CarryOnDrive.

Operating-system security and execution permissions still apply. The current Mac launcher is ad-hoc signed, not Apple-notarized. Verify the source and follow the operating system's normal approval process for a trusted download; do not disable system security to force a blocked file to run. On Linux, the drive must allow executable files. If the launcher cannot run, use a suitable writable/executable location and consult the release notes.

## Reopen the browser

The normal launcher prints the local browser address in its terminal window. If you close the tab, open that address again using the same browser profile, with browser storage enabled. No session key needs to be copied from the terminal.

Keep the launcher window running. Its existing idle shutdown still applies: after roughly two minutes without browser activity, the service can stop. Once stopped, start the launcher again and use its new address. The link is local to this computer, not a way to connect from another device.

Reopening uses a five-minute resume cache in that browser profile, isolated by the exact local address including its port. Successful status requests refresh the cache while the app is active; it can survive closing and reopening the same profile. A different browser/profile or a stopped/restarted launcher does not inherit that access. Explicit app shutdown and failed startup clear the cached access.

## Choose your collection

The first-start wizard separates interface language, preferred content languages and countries. You can postpone optional setup.

- Choose **Always offline** before saving if you do not want source connections. Automatic connection can otherwise contact catalog providers during preparation.
- Select profiles or individual sources. Review the additional download space, dependencies and expected free space.
- Add maps at the detail level you need. The world overview is optional.
- Local AI is optional. Check platform compatibility, download size, estimated model RAM and recommended total RAM. MLX options require Apple Silicon; compatible GGUF runtimes serve other supported targets.
- Start only the downloads you choose. Let required readers/runtimes and content finish downloading and verifying before disconnecting.

There is no preinstalled Wikipedia, emergency-document collection, map data, model or external software bundle. A catalog entry means available to download, not already on your drive.

## Set up optional AI

Use **Settings → Local AI**, the first-start model choices, or **Content management → AI → CarryOnDrive models**. Choose a compatible language model; required software is added through the normal download queue. Settings uses the current computer's engine. Portable preparation can retain choices for other computers without running their binaries.

For semantic library indexing, open **AI index** and download the shared **Multilingual E5-small INT8** model. The standard Mac, Windows x64 and Linux launchers already contain the E5 runtime and its minimal Node, reader and SQLite prerequisites. On those targets, first use prepares the included runtime locally; no runtime download is needed when you later start the matching launcher offline. The universal Mac launcher includes both Mac architectures. The experimental Windows ARM64 launcher has no compatible built-in chat or E5-indexing runtime and has not received native execution acceptance.

The model is downloaded directly from the official `intfloat/multilingual-e5-small` author repository at an immutable revision, with individual file checksums. **One model download works on every supported OS.** You do not need E5 ZIPs or manually copied model files from GitHub. Correct existing model files are reused without a new download or reindex.

Portable setup can also download the unchanged, pinned Microsoft Visual C++ installer **directly from Microsoft**, including while preparing on macOS or Linux. Windows offers explicit installation from the prepared copy when required. Microsoft’s normal signature/trust checks, EULA and UAC approval still apply; preparing the file does not install it or execute it on another OS. The Microsoft installer is not redistributed inside the launchers.

Existing Nomic indexes and partial jobs keep their own compatible model and legacy runtime choices. Apple Silicon Ollama MLX chat, other chat engines/models and the separate Intel Mac GGUF engine also retain their explicit setup choices; E5 runtime inclusion does not bundle all chat software.

Downloads can be paused/resumed, and files are checked before activation. Incomplete files are not treated as installed. Review model/download and working-space requirements before starting. On a read-only drive, downloading or changing the index is disabled. See [E5 provenance](../tools/ai-index/E5-SOURCES.md) for pinned source and licence details.

## Prepare standalone AI programs and models

Open **Content management → AI**. The three tabs distinguish models used inside CarryOnDrive from software and models to install separately:

- **CarryOnDrive models** prepares compatible models for the built-in chat/library function. The active/default model is selected in existing AI settings.
- **AI programs** lists standalone engines, including llama.cpp, KoboldCpp, whisper.cpp, Piper and Sherpa-ONNX. Expand a row, choose individual variants or select all available complete platforms for that engine. Engines and models are independent selections.
- **Separate models** searches source catalogues for language, speech-recognition and text-to-speech models. Submit a keyword to query the source. **Most downloaded** is the default order; **Trending** is separate. Model compatibility and additional filters help narrow the results.

Several variants can be selected together. Review the download plan, then add it to the normal queue. Required dependencies, available model cards and offline installation instructions are included. Shared files count once, and compatible model files also share storage with CarryOnDrive's built-in AI. The waiting list starts collapsed; expand it to inspect a long queue while keeping the active download controls accessible.

Only variants whose completeness can be established are shown by default. Optional uncertain/incomplete variants have warnings. Compatibility is based on upstream documentation; downloading another platform's package does not execute or validate it on that operating system. Follow the saved installation guide on the intended computer. Android and image-generation packages are outside this AI catalogue.

Downloads are pinned to fixed release assets or immutable model revisions, with size/checksum and supported archive checks before activation. Upstream can still remove a file. Moving nightly/daily aliases and expiring build artifacts are excluded. All selected files and dependencies must finish before going offline.

## Keep existing indexes or rebuild selected sources

New sources use E5-small by default. Existing Nomic indexes remain searchable, and existing Nomic partial jobs resume with their original model and checkpoints. There is no automatic full reindex after updating.

To rebuild existing sources with E5-small, open **AI index → Reindex existing sources**. The language filter starts with non-English sources; changing it does not clear choices you made in another language. Select individual sources or explicitly select one language, confirm the choices, then start/resume indexing. English indexes can be left alone if search already works well. The comparison mainly tested Dutch; equal retrieval quality across all content languages has not been established.

Already queued E5 rebuilds appear checked with their status and cannot be submitted twice. Ordinary Nomic queue entries remain distinguishable; failed rebuilds can be retried. The normal queue retains unrelated selections.

A rebuild uses a separate E5 index. The old index remains usable while its replacement is incomplete; the source documents do not need downloading again. Keep extra disk space available for both indexes. E5-small targets computers with 8 GB total RAM, but the complete app, browser and chosen chat model must also fit. See the [memory and platform limits](KNOWN-LIMITATIONS.md).

The E5 notice and the “Why index?” explanation can each be dismissed permanently for this library. Dismissing an explanation does not remove the indexing queue or the reindex controls.

## Reading indexing-time estimates

The active source shows measured throughput when available. Queue and library summaries show one rounded, approximate duration, with days as the largest unit. Once enough work has been measured on this computer/backend, other sources can receive provisional estimates. For another format, measured passage throughput is combined with that format’s own work-size estimate. Early in a session the app may show “Measuring speed…” until it has enough evidence. Estimates improve as indexing progresses and are not performance promises. Genuinely long forecasts are not capped.

## Before going offline

Open a few important documents and map areas, try ordinary search, and test the chosen AI model if you intend to use it. If using radio tools or software installers, check their hardware/browser/dependency requirements separately. Copying an installer is not proof that it will install offline on a particular computer.

Use the explicit shutdown action and wait for the launcher to exit before ejecting the drive through the operating system. Move the entire folder when moving the library. Do not unplug it during downloads, verification or writes.

A generated `CarryOnData/START-HERE.html` provides relative links to saved material without the launcher. Specialized files still need their own reader. This guide reflects the last successful writable update; reopen CarryOnDrive after manual changes.

## Updating an existing installation

Close every session first. Keep a complete backup of the existing launchers and a separate backup of important user data. Follow the published release's replacement instructions; do not overwrite or delete `CarryOnData` as part of replacing a launcher.

After replacement, verify the release checksums and test startup with the existing library. Do not copy release assets from an unknown source or substitute a plan identity for an asset checksum.

## Application update notifications

From v1.0.4, the app checks official release metadata once per launch in the background after confirming an internet connection. Disable **Automatically check for app updates** in Settings to opt out. Always offline prevents the request. The notification links to the official release; updating is manual and keeps CarryOnData. Older launchers need this one manual update before they can show future notifications. No chats, documents, catalogue or personal settings are sent by this metadata request.

## Windows Kiwix and E5 prerequisite

The Windows x64 Kiwix reader and E5 CPU runtime need Microsoft Visual C++ v14 x64. If it is missing, CarryOnDrive offers **Install Microsoft Visual C++** beside the reader or in the AI-index setup. Use the prepared installer on the drive, or connect to download it directly from Microsoft, then complete Microsoft's normal licence/Windows permission prompts. CarryOnDrive checks the exact file and native signature; a prepared installer can be used without internet. It does not silently install the runtime or include it in our release packages. After installation it checks again; restart Windows if requested. No library download or reindex is needed. See [Microsoft's documentation](https://learn.microsoft.com/en-us/cpp/windows/latest-supported-vc-redist/).

## App-update notifications

Choose **Skip this version** to stop automatic reminders for the offered launcher version. The choice is saved on the portable drive and remains after restart; it does not turn off automatic checks. A newer version can be shown again. The skipped version’s download remains available on the Updates page. Automatic checking can also be disabled separately in Settings.
