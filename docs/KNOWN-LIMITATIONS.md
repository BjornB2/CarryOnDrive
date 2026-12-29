# Known limitations

This record covers the existing native baseline and application release `v1.0.4`, prepared from source snapshot `6558e26c355059988cb59bb25fc3093d56b0435e`. Build checks, software fixtures and actual Mac binary checks are distinguished from earlier physical Windows/Linux acceptance.

## Empty-install setup and publication state

An empty library offers five indexing/Ollama runtime targets, the separate Intel Mac GGUF engine and one shared Nomic embedding model as explicit download choices. Language models remain separate. No runtime, model, document or map is preinstalled.

The matching runtime source/build/notice archive and six runtime assets are published in component release `v1.0.0-rc.1`. All seven assets were checked through their public HTTPS URLs before the reviewed `Published:true` definitions were used in application builds. See [the release notes](RELEASE-NOTES-DRAFT.md) for the application artifact status.

The empty installer was exercised using real runtime/model bytes served over local HTTP: Apple Silicon with MLX/Nomic and x86_64 processes through Rosetta with GGUF/Nomic. Pause/resume, query and reopening checks passed. Those earlier inference/indexing rounds remain distinct from later launcher startup and browser reopening checks. Neither route is a physical Intel/Windows/Linux installer test.

## Platforms

- Apple Silicon, Windows x64 and Linux x64 passed functional native acceptance with real local models, synthetic-source indexing, cancellation and restart. See the [platform test record](PLATFORM-STATUS.md) for scope and artifact identities. Historical embedding HTTP 500 errors did not recur in those native acceptance runs; that does not establish that every source or machine is error-free.
- Physical Intel Mac and Linux ARM64 acceptance remains unperformed. The fresh x86_64 GGUF/Nomic run through Rosetta is not a physical Intel-Mac inference test. Windows ARM64 is not an offered target.
- The new persistent runtime installer has not received a new physical Windows/Linux execution round. Existing bounded native Windows x64/Linux x64 acceptance remains separate; stored-package verification, fixtures and cross-compilation do not extend it.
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

Sparse startup evidence and another host/backend do not provide a reliable rate. The app can show “Measuring speed…” while gathering evidence. Work size varies with source metadata, article length, extraction and images, so estimates can change. Legitimately long durations are not capped. Runtime/model identities and existing index/checkpoint formats are unchanged.

## Content and languages

New installations have no downloaded material. Catalog availability depends on publishers and editions. Interface language, content language and country are separate; the app does not translate the entire collection.

There are 27 interface languages, not every European language. Dictionaries received automated structure checks and meaning samples, not professional native editing in every language.

The EU source register has official links for all 27 member countries. The current catalog has 30 PDF choices; 21 EU countries have at least one verified PDF choice. Cyprus, Greece, Croatia, Lithuania, Malta and Poland currently have source links without a verified offline PDF choice. Older editions are identified. Technical PDF verification is not medical or safety certification.

Search depends on source indexes and available text. There is no general OCR for scanned documents. Summaries and AI retrieval may examine only selected passages, not every page.

## Local AI and privacy

Model quality, speed, memory use and vision support vary. RAM recommendations are estimates. The catalog recommendation uses total system RAM; actual execution may also consider currently available memory.

AI can invent details, miss sources or choose the wrong calculation. Citations are there to inspect, not a guarantee of correctness. Multilingual interface support does not establish equal AI quality in all those languages.

Saved conversations, supply plans and personal route data are not an encrypted vault. Temporary chat avoids saving that conversation, but the browser, operating system and connected tools can have their own storage/network behavior. See [SECURITY.md](../SECURITY.md).

MCP is Experimental. It requires trusted local servers and user consent for execution. Real complex CAD trials did not reliably complete the requested designs. Check the actual result before using it.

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

Downloaded installers, radio tools and firmware have their own requirements and licenses. CarryOnDrive does not automatically install programs, format a drive or flash a radio merely because a package is downloaded.

## Later work

LAN guest sharing/hotspot, selective content transfer from another library, an encrypted personal vault, automatic routes and broader ENC/S57/OpenSeaMap integration are not current feature promises. A private signed-definition test also does not establish a public update service.

## Map source snapshots

Map choices use retained Protomaps patch 4.15.1 (11 August 2026), replacing the expired 22 December daily build. This deliberately older snapshot is not a live map feed. Existing installed editions remain accessible. External provider availability is not guaranteed permanently. See [map source details](MAP-DOWNLOADS.md).

## Windows Kiwix system dependency

The pinned reader depends on the Microsoft Visual C++ v14 x64 runtime. From v1.0.4, a System32 loader check and explicit official-installer action handle an absent runtime. A native Windows Server Core container with the three DLLs absent reproduced the failure; official runtime installation made the real reader/version/article test pass. Interactive EULA/UAC and restart screens were not exercised on a clean Windows desktop. Existing system policy can still deny installation; the app reports failure without silently changing that policy. No Microsoft installer/DLL is distributed in our ZIPs.
