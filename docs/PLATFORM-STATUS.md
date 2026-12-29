# Platform test record

Application release `v1.0.1` is prepared from canonical source snapshot `87e4a7fc4924c66fd933e6f80dfa189ecbfc8d66`. Runtime component assets and pinned model/index identities remain unchanged at `v1.0.0-rc.1`.

## Application build status

| Target | SHA-256 |
|---|---|
| macos-universal | `bf2f6365df124b92f7f4aee61fc09a2b11f5e9c1902a9991a2239e1c9356f381` |
| windows-x64 | `5619c07847d3c6b9846057e84ef9fe1c8035f89ec4cc8275415e0c201f176f5c` |
| linux-x64 | `a902b008977e500dca68badd12758766455de72ebc3157f79781f4b000fd4dc0` |
| linux-arm64 | `bab41b03e65d3c29c10ac4bc3dae1a6277dc044a47335d48ab60bfa9e875b95e` |

All four files passed architecture/hash checks. The exact final Mac Universal2 passed strict ad-hoc signing, empty startup/setup/shutdown on Apple Silicon and through Rosetta, and authenticated browser reopening on Apple Silicon. See [APP-BUILD.json](APP-BUILD.json).

Earlier Mac Universal2 checks passed strict ad-hoc signature validation, actual empty full-process startup on Apple Silicon and through Rosetta, and same-profile browser reopening on Apple Silicon. Rosetta is not physical Intel-Mac acceptance.

The simplified ETA change passed targeted source/calibration/cache tests, frontend type/build checks and applicable AI setup/i18n fixtures. These software checks are not a performance benchmark or a promise that every forecast is accurate. The terminal prints a plain local origin; reopening is bounded to the running instance, its authorized browser profile and the existing idle timeout.

## Earlier actual empty-install rounds

Native Apple Silicon: real explicit runtime and Qwen2B/Nomic downloads from a loopback provider, real MLX answer, index pause/resume/query/reopen; PASS71.03s. All five indexer ZIPs were installed and verified as files. Foreign runtimes were not executed.

Rosetta x86_64 on Apple Silicon: real Intel engine/GGUF0.8B/Nomic setup, answer and semantic index/query/reopen; PASS49.59s. This is not physical Intel hardware.

Actual exFAT on CarryOn, isolated temporary folder: five runtime activations plus Nomic interruption/resume; PASS20.18s. Installation-only round; existing content/launchers/indexes/fallback unchanged and the temporary folder removed.

Real ZIM binding smoke: native ARM created/read/iterated one original ZIM article; Rosetta amd64 read the same article. Exact ZIP payloads/pins/modes verified before running.

See [detailed acceptance](RUNTIME-INSTALLATION-ACCEPTANCE.md), its bounded JSON evidence, [APP-BUILD.json](APP-BUILD.json) and [RELEASE-ARTIFACTS.json](RELEASE-ARTIFACTS.json). Public delivery was then verified independently by streaming every runtime/source asset from its real published URL.

## Previous physical baseline and limits

Physical Windows x64 and Linux x64 functional acceptance previously passed for the existing runtime bytes, including models, Nomic, offline reading/search/maps and restart. The new application changes have software-fixture coverage; they have not received a repeated physical round on those computers.

Physical Intel Mac and Linux ARM64, Windows GPU/Vulkan, abrupt USB/power loss, thermal endurance and exhaustive private collections remain unperformed. The low-power Linux laptop is substantially slower for AI; no Mac-like speed is promised. One isolated synthetic Linux null-byte observation remains in historical evidence; later save/open/restart checks passed without modifying user data.

The Mac launcher is ad-hoc signed, not Apple-notarized. MCP is Experimental. The all-platform ZIP includes every launcher, with no downloaded collection, runtime or model. See [known limitations](KNOWN-LIMITATIONS.md).
