# First release candidate — maintainer draft

Application tag: `v1.0.0-rc.2`. This is the first application release candidate.
Runtime component release `v1.0.0-rc.1` is published and remotely verified.

## Release status

An empty installation offers explicit downloads for five manifest-pinned
indexing/Ollama runtimes, the separate Intel Mac GGUF engine and the shared
pinned Nomic model. Runtime assets and their corresponding-source archive
were checked through their public HTTPS URLs before application builds.
No populated development library is needed for setup.

Native Apple Silicon and translated Intel-target Mac empty-install acceptance
passed. Existing physical Linux x64 and Windows x64 baseline acceptance is
recorded separately; the new installer has not been repeated on those machines.
Linux ARM64 is cross-built and has not been tested on physical ARM64 hardware.

## Intended first release

- An initially empty portable library: prepare while connected; read, search
  and use the saved collection when internet is unavailable.
- Country and content-language choices, twelve profiles, multi-selection and
  shared-file space accounting. Own supported documents can be added.
- Compact, Standard and Extended maps for 42 European countries/areas and an
  optional coarse world map. Maps are for orientation, not navigation.
- 106 water-layer choices across 38 countries/areas, with source-dependent
  coverage and attribution. They are not certified navigation charts.
- Country-specific official preparedness-source choices for all 27 EU
  countries; a source link is not necessarily a verified downloadable guide.
- 27 interface languages, selected separately from content language and
  countries. Translations were directly authored and sampled, not certified
  by native editors for every language.
- Optional local AI with visible source passages, platform compatibility,
  separate model-memory and total-RAM guidance. MCP remains Experimental.

## Platform evidence

Functional native acceptance passed on Apple Silicon, Windows x64 and Linux
x64 with the exact installed launchers and isolated synthetic material.
See [PLATFORM-STATUS.md](PLATFORM-STATUS.md) for hashes and test boundaries.
The native indexer 500 failures were not reproduced in the completed acceptance
runs; the existing user index continued advancing without being reset.

Intel Mac startup was checked through Rosetta. Physical Intel Mac and Linux
ARM64 acceptance, Windows GPU/Vulkan inference, prolonged thermal endurance
and abrupt-drive-removal recovery were not established by these rounds.
The small fanless Linux test laptop is substantially slower for local AI and
embedding; do not promise Mac-like performance on that hardware.

## New empty-install acceptance

| Execution route | Actual bounded result |
|---|---|
| Native Apple Silicon | Fresh temporary library; real runtime and MLX 2B/model bytes, interrupted/resumed local HTTP transfers, Nomic indexing pause/resume/query and reopen passed. About 71 seconds for the recorded scenario, with 636 local HTTP requests. |
| macOS x86_64 through Rosetta | Fresh temporary library; real Intel GGUF engine, 0.8B model and Nomic index/query/reopen passed. About 49.6 seconds for the recorded scenario. |
| Other-platform package storage | All target packages were checked against actual archive/file hashes and stored-file manifests. Foreign binaries were not thereby executed on Windows or Linux hardware. |

These are local fixture-server transfers of genuine runtime/model bytes, not
mocked inference, future public-URL availability checks or general performance
benchmarks. Existing user libraries, models, preferences and indexes were not
reset. The earlier physical Windows/Linux acceptance remains its own evidence;
the new installer does not acquire a new physical-platform pass from these
Mac runs.

## Distribution and updating

Planned asset names are listed in [INSTALL.md](INSTALL.md). Every final ZIP
must have its own SHA-256, license notices and source/build provenance. Record
each final artifact’s actual source identity; the latest checkout is not
automatically the corresponding source of previously built binaries. Use the
actual final build records and source archives, and keep candidate/publication
status visible until the corresponding fact is true.

The Mac launcher is ad-hoc signed, not Apple-notarized. Windows ARM64 is not
an offered target. Existing content, models, preferences and indexes must be
preserved when replacing launchers. Close the app first and keep a complete
verified launcher fallback; back up important user material separately.

Original CarryOnDrive code uses GPL-3.0-only. Third-party components and
download choices retain their own licenses. Do not include a populated
development library or private drive contents in a public release.

## Runtime assets and activation

The five `CarryOnDrive-ai-indexer-<GOOS>-<GOARCH>.zip` files and
`llama-b13646-bin-macos-x64-local.tar.gz` are separate technical downloads,
without model weights. The source asset is
`CarryOnDrive-ai-runtime-corresponding-source.tar.gz`:
526,199,190 bytes, SHA-256
`50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`.
It contains exact upstream/source variants, notices, build recipes and a
per-file manifest; this is not legal certification or a bit-identical rebuild
claim. Model weights remain separately selected downloads.

After authorized publication of these seven assets, run:

```sh
python3 tools/ai-index/activate-downloads.py --definitions internal/library/ai-runtime-downloads.json --out verified-runtime-downloads.json
```

The tool streams/verifies all six runtime assets and the common source archive,
refuses unavailable or mismatched bytes, and writes a new reviewable
`Published:true` definition file. It does not upload, push or replace an app.
Review that file and use it for the public release build. Do not mark the
future URLs live or enable the website's release links before verification.

The recommended `CarryOnDrive-all-platforms.zip` includes all four launchers so the same collection can move between computers. Prepare a shared USB drive as exFAT before copying (formatting erases existing files), or use an internal folder without reformatting. Prefer SSD storage or a genuinely fast USB 3.x drive for AI/indexing.
