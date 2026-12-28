# Empty-install AI runtime acceptance

28 December 2026. Runtime/model provisioning is implemented and tested locally.
No GitHub release or Pages publication is claimed by this record.

## Explicit installation

The normal catalog and download queue now offer five pinned indexing runtimes,
the separately built Intel-Mac GGUF engine and one shared Nomic embedding model.
Chat models retain their independent explicit download choices. Selecting a
model resolves required components once; selecting content for another supported
computer stores its files without executing an incompatible binary.

The initial library has no downloaded material. Opening the app, asking a
question or starting indexing does not fetch missing models or runtimes.
Hardware support, runtime/model readiness, queued setup and publication
availability are separate states. A missing runtime no longer hides setup.

ZIP size/digest, exact fixed manifest, every payload, allowed paths, duplicate
names, file types and executable modes are checked. Extraction uses a separate
staging tree and verified activation with rollback. Existing valid runtimes,
model stores, indexes and explicit model preferences are preserved. Active
providers block replacement. Confirmed cancellation removes only managed partials;
ordinary pause keeps resume data. Provider removal is fail-closed to protect
shared models and runtimes.

## Real local-provider rounds

The delivery provider in these rounds is a loopback HTTP server serving actual
verified runtime archives and pinned model bytes. Installation, the ordinary
queue, model execution and indexing use production library code. Inference and
the embedding service are real, not mocked. This does not test a not-yet-published
GitHub URL. Original model files are opened read-only; destinations are separate
new libraries. All temporary libraries were removed after the rounds.

| Round | Actual checks | Result |
|---|---|---|
| Native Apple Silicon | Empty startup with zero material/requests; Nomic interruption and HTTP Range resume; all five actual runtime ZIPs via the normal queue; actual Qwen2B download; MLX answer; explicit personal-source opt-in; Nomic active-checkpoint pause/resume, 768-dimensional query and close/reopen | PASS, 71.03 seconds |
| Rosetta amd64 on Apple Silicon | Empty Intel-target library; actual Intel engine/index runtime/Nomic/GGUF0.8B downloads; real GGUF answer; real Nomic index/query; close/reopen | PASS, 49.59 seconds; not physical Intel hardware |
| Actual CarryOn exFAT, isolated temporary folder | Empty startup; interrupted/resumed Nomic download; five full runtime activations and verification through the ordinary queue | PASS, 20.18 seconds; installation-only round, no inference claim |

The native Apple-Silicon round made 636 real artifact requests, including one
Range resume, and found six semantic hits after resume and after reopening.
The exFAT round made ten artifact requests; its own temporary directory was
removed. Existing CarryOn content, preferences, indexes, installed launchers and
the complete launcher fallback were not modified.

Detailed bounded reports are retained as `runtime-acceptance-arm64.json`,
`runtime-acceptance-rosetta.json` and `runtime-acceptance-exfat.json` beside this
document. They contain no prompt/document bodies, session URLs or personal paths.

## ZIM binding execution

A separate real-format smoke used the exact installed-package bytes: native
ARM `@openzim/libzim` created an original 35,355-byte, one-article ZIM, read it
and iterated its article. Rosetta amd64 `@leonsilicon/napi-libzim` read the same
article. All ARM/amd64 ZIP members, pins and modes were verified before execution.
The rounds took 1.118 and 10.267 seconds respectively. This exercises the actual
native addon/libzim loading paths, beyond the TXT extraction used by the index
rounds. No user library or external download was used. Bounded evidence is in
`runtime-acceptance-zim.json`; the opt-in tool is
`tools/ai-index/zim-runtime-smoke.py`. Rosetta remains nonphysical evidence.

## Software and browser regressions

The complete Go suite and vet passed. Focused fixtures cover malformed/traversing
ZIPs, changed/missing payloads, wrong pins, cancellation, resume, space-budget
rejection, busy-provider protection, receipt failure/rollback, legacy runtime
recognition, old/new Nomic manifest compatibility, hardlinks, shared-blob
preservation, cross-platform catalog behavior and queue status.

Frontend build and isolated browser fixtures cover missing software on supported
hardware, explicit setup, queued/ready states, deduplicated requirements and
workspace, source links, Intel setup, offline/readonly/unpublished choices,
portable model choices and the first-start wizard. These are software fixtures,
not additional hardware execution.

## Source distribution and publication

The seven local distribution assets are six model-free runtime packages plus
their corresponding-source archive. The source archive is 526,199,190 bytes,
SHA-256 `50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`.
All 344 members and 196 upstream-input records were verified. It includes exact
JavaScript variants, native binding/library sources, patches, GNU source RPMs,
Node/Ollama/LLama sources, SQLite/vec and build instructions. This is not a
bit-identical rebuild guarantee or legal certification.

The five original runtime manifest pins and payload bytes remain unchanged;
each ZIP adds one separately pinned, self-contained distribution-notice file.
Nomic weights are not in the runtime assets or the initially empty library.

`Published:false` remains deliberate. After separately authorized publication,
`tools/ai-index/activate-downloads.py` must verify all six actual public runtime
assets and their common source archive before generating enabled metadata for
the release build. It never uploads or enables missing/mismatched assets.

## Evidence limits

Previous physical Windows x64/Linux x64 functional acceptance remains recorded
separately. The new persistent installer has not been run on those physical
machines in this Mac-hosted round. Foreign runtime files were installed and
verified, not executed on Apple Silicon. Physical Intel Mac/Linux ARM64, Windows
GPU, abrupt power/USB loss and prolonged thermal endurance are not newly
accepted here. Existing app/runtime behavior was preserved; these limits must
remain visible in release notes.

## Authorized publication follow-up

The owner subsequently authorized full GitHub/Pages publication. The seven runtime/source assets are now hosted in component release `v1.0.0-rc.1` and were streamed again through their public URLs; every size and digest matched. Only then was verified `Published:true` metadata adopted for the application release. The evidence above remains the original local-provider acceptance; actual public delivery is a separate successful verification.
