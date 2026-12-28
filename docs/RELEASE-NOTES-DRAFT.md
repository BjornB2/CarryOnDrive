# Release candidate v1.0.0-rc.3

Application release candidate: `v1.0.0-rc.3`. The four launcher files are built from clean canonical source snapshot `5cd0e625d64184ab780cee77ee6fe7d7abe97528`. The release is published and the identical four launchers have been safely placed on CarryOn, retaining one complete verified launcher fallback. Runtime component release `v1.0.0-rc.1` is already published and remotely verified.

## Changes since rc2

- The normal launcher's terminal shows the plain local browser address, without a session key. If the tab is closed, the same browser profile can reopen that address while the launcher is still running.
- Browser reopening uses a five-minute localStorage resume cache after successful authentication, isolated by the exact origin and port. It can survive closing and reopening that profile and is refreshed by successful status requests during active use. Explicit app shutdown and failed startup clear the cached access. The original host/origin/session checks and one-time initial-login validation remain. Another browser/profile or a stopped launcher is not automatically authorized. The existing approximately two-minute idle shutdown remains.
- Indexing uses one sufficiently measured source to provide provisional times for other sources of the same format on the same computer/backend. A broad range identifies rough forecasts; stricter full calibration remains separate. Times are not hard-capped to conceal a long forecast.
- Queue/library summaries identify unestimated sources and the estimated subtotal instead of displaying only a lower bound such as “at least 15 minutes” for an otherwise unknown total.
- New estimate labels are included in all 27 interface languages. Runtime/model pins, vector/index identities, documents, preferences and existing checkpoints are unchanged.

## Checks and boundaries

The final Mac Universal2 launcher passed strict all-architecture ad-hoc signature checks and actual empty full-process startup on Apple Silicon and through Rosetta. Same-profile browser reopening passed with the actual launcher on Apple Silicon. A subsequent opt-in test-source correction left the rebuilt bytes of all four launchers identical to the tested candidate.

Targeted ETA/calibration/cache tests, full Go tests and vet, frontend type/build checks, browser session/storage tests and the applicable AI setup/i18n fixtures passed. Mac-hosted fixtures and cross-compilation are not physical Windows/Linux/Intel acceptance. Physical Windows x64 and Linux x64 functional baseline acceptance remains separately recorded; the rc3 installer was not physically retested there. Linux ARM64 remains cross-built without physical ARM64 acceptance. See [PLATFORM-STATUS.md](PLATFORM-STATUS.md) and [APP-BUILD.json](APP-BUILD.json) for exact identities and boundaries.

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

All six runtime assets and their full corresponding-source archive were verified from their published HTTPS URLs before enabling runtime download metadata. They remain in `v1.0.0-rc.1`; this application candidate does not change those payloads. The runtime source archive is `CarryOnDrive-ai-runtime-corresponding-source.tar.gz`, 526,199,190 bytes, SHA-256 `50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`.

Original CarryOnDrive code uses GPL-3.0-only. Third-party components and downloaded material keep their own terms. No populated development library or private drive contents belong in a public release.
