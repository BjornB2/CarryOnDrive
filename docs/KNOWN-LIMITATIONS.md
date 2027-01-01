# Known limitations

This record covers application release `v1.0.8` and the existing native baseline. Final artifact identities are recorded with the release. Build checks, software fixtures and actual Mac tests are distinguished from earlier physical Windows/Linux acceptance.

## Empty-install setup and publication state

The standard Mac, Windows x64 and Linux launchers include their E5 indexing runtime and minimal execution prerequisites. On those targets, first use prepares the included runtime locally, without an HTTP request. The experimental Windows ARM64 launcher does not include a compatible built-in chat or E5-indexing runtime. The shared multilingual E5-small INT8 model is an explicit download directly from its maker and works across supported operating systems. Existing Nomic indexes retain their own compatible model/provider and legacy runtime choices. Chat models/engines are separate. No model, document or map is preinstalled.

Legacy runtime and Nomic bytes keep their frozen identities. The embedded E5-only prerequisite subset has a separate directory and manifest; it excludes legacy Ollama/MLX chat binaries. Retained licences and corresponding-source records are described in [E5 provenance](../tools/ai-index/E5-SOURCES.md). App updates preserve existing indexes and do not trigger a full rebuild.

Earlier empty-install Nomic paths were exercised using real runtime/model bytes over local HTTP on Apple Silicon and with x86_64 processes through Rosetta. The E5 worker, new empty index/query/restart path and byte-preserving legacy compatibility were exercised on Apple Silicon. Intel Mac process checks used Rosetta. These routes do not establish physical Intel/Windows/Linux installer acceptance for this build.

## Platforms

- Apple Silicon, Windows x64 and Linux x64 passed functional native acceptance with real local models, synthetic-source indexing, cancellation and restart. See the [platform test record](PLATFORM-STATUS.md) for scope and artifact identities. Historical embedding HTTP 500 errors did not recur in those native acceptance runs; that does not establish that every source or machine is error-free.
- Physical Intel Mac and Linux ARM64 acceptance remains unperformed. The fresh x86_64 GGUF/Nomic run through Rosetta is not a physical Intel-Mac inference test. Windows ARM64 is offered as an experimental native launcher/catalogue target, without built-in chat/E5 runtime support or native execution acceptance.
- Earlier embedded-E5 acceptance passed real Mac startup and offline index/query checks; Intel-process checks used Rosetta. Ubuntu 24.04 x64 and ARM64 containers, with networking disabled, read a Mac-created index and created new indexes that the Mac could read without reindexing. These are container/process checks, not new physical Windows/Linux acceptance rounds.
- Linux distribution/runtime compatibility varies. The pinned index components currently document glibc 2.34 on x64 or 2.39 on ARM64, plus GLIBCXX 3.4.30. These component requirements are not a tested minimum operating-system matrix.
- CPU-only AI on low-power hardware can be slow. The fanless Linux x64 test computer was thermally limited; a short native answer took about 48 seconds and a small source-backed answer about 60 seconds. No general indexing-time estimate or thermal endurance result follows from these bounded tests.
- One synthetic Linux conversation file contained null bytes during an initial restricted-cache probe; its cause was not established. Repeated save/open and process-restart checks subsequently passed with a writable private home/cache. No user-data repair was attempted. This remains a recorded observation, not a proven general corruption defect or a proven resolved cause.
- The standard launcher uses the default browser. Native Mac packaging is deferred; the current launcher is not Apple-notarized. Execution from some folders, removable drives or system security contexts may be blocked.
- Small-screen browser fixtures passed. This is not a full accessibility audit, phone hardware test or released phone/LAN sharing mode.

## Browser reopening

The normal launcher displays its local origin without a login key. Reopening requires the same browser profile and a resume cache saved after successful authentication. The cache uses localStorage isolated by the exact origin, including the port; it expires five minutes after the last successful status response. The active tab also retains its existing sessionStorage access. Explicit app shutdown and failed startup clear the cached access. The original host/origin/session checks and one-time initial login remain in place.

