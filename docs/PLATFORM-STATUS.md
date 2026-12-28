# Platform test record

Application release candidate `v1.0.0-rc.3` is built from clean canonical source snapshot `5cd0e625d64184ab780cee77ee6fe7d7abe97528`. Runtime component assets and pinned model/index identities remain unchanged at `v1.0.0-rc.1`.

## Candidate application artifacts

| Target | Launcher SHA-256 | Current evidence |
|---|---|---|
| macos-universal | `e9fe94b68067f75da9a1ca8350f167bd5666c12a59939c7e5c32ac664381971c` | Universal2 strict ad-hoc signature; actual empty full-process startup on Apple Silicon and through Rosetta; actual same-profile browser reopening on Apple Silicon. |
| windows-x64 | `57532177bee335cc84e2b619529d453ee908dd908b7b6f0f5a918bec62069c84` | Cross-build and architecture/hash checks. No new physical execution round for this candidate. |
| linux-x64 | `033cd2d1f0fb203860d4eef72a050fed7e01610d75960de8ee0b44200c32b9b6` | Cross-build and architecture/hash checks. No new physical execution round for this candidate. |
| linux-arm64 | `f3f2b07f3ffa0eb5b8e9bfad0bbecbd743ff242c65bd1da04b8ad23f636b3f63` | Cross-build and architecture/hash checks. No new physical execution round for this candidate. |

The Mac reopening smoke used the actual Universal2 launcher, a temporary empty installation and the same browser profile. Native ARM and Rosetta-backed empty startup passed. The opt-in smoke-test source was then corrected without changing production inputs; rebuilding all four launchers from the final source commit produced byte-identical files. Rosetta is not physical Intel-Mac acceptance.

The ETA changes passed targeted source/calibration/cache tests, the full Go suite and vet, frontend type/build checks and browser/i18n fixtures. These are software checks, not a performance benchmark or a claim that every source's forecast is accurate. The terminal prints a plain local origin; reopening is bounded to the running instance, its authorized browser profile and the existing idle timeout.

## Earlier actual empty-install rounds

Native Apple Silicon: real explicit runtime and Qwen2B/Nomic downloads from a loopback provider, real MLX answer, index pause/resume/query/reopen; PASS71.03s. All five indexer ZIPs were installed and verified as files. Foreign runtimes were not executed.

Rosetta x86_64 on Apple Silicon: real Intel engine/GGUF0.8B/Nomic setup, answer and semantic index/query/reopen; PASS49.59s. This is not physical Intel hardware.

Actual exFAT on CarryOn, isolated temporary folder: five runtime activations plus Nomic interruption/resume; PASS20.18s. Installation-only round; existing content/launchers/indexes/fallback unchanged and the temporary folder removed.

Real ZIM binding smoke: native ARM created/read/iterated one original ZIM article; Rosetta amd64 read the same article. Exact ZIP payloads/pins/modes verified before running.

See [detailed acceptance](RUNTIME-INSTALLATION-ACCEPTANCE.md), its bounded JSON evidence, [APP-BUILD.json](APP-BUILD.json) and [RELEASE-ARTIFACTS.json](RELEASE-ARTIFACTS.json). Public delivery was then verified independently by streaming every runtime/source asset from its real published URL.

## Previous physical baseline and limits

Physical Windows x64 and Linux x64 functional acceptance previously passed for the existing runtime bytes, including models, Nomic, offline reading/search/maps and restart. The rc3 changes are covered by software fixtures and the Mac-hosted rounds above, not a repeated physical round on those computers.

Physical Intel Mac and Linux ARM64, Windows GPU/Vulkan, abrupt USB/power loss, thermal endurance and exhaustive private collections remain unperformed. The low-power Linux laptop is substantially slower for AI; no Mac-like speed is promised. One isolated synthetic Linux null-byte observation remains in historical evidence; later save/open/restart checks passed without modifying user data.

The Mac launcher is ad-hoc signed, not Apple-notarized. MCP is Experimental. The all-platform ZIP includes every launcher, with no downloaded collection, runtime or model. See [known limitations](KNOWN-LIMITATIONS.md).
