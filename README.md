# CarryOnDrive

**Keep Wikipedia, maps and practical guides available without internet.**

CarryOnDrive helps you prepare a portable library of reference material, maps, practical guides, useful software and optional local AI. Download what you need while connected, then use the saved material offline.

> **v1.0.8** adds a unified AI library for CarryOnDrive models, standalone AI programs and separate models. Search the source catalogue, select complete engine packages across platforms and keep long download queues collapsed. Existing material, models and indexes are kept. See the [changelog](CHANGELOG.md).

## Choose what you carry

Start with an empty library. Choose countries, content languages and one or more of twelve profiles, or select individual sources. Compact, Standard and Extended options help you balance detail and storage. Shared files count once, and selections stay selected while you change filters.

- **Read and search:** Kiwix reference collections, study books and your own supported documents, with links back to original articles and pages.
- **Optional local AI:** ask about saved material, inspect supporting passages, or chat without library sources. The standard Mac, Windows x64 and Linux launchers include their E5 indexing runtime; the experimental Windows ARM64 launcher does not. The shared E5-small model is an explicit download directly from its maker; one copy works across the supported E5 targets. Chat engines/models and existing Nomic dependencies remain separate choices. Models are not downloaded just because you start the app, ask a question or start indexing.
- **AI software for offline installation:** under **Content management → AI**, use **CarryOnDrive models**, **AI programs** or **Separate models**. Select engines and models independently, including several variants or all complete platforms for one engine. Required files and offline instructions use the normal download queue; compatible models share storage with built-in AI.
- **Offline maps:** three detail levels for 42 European countries/areas, plus an optional coarse world overview. Local search, waypoints, manual routes and GPX are available.
- **Water information:** 106 layer choices across 38 countries/areas, including harbours and selected national inventories of marks, waterways, bridges and locks. Coverage varies by layer.
- **Preparedness and practical tools:** country-specific official guide choices, an offline supply planner, selected software/recovery downloads and optional MeshCore/Meshtastic packages.
- **27 interface languages:** independent of the countries and content languages you choose. Original publications retain their original language.

The library, preferences and compatible indexes stay together in `CarryOnData`. The platform launcher opens your default browser at a local address. Core reading does not require Docker or a cloud AI account.

## Getting started

**Download the combined launcher ZIP (or the ZIP for your platform).** E5 indexing runtimes are built into the standard Mac, Windows x64 and Linux launchers. If you choose indexing, the app downloads the shared E5 model directly from its maker; you do not need to download model files manually.

