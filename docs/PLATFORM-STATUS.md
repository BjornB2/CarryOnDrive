# Platform test record

Application release `v1.0.0` is prepared from canonical source snapshot `286d23bdd9e329075cbd8182ed5b87ae4c8fe524`. Runtime component assets and pinned model/index identities remain unchanged at `v1.0.0-rc.1`.

## Application build status

| Target | SHA-256 |
|---|---|
| macos-universal | `820e5482c6a087e388f503225dba74fc045332f16bd008bd903e2d13a4fefeda` |
| windows-x64 | `43bbc764cdb530091887881f57a53ac23e7c9c7cc99b6e7152d81df91117643a` |
| linux-x64 | `0acc32b04a360a0339cca084c20ceba8f844d662e86a5be2aee2340f9813aa43` |
| linux-arm64 | `cebfa8f3dd32ff28095355468c57d12443715154baf12b5203b6dce81e0d4d52` |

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
