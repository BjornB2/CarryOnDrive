# Platform test record

Application release `v1.0.2` built from canonical source snapshot `deb5fa4d1b8ad5d418829a52a7dcf2d49755cdda`. Runtime components remain at `v1.0.0-rc.1`.

## Application build status

| Target | SHA-256 |
|---|---|
| macos-universal | `1fc4afbb5e6d17139b7a73935c663edc4a014119f7c5a66457190927cd6067e8` |
| windows-x64 | `a5eb033719700c110a4fe7cbff528c5173e7e0db9bbe0d8b12593d9c7fbead37` |
| linux-x64 | `d9382966ef33deecb8df878f0b046f9d231e4b7e8ae7ab79875c2154c023b0f4` |
| linux-arm64 | `b72c2d02e0e3aea8dff02052a5f0dffa8aff79370dc7f119658f00dca4802ec5` |

Full offline Go tests and vet passed on Apple Silicon. All four launchers passed architecture/hash checks. The Mac Universal2 binary passed strict ad-hoc signature checks and actual empty startup on Apple Silicon and through Rosetta. Five executable names per Mac architecture passed real local HTTP/API/session/shutdown and preserved the same library identity and sentinel after renaming. Browser opening was intercepted in these isolated tests.

The shared root-selection tests cover Windows/Linux names and legacy layouts; cross-compilation is not new physical Windows/Linux acceptance. Earlier functional rounds below remain historical. See [APP-BUILD.json](APP-BUILD.json) and [LOCAL-MAC-VERIFICATION.json](LOCAL-MAC-VERIFICATION.json).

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
