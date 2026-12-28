# Known limitations

This publication draft reflects the native acceptance records received on 28 December 2026. The final public packages must be checked separately; local deployment acceptance is not evidence that a downloadable release has been published.

## Empty-install setup and publication state

The missing AI-install route has been implemented. An empty library offers five
indexing/Ollama runtime targets, the separate Intel Mac GGUF engine and one
shared Nomic embedding model as explicit download choices. Language models
remain separate. No runtime, model, document or map is preinstalled.

The matching runtime source/build/notice archive is complete and locally
verified. Public release hosting has not happened: `Published:false` keeps
future runtime URLs disabled until the publication tool verifies all six
runtime assets and the matching source archive. See [the draft release
notes](RELEASE-NOTES-DRAFT.md). Do not mistake pending publication for missing
installer code or describe locally verified assets as already online.

The new installer was exercised from empty temporary libraries using real
runtime/model bytes served over local HTTP: Apple Silicon with MLX and Nomic,
and x86_64 processes through Rosetta with GGUF and Nomic. Pause/resume, query
and reopening checks passed. These controlled local runs are not downloads
from the future GitHub release URLs or physical Intel/Windows/Linux tests.

## Platforms

- Apple Silicon, Windows x64 and Linux x64 passed functional native acceptance with real local models, synthetic-source indexing, cancellation and restart. See the [platform test record](PLATFORM-STATUS.md) for scope and artifact identities. Historical embedding HTTP 500 errors did not recur in those native acceptance runs; that does not establish that every source or machine is error-free.
- Physical Intel Mac and Linux ARM64 acceptance remains unperformed. The fresh x86_64 GGUF/Nomic run through Rosetta is not a physical Intel-Mac inference test. Windows ARM64 is not an offered target.
- The new persistent runtime installer has not received a new physical Windows/Linux execution round. Existing bounded native Windows x64/Linux x64 acceptance remains separate; stored-package verification, fixtures and cross-compilation do not extend it.
- Linux distribution/runtime compatibility varies. The pinned index components currently document glibc 2.34 on x64 or 2.39 on ARM64, plus GLIBCXX 3.4.30. These component requirements are not a tested minimum operating-system matrix.
- CPU-only AI on low-power hardware can be slow. The fanless Linux x64 test computer was thermally limited; a short native answer took about 48 seconds and a small source-backed answer about 60 seconds. No general indexing-time estimate or thermal endurance result follows from these bounded tests.
- One synthetic Linux conversation file contained null bytes during an initial restricted-cache probe; its cause was not established. Repeated save/open and process-restart checks subsequently passed with a writable private home/cache. No user-data repair was attempted. This remains a recorded observation, not a proven general corruption defect or a proven resolved cause.
- The standard launcher uses the default browser. Native Mac packaging is deferred; the current launcher is not Apple-notarized. Execution from some folders, removable drives or system security contexts may be blocked.
- Small-screen browser fixtures passed. This is not a full accessibility audit, phone hardware test or released phone/LAN sharing mode.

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
