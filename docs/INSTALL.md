# Installation and first start

Use the `v1.0.4` release packages and checksums from the project release. The combined package is recommended when preparing a portable collection for several computers.


The combined user ZIP contains exactly four launchers and README.txt. Each individual ZIP contains its launcher and README.txt. Setup instructions appear first in README.txt; complete offline licence notices follow in the same file. Full technical/source documentation remains in the source archive. Verify compact downloads with SHA256SUMS-minimal.

## Keep all launchers together

Download `CarryOnDrive-all-platforms-minimal.zip` to carry all four launchers. Extract it and copy its contents to the USB root or one internal folder, keeping every launcher beside the same `CarryOnData` folder. This lets you switch computers without preparing another library. Open only the launcher matching the current computer; compatible AI runtimes/models must also be selected before you go offline.

For a USB drive shared across Mac, Windows and Linux, use **exFAT**. Formatting erases existing files, so back up what you want to keep before formatting. Internal storage can keep its existing file system. FAT32 is unsuitable for files larger than 4 GB.

Prefer an internal SSD or an external USB 3.x SSD for AI/indexing. Good USB 3.x flash drives can work; compare measured sustained read and write speeds. Slow USB 2.0 drives, basic promotional sticks and slow memory cards are poor choices for large libraries or AI. The USB version printed on a device does not establish its actual speed, and fast storage cannot compensate for limited CPU/RAM.

## Individual targets

| Your computer | ZIP | Launcher inside the extracted folder |
|---|---|---|
| Mac with Apple Silicon or Intel | `CarryOnDrive-macos-universal-minimal.zip` | `Start macOS` |
| Windows x64 | `CarryOnDrive-windows-x64-minimal.zip` | `Start Windows.exe` |
| Linux x64 | `CarryOnDrive-linux-x64-minimal.zip` | `Start Linux x64` |
| Linux ARM64 | `CarryOnDrive-linux-arm64-minimal.zip` | `Start Linux ARM64` |

These are the platform-specific asset names; the combined package includes every launcher. The published release notes must confirm the final names, supported system versions and remaining platform limitations. macOS Intel tests through Rosetta do not replace testing on an Intel Mac. See [known limitations](KNOWN-LIMITATIONS.md) and the [platform test record](PLATFORM-STATUS.md).

## Prepare a folder or drive

1. Download the ZIP for your computer from the project's published GitHub release. Compare its SHA-256 with the checksum published for that exact asset.
2. Extract the complete ZIP into a writable folder on your computer or external drive. Run the extracted launcher, not a file inside the ZIP.
3. Keep the launcher and `CarryOnData` together. If preparing for several computers, put their launchers beside the same data folder.
4. Open the appropriate launcher. It starts a local service and opens your default browser. Keep its process or terminal window running while using CarryOnDrive.

Operating-system security and execution permissions still apply. The current Mac launcher is not Apple-notarized. Verify the source and follow the operating system's normal approval process for a trusted download; do not disable system security to force a blocked file to run. On Linux, the drive must allow executable files. If the launcher cannot run, use a suitable writable/executable location and consult the release notes.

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

Use **Settings → Local AI**, the first-start model choices, or **Content management → Local AI**. Choose a compatible language model; required software is added through the normal download queue. Settings uses the current computer's engine. Portable preparation can retain choices for other computers without running their binaries.

For semantic library indexing, open **AI index** and explicitly download the required components before starting. The choices are:

- Indexing/Ollama runtimes for macOS ARM64, macOS x64, Linux x64, Linux ARM64 and Windows x64. On Apple Silicon this runtime also serves the Ollama MLX chat path.
- The separate Intel Mac GGUF/llama.cpp engine. Other GGUF engines keep their existing platform choices.
- **Nomic Embed Text v1.5**, one shared embedding-model choice reused across supported computers. It is separate from the language model that answers questions.

Review compressed download sizes and the additional working space needed for extraction. Shared requirements count once. Downloads can be paused/resumed; hashes and the exact runtime file manifest are checked before activation. Incomplete files are not treated as installed. Permanently cancelling Nomic removes its unfinished private partials while retaining verified shared files; a normal pause keeps resumable data.

Nothing in this setup downloads a model during a question, model warmup or index start. Missing components leave setup reachable and index start unavailable. Wait for verification to finish, then choose the sources to index. On a read-only drive, downloading or changing the index is disabled.

The runtime and embedding choices are not bundled into the empty base installer. Their component assets and corresponding-source archive are published in `v1.0.0-rc.1`; all seven public downloads were verified before activating this application's runtime definitions.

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

## Windows Kiwix prerequisite

The Windows x64 Kiwix reader needs the Microsoft Visual C++ v14 x64 runtime. If it is missing, CarryOnDrive offers **Install Microsoft Visual C++** beside the reader. Connect to the internet, click the button and complete Microsoft's normal licence/Windows permission prompts. The app downloads directly from Microsoft and checks the exact file and signature. It does not silently install the runtime or include it in our release packages. After installation it checks again; restart Windows if requested. No library download or reindex is needed. See [Microsoft's documentation](https://learn.microsoft.com/en-us/cpp/windows/latest-supported-vc-redist/).
