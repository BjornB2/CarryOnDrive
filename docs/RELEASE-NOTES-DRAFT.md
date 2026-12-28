# Release v1.0.0

Application release: `v1.0.0`, prepared from canonical source snapshot `286d23bdd9e329075cbd8182ed5b87ae4c8fe524`. All four launchers are built and hash/architecture-verified; all seven public release assets have been streamed and verified. The same four launchers are installed on the managed CarryOn with existing content preserved and exactly one complete verified fallback. See APP-BUILD.json. Runtime component release `v1.0.0-rc.1` is already published and remotely verified.

## Release changes

- The normal launcher's terminal shows the plain local browser address, without a session key. If the tab is closed, the same browser profile can reopen that address while the launcher is still running.
- Browser reopening uses a five-minute localStorage resume cache after successful authentication, isolated by the exact origin and port. It can survive closing and reopening that profile and is refreshed by successful status requests during active use. Explicit app shutdown and failed startup clear the cached access. The original host/origin/session checks and one-time initial-login validation remain. Another browser/profile or a stopped launcher is not automatically authorized. The existing approximately two-minute idle shutdown remains.
- Indexing summaries show one rounded, approximate duration instead of separate subtotals, unknown counts and broad ranges. The largest displayed unit is days; long forecasts are not capped.
- Estimates use measured work on the current computer/backend. Same-format evidence is preferred; sufficiently stable passage throughput can also provide a provisional estimate for another format using that format’s own work-size estimate. Before enough work is measured, the app shows “Measuring speed…”.
- New estimate labels are included in all 27 interface languages. Runtime/model pins, vector/index identities, documents, preferences and existing checkpoints are unchanged.

## Checks and boundaries

The exact final Mac Universal2 launcher passed strict all-architecture ad-hoc signature validation, actual empty full-process startup on Apple Silicon and through Rosetta, and same-profile browser reopening on Apple Silicon.

Targeted ETA/calibration/cache tests, frontend type/build checks and applicable AI setup/i18n fixtures passed for the simplified estimate change. Full offline Go tests and vet passed. Mac-hosted fixtures and cross-compilation are not physical Windows/Linux/Intel acceptance. Physical Windows x64 and Linux x64 functional baseline acceptance remains separately recorded; the new application has not had a repeated physical round there. Linux ARM64 remains cross-built without physical ARM64 acceptance. See [PLATFORM-STATUS.md](PLATFORM-STATUS.md) and [APP-BUILD.json](APP-BUILD.json) for exact identities and boundaries.

## Packages and installation

The recommended `CarryOnDrive-all-platforms.zip` includes all four launchers. Keep them together beside the same `CarryOnData` folder so the same collection can move between supported computers. Open only the matching launcher. Individual packages are also prepared:

- `CarryOnDrive-macos-universal.zip`
- `CarryOnDrive-windows-x64.zip`
- `CarryOnDrive-linux-x64.zip`
- `CarryOnDrive-linux-arm64.zip`

Prepare a shared USB drive as exFAT before copying; formatting erases existing files. An internal folder needs no reformatting. Prefer SSD storage or a genuinely fast USB 3.x drive for AI/indexing. Each final ZIP has its own checksum and retained third-party notices. The matching application source archive and actual build records identify corresponding source.

Close the app before replacing launchers, safely pause active work and preserve `CarryOnData`. For the managed CarryOn deployment, retain exactly one complete verified launcher fallback after replacement succeeds. This is separate from backing up important user material. The Mac launcher is ad-hoc signed, not Apple-notarized. Windows ARM64 is not offered.

## Unchanged empty-install and runtime choices

A new installation contains no downloaded documents, maps, models or technical AI runtimes. Choose material explicitly before going offline. Runtime choices cover five indexing/Ollama platforms, the separate Intel Mac GGUF engine and one shared Nomic embedding model. Existing compatible files are reused; the queue verifies downloads before activation. Ordinary reading and search do not need AI. MCP remains Experimental.

All six runtime assets and their full corresponding-source archive were verified from their published HTTPS URLs before enabling runtime download metadata. They remain in `v1.0.0-rc.1`; this application release does not change those payloads. The runtime source archive is `CarryOnDrive-ai-runtime-corresponding-source.tar.gz`, 526,199,190 bytes, SHA-256 `50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`.

Original CarryOnDrive code uses GPL-3.0-only. Third-party components and downloaded material keep their own terms. No populated development library or private drive contents belong in a public release.