The existing approximately two-minute idle shutdown remains. A stopped service, another browser/profile, disabled or cleared browser storage or a new launcher process can require starting the launcher again. The address is not a LAN-sharing feature. The preceding Mac binary passed this same-profile browser reopening path on Apple Silicon. Final release-build verification is recorded separately; other-platform startup coverage does not represent a new physical session.

## Indexing forecasts

Indexing summaries show one rounded, approximate duration. Minutes, hours and days are used; days are the largest unit. The display does not list known subtotals, missing-source counts or provisional ranges.

A sufficiently measured source can provide provisional estimates for other sources on the same host/backend. Same-format evidence is preferred. Stable measured passage throughput can also support another format using that format’s own work-size estimate; article throughput is not transferred between formats. This remains provisional rather than full calibration.

Sparse startup evidence and another host/model/backend do not provide a reliable rate. The app can show “Measuring speed…” while gathering evidence. Work size varies with source metadata, article length, extraction and images, so estimates can change. Legitimately long durations are not capped. Existing Nomic model identities and checkpoints remain unchanged. E5 has a different identity and a separate index namespace; its rates are kept distinct from Nomic.

## Content and languages

New installations have no downloaded material. Catalog availability depends on publishers and editions. Interface language, content language and country are separate; the app does not translate the entire collection.

There are 27 interface languages, not every European language. Dictionaries received automated structure checks and meaning samples, not professional native editing in every language.

The EU source register has official links for all 27 member countries. The current catalog has 30 PDF choices; 21 EU countries have at least one verified PDF choice. Cyprus, Greece, Croatia, Lithuania, Malta and Poland currently have source links without a verified offline PDF choice. Older editions are identified. Technical PDF verification is not medical or safety certification.

Search depends on source indexes and available text. There is no general OCR for scanned documents. Summaries and AI retrieval may examine only selected passages, not every page.

## Local AI and privacy

Model quality, speed, memory use and vision support vary. RAM recommendations are estimates. The catalog recommendation uses total system RAM; actual execution may also consider currently available memory.

E5-small is designed for an 8 GB total-system-RAM baseline with one CPU worker and a bounded JavaScript heap. Available CPU and reclaimable memory determine bounded thread and commit-batch choices; a brief local measurement selects among suitable thread counts. Existing partial Nomic jobs retain their legacy execution settings. Measurements on a 24 GB Mac and memory-limited Linux containers are not a physical 8 GB full-application certification. Native inference buffers, the app, browser, other programs and the selected chat model also consume memory. The app releases its retained chat model before indexing; that does not make every chat model practical on an 8 GB machine.

The expanded retrieval comparison used 66 Dutch questions against 190 candidate passages. It supports the choice for those tests, not equal retrieval quality in every interface/content language or proof of complete answer accuracy. E5 replacements do not reuse Nomic vectors. Source-by-source rebuilding is optional and needs additional storage while old indexes are retained.

AI can invent details, miss sources or choose the wrong calculation. Citations are there to inspect, not a guarantee of correctness. Multilingual interface support does not establish equal AI quality in all those languages.

Saved conversations, supply plans and personal route data are not an encrypted vault. Temporary chat avoids saving that conversation, but the browser, operating system and connected tools can have their own storage/network behavior. See [SECURITY.md](../SECURITY.md).

MCP is Experimental. It requires trusted local servers and user consent for execution. Real complex CAD trials did not reliably complete the requested designs. Check the actual result before using it.

## AI software catalogue and offline installation

AI programs and separate models are independently selected preparation downloads. Available variants depend on current upstream releases; not every engine offers every OS/architecture. Engine support is based on documentation, not a native-installation certification. Linux libraries and minimum distribution versions vary by upstream build. Optional uncertain/incomplete variants remain explicitly warned.

Search submits the keyword to the source catalogue. Download/like/trending order follows that source; size, name and derived filters apply to results already loaded. Progressive loading and metadata caching improve discovery, but provider rate limits, large repositories and network conditions can still delay results. The list is dynamic, not an exhaustive manually maintained compatibility matrix.

Fixed release URLs and immutable model revisions avoid moving nightly/daily aliases and expiring build artifacts, but no external host is guaranteed to retain an asset forever. Verification checks downloaded bytes and supported archive structure, not model quality or native execution. Case-distinct Linux filenames are valid even when their intact archive is stored on exFAT.