**[Download all five launchers (recommended)](https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.8/CarryOnDrive-all-platforms.zip)** · [Project website](https://bjornb2.github.io/CarryOnDrive/) · [Release notes and checksums](https://github.com/BjornB2/CarryOnDrive/releases/tag/v1.0.8)

1. For a USB drive shared between Mac, Windows and Linux, use **exFAT**. Formatting erases existing files: back up anything you want to keep first. A folder on your internal storage needs no reformatting.
2. Extract the ZIP and copy **all five launchers and `README.txt`** to the root of a fast USB drive*, or into one folder on your internal storage. Keep every launcher beside the same `CarryOnData` folder, which the app creates on first start.
3. Open `Start macOS`, `Start Windows.exe`, `Start Windows ARM64.exe`, `Start Linux x64` or `Start Linux ARM64` on the matching computer. It opens CarryOnDrive in your browser. Keep all five files when moving between computers; open only the matching one.
4. While connected, choose countries, content languages and material. For indexing, download the shared E5 model once; the other launchers can reuse it offline. Portable setup can also prepare Microsoft’s official installer for a Windows prerequisite. Chat needs its own compatible engines/models. Finish your selected downloads before going offline.
5. Shut down CarryOnDrive before safely ejecting the drive. Move the entire folder or drive contents together to retain your library and preferences.

**\* Choose suitable storage.** An internal SSD or an external SSD over USB 3.x is recommended, especially for AI models and indexing. A good USB 3.x flash drive can also work: check measured sustained read **and write** speeds, not just its advertised USB version. Slow USB 2.0 drives, basic promotional sticks and slow memory cards can make large downloads, models and indexing impractical. FAT32 cannot store files larger than 4 GB. Storage speed does not replace sufficient RAM or a capable processor. See [installation and first start](docs/INSTALL.md) for execution permissions and platform details.

If you only need one platform, individual packages are also available:

| Target | Download |
|---|---|
| macOS, Apple Silicon and Intel | [Mac Universal](https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.8/CarryOnDrive-macos-universal.zip) |
| Windows x64 | [Windows x64](https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.8/CarryOnDrive-windows-x64.zip) |
| Windows ARM64, experimental | [Windows ARM64](https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.8/CarryOnDrive-windows-arm64.zip) |
| Linux x64 | [Linux x64](https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.8/CarryOnDrive-linux-x64.zip) |
| Linux ARM64 | [Linux ARM64](https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.8/CarryOnDrive-linux-arm64.zip) |

If you accidentally close the browser tab, the running launcher shows the local address to open again. Use the same browser profile. The address works only while that launcher is still running; a new launcher start supplies a new address. See [browser reopening](docs/INSTALL.md#reopen-the-browser) for details.

The standard Mac, Windows x64 and Linux launchers prepare their included E5 runtime locally, including when started on a different computer without internet. The Windows ARM64 launcher is experimental and supports the launcher/catalogue workflow; built-in chat and E5 indexing are unavailable on that target, and native ARM64 Windows execution has not been validated. Models and collection material are not bundled. The shared E5 model comes from a pinned official author revision with per-file checksums; correct existing files are reused. New sources use multilingual E5-small; existing Nomic indexes and partial jobs remain supported. Downloads resume and verify before activation; existing compatible files are reused. Optional E5 rebuilding uses a separate index and preserves the old one until the replacement is usable. Choose individual sources or filter by language; an app update does not trigger a full reindex.

## Updating

Close CarryOnDrive and replace the launcher files from the new ZIP. **Keep `CarryOnData`**: it contains your material, models, preferences and indexes. New material uses E5-small; previously indexed material remains searchable with its original model unless you explicitly request rebuilding. E5-small is designed for an 8 GB total-RAM baseline. Indexing uses bounded thread and commit-batch choices based on available CPU and memory, then briefly measures suitable thread counts. Measurements on a 24 GB Mac are not a physical 8 GB Windows/Linux hardware certification.

The app-update notice can remember **Skip this version**. A newer version is eligible for a new notification, and the skipped download stays accessible on the Updates page.

## Indexing-time estimates

Times use work measured on the current computer and are shown as one rounded, approximate duration. Once enough progress has been observed, other sources can receive a provisional estimate. Measured passage throughput can also support a rough estimate for another format using that format’s own work-size estimate. Estimates improve as work progresses; the largest displayed unit is days.

## What to know before relying on it

- A fresh installation contains **no downloaded library material, maps or models**. Prepare your collection before going offline; the computer still needs power.
- AI can make mistakes or miss relevant information. Saved conversations and personal plans are not an encrypted vault.
- Maps and water layers are for orientation. They are not certified navigation charts, current waterway information or automatic route guidance.
- Country and language coverage has limits. For example, an official website link is not an offline guide.
- MCP integration is **Experimental**. Trusted local servers may perform changes after consent; complex tasks are not guaranteed to finish correctly.
- Functional native acceptance passed on Apple Silicon, Windows x64 and Linux x64, including real local-model answers and indexing with synthetic sources. Physical Intel Mac, Windows ARM64 and Linux ARM64 acceptance remain unperformed; see the [platform test record](docs/PLATFORM-STATUS.md).

The 1.0.0 Mac Universal2 launcher additionally passed actual empty full-process startup on Apple Silicon and through Rosetta, plus browser reopening with the same profile on Apple Silicon. These checks do not create new physical Windows, Linux or Intel-Mac acceptance.

The empty-install flow and E5/Nomic compatibility were additionally exercised with real runtime/model bytes on Apple Silicon, with Intel Mac process checks through Rosetta. These local HTTP tests do not establish native Windows/Linux fresh-install execution or physical Intel Mac acceptance. The latest build has not repeated the earlier physical Windows/Linux acceptance rounds or natively installed every catalogued AI engine. Its source-search, queue and retry checks include software/browser fixtures and verification of existing downloaded archives. Read [known limitations](docs/KNOWN-LIMITATIONS.md) and [security information](SECURITY.md) for the current boundaries.

## Development and licensing

Contributions will follow [CONTRIBUTING.md](CONTRIBUTING.md). See [building release launchers](docs/BUILDING.md) for staging embedded-runtime inputs; maintainers also use the [release checklist](RELEASE-CHECKLIST.md).

CarryOnDrive’s own code is licensed under GNU GPL version 3 only (`GPL-3.0-only`); see `LICENSE`. External components, downloaded publications, models, software and map sources retain their own licenses and attribution requirements. Availability in the catalog is not permission to redistribute them; the project license does not replace those terms.

## Website analytics

The promotional website uses Umami for visitor statistics. The offline application does not send library documents or AI conversations to website analytics. Analytics configuration is injected into the Pages build from deployment secrets; the tracking endpoint and website identifier are not stored in the repository source.

Storage references: [Microsoft on exFAT and FAT32 limits](https://www.microsoft.com/en-us/legal/intellectualproperty/tech-licensing/programs?activetab=pivot1%3Aprimaryr9) and [Kingston on USB generations and device speeds](https://www.kingston.com/en/usb-flash-drives/usb-30). The storage recommendation above is CarryOnDrive guidance, not a benchmark guarantee.
