# CarryOnDrive v1.0.4

**Compact downloads:** [all four launchers + README.txt](https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.4/CarryOnDrive-all-platforms-minimal.zip). Individual compact ZIPs contain one launcher + README.txt. These use the unchanged v1.0.4 application files; verify them with SHA256SUMS-minimal.

Fixes the missing Microsoft Visual C++ prerequisite for the Windows x64 Kiwix reader.

- Detects missing system runtime libraries and offers an explicit **Install Microsoft Visual C++** action beside the Kiwix reader.
- Fetches the unmodified installer directly from Microsoft only after a click. Exact size, SHA-256 and Microsoft Authenticode signature are checked before execution.
- Opens Microsoft's normal installer, including its licence and Windows permission prompts. Nothing is silently installed and no installer or DLL payload is bundled in CarryOnDrive.
- Rechecks the runtime and handles cancellation, offline/read-only states, repeated clicks and restart requirements. Existing Kiwix archives and library material remain in place.
- App update notifications and renamed-launcher support from the previous releases are retained. Models, indexes and AI runtime pins are unchanged.

**Test evidence:** full offline Go tests/vet and browser fixtures passed, including all27languages. A disposable native Windows Server Core container began without the three MSVC DLLs and reproduced loader exit0xC0000135. After installing the exact official runtime, Kiwix3.8.1 passed its version command and served an original synthetic ZIM article. This is clean Windows-container execution, not a physical Windows desktop/UAC test. Exact Mac Universal2 empty/rename regression checks passed on Apple Silicon and Rosetta; Linux ARM64 was cross-built.

**Update:** close the app and replace the launcher files, keeping `CarryOnData`. On a Windows machine that needs the prerequisite, click its install button while online and complete the Microsoft prompts. Older launchers beforev1.0.3 need one manual update; v1.0.3 can notify you of this release at its next online start.

The base installer remains empty. No Microsoft executable or DLL is included in our release ZIPs. Runtime components remain pinned to v1.0.0-rc.1. macOS is ad-hoc signed, not Apple-notarized. See SHA256SUMS and the corresponding public source archive.

## Previous release: v1.0.3


Adds a notification when a newer CarryOnDrive application release is available.

- Checks release metadata in the background once per launch, after an internet connection is established. The local app starts without waiting for GitHub.
- Respects Always offline and adds a separate **Automatically check for app updates** setting, enabled by default.
- Shows the available version and an official update link. Keep `CarryOnData` and replace the launcher files when updating.
- This check only retrieves release metadata; it sends no chats, documents, library catalogue or personal settings, and does not install software automatically.
- The renamed-launcher fix from v1.0.2 is retained. Runtime/model bytes and existing indexes are unchanged.

Older launchers do not contain this notification feature; install v1.0.3 once to receive notifications for future versions.

Full offline Go tests/vet and notification, opt-out/offline, 27-language, wizard and warning browser fixtures passed. Exact Mac Universal2 empty startup/current-version/opt-out and rename checks passed on Apple Silicon and Rosetta. All four launchers cross-built and architecture/hash verified; no repeated physical Windows/Linux acceptance is claimed. The installer remains empty; content, models and optional runtimes are selected separately. Runtime components remain pinned to v1.0.0-rc.1. macOS is ad-hoc signed, not Apple-notarized. See SHA256SUMS and the corresponding public source archive.

## Previous release: v1.0.2


Fixes startup after renaming a standalone launcher ([issue #1](https://github.com/BjornB2/CarryOnDrive/issues/1)). Previously, names such as `startlinux64` or `Start Windows (1).exe` failed the data-folder check: the browser opened, then the local server stopped.

- Standalone launchers for macOS, Windows x64, Linux x64 and Linux ARM64 can now be renamed. They use the adjacent `CarryOnData` folder instead of requiring a particular executable name.
- Existing legacy `Launchers` layouts retain their data root. A standalone launcher called `CarryOnServer` is no longer mistaken for a native Mac app bundle.
- Existing library material, models, preferences, indexes, maps and runtime pins are unchanged. There is no need to redownload content or rebuild an index for this fix.

**Validation:** full offline Go tests and vet passed. All four launchers were rebuilt and their architectures/hashes checked. The Mac Universal2 build passed strict signature checks, empty startup and five renamed-executable HTTP/API/reopen tests on Apple Silicon and through Rosetta, preserving the same library identity and content. These are isolated software tests; no new physical Windows/Linux or Intel Mac acceptance is claimed.

**Update:** close CarryOnDrive and replace the launcher files with this version. Keep `CarryOnData`. Download **CarryOnDrive-all-platforms.zip** to keep all four launchers together beside one data folder when switching computers.

The base installer contains no downloaded material. Runtime components and full corresponding source remain pinned to [v1.0.0-rc.1](https://github.com/BjornB2/CarryOnDrive/releases/tag/v1.0.0-rc.1). macOS is ad-hoc signed, not Apple-notarized. Original code is GPL-3.0-only; retained third-party notices, source and build records accompany the packages. SHA256SUMS covers the five ZIPs and source archive.

## Previous release: v1.0.1

Fixes map downloads failing with **“Protomaps HTTP 404: unexpected range”**. The previously pinned daily build expired under the provider’s one-week retention policy.

- All **127 download choices** are regenerated against an officially retained build: 42 European country/area triplets and the optional world overview.
- The source is the final Protomaps **4.15.1** build, dated **11 August 2026**. This deliberately older snapshot avoids relying on a daily file that will disappear again.
- Installed maps and their receipts remain available. New plans use separate source identities, files and resumable staging; old partial downloads are never mixed with the replacement source.
- HTTP 404/410 now produces an explicit unavailable-source error.
- GitHub browser checks reuse the allocated Mac runner, avoiding a separate runner request.

Actual checks downloaded and installed all three Andorra editions and the world overview in a temporary empty library, verified receipts and reads, and paused/resumed the Extended download. Full offline Go tests/vet, frontend build and map browser fixtures passed. Exact Mac Universal2 startup passed on Apple Silicon and through Rosetta, including browser reopening. Hosted platform tests are recorded in the source workflow. These do not replace physical Windows/Linux hardware acceptance.

**Update:** close the app and replace the launcher files with this version. Keep `CarryOnData`. Select the maps again from the current download list; old failed entries may still refer to the expired edition. Download **CarryOnDrive-all-platforms.zip** to keep all four launchers together beside one `CarryOnData` folder when switching computers.

The base installer contains no downloaded material. Runtime/model bytes and index identities are unchanged. Runtime components and full corresponding source remain pinned to [v1.0.0-rc.1](https://github.com/BjornB2/CarryOnDrive/releases/tag/v1.0.0-rc.1). macOS is ad-hoc signed, not Apple-notarized. Original code is GPL-3.0-only; retained third-party notices, source and build records accompany the packages. SHA256SUMS covers the five ZIPs and source archive.