The 1.0.8 checks include a synthetic failure/retry/shared-dependency queue flow, source-search and 200-item queue browser fixtures, and read-only size/SHA-256 verification of 56 existing engine/dependency files, including 47 archived packages. Both affected CPython Linux archives pass the corrected Go validator. These checks do not establish offline installation and execution of every engine/model on every platform. No new physical Windows/Linux or Windows ARM64 acceptance is claimed.

## Maps and water information

The current land catalog covers 42 European countries/areas at three levels, not every territory in Europe. The Russian and Turkish selections are limited European windows. The optional world overview is coarse, not worldwide street detail.

Local search depends on downloaded map labels and indexes. House numbers, every business and precise positioning are not guaranteed. Routes are manually drawn; automatic road/boat routes and turn-by-turn guidance are not available. GPX import preserves selected names/positions rather than every original field.

Water choices have uneven coverage. They are orientation layers, not certified charts or current depth, clearance, opening-status or passage information. In particular:

- Finnish records without usable geometry are omitted; lock/bridge areas remain polygons.
- Norway's sign inventory includes planned or undefined records with visible source status.
- CRT data covers its network; Flemish OverBruggen is a limited project inventory.
- German BKG information is generalized at 1:250,000 with a June 2023 reference date. Its bridge choice excludes culverts.

## Downloads and integrity

Not every format resumes the same way. A changed live source can fail an existing pinned checksum until a new snapshot is reviewed. Incomplete files must not be treated as installed.

New map extract plans have plan identities. Their output hash is calculated after download; it is not a prepublished publisher checksum. Existing content-hash-based download paths retain their original checks.

Eligible upstream firmware updates are created only for supported repositories and matching asset variants with validated metadata. Other release notices do not authorize a download. WadaMesh updates group only the available offers for the files already installed; they do not invent missing device variants or create a synthetic firmware archive. The action queues the underlying files normally, skips queued/completed members and budgets serial workspace once. Cached notifications do not replace the real update-offer check.

Downloaded installers, radio tools and firmware have their own requirements and licenses. CarryOnDrive does not automatically install programs, format a drive or flash a radio merely because a package is downloaded.

## Later work

LAN guest sharing/hotspot, selective content transfer from another library, an encrypted personal vault, automatic routes and broader ENC/S57/OpenSeaMap integration are not current feature promises. A private signed-definition test also does not establish a public update service.

## Map source snapshots

Map choices use retained Protomaps patch 4.15.1 (11 August 2026), replacing the expired 22 December daily build. This deliberately older snapshot is not a live map feed. Existing installed editions remain accessible. External provider availability is not guaranteed permanently. See [map source details](MAP-DOWNLOADS.md).

## Windows Kiwix and E5 system dependency

The pinned reader and E5 ONNX runtime depend on Microsoft Visual C++ v14 x64. The app checks the required loader DLLs and offers the same explicit verified installer action from reader and AI-index setup. From v1.0.4, a System32 loader check and explicit official-installer action handle an absent runtime. A native Windows Server Core container with the three DLLs absent reproduced the failure; official runtime installation made the real reader/version/article test pass. Interactive EULA/UAC and restart screens were not exercised on a clean Windows desktop. Existing system policy can still deny installation; the app reports failure without silently changing that policy. No Microsoft installer/DLL is distributed in our ZIPs. The earlier clean-container Kiwix proof is not a new clean-Windows E5 inference or physical desktop acceptance result.

## Offline portability test boundaries

The direct Docker Desktop bind mount of the Mac’s exFAT drive showed transient file-lookup incoherence. Linux process tests used a consistent timestamp-preserving copy on Linux container storage; this is not a new physical USB/Linux test. The retained Linux ARM native reader requires glibc 2.39, so its Debian 12 native-load failure is not an E5 model/index compatibility result.

Windows can use a prepared Microsoft installer offline, retaining pinned-byte and native signature/trusted-chain verification plus explicit EULA/UAC approval. A system missing the required trusted roots can still fail verification. Actual Windows signature/UAC installation was not repeated for this release. The Microsoft installer is downloaded directly by the user, not redistributed in launchers.
