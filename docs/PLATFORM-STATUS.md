# Platform test record

Application release `v1.0.4` built from canonical source `255a4babc19d597a8fb7f23a01dcd6a20bb6aaa4`. AI runtime components remain at `v1.0.0-rc.1`.

| Target | SHA-256 |
|---|---|
| macos-universal | `f1812d644727d539dc8f826555de091f02e7765073eb2bf5543868aa42572d10` |
| windows-x64 | `b0fdcf147ad6a35dfd56cd5dfbabcd830f84bcb6ce743e2887922b61dd61be4c` |
| linux-x64 | `b3d96f2f6e0bc40a2464adf7a275d9e70b983bde7c7c1a5f1539f99e99fe4124` |
| linux-arm64 | `5611f61fd03f91152bbc59affa10b675050060ed8117989dc49ce9c1d955526a` |

Full offline Go/vet and prerequisite/app-update/27locale/wizard/hardware Chrome fixtures PASS. Exact Mac Universal2 empty/rename regressions PASS on Apple Silicon and Rosetta. The clean Windows Server Core container test reproduced absent-MSVC loader failure, installed the verified official runtime and served an original ZIM article with actual Kiwix. This is container execution, not Windows desktop/UAC hardware acceptance. See [LOCAL-MAC-VERIFICATION.json](LOCAL-MAC-VERIFICATION.json) and [the CI run](https://github.com/BjornB2/CarryOnDrive/actions/runs/52532546366).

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
