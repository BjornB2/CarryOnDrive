# Platform test record

Application release `v1.0.3` built from canonical source snapshot `49909cf26e6c5778d249313ee50a41724de791fe`. Runtime components remain at `v1.0.0-rc.1`.

## Application build status

| Target | SHA-256 |
|---|---|
| macos-universal | `53d66c56bdf9083de98c0782d529320f1863c6eb8274f54c74c018a4ae0dc93b` |
| windows-x64 | `752190de7437f9746d921f43010d20771224b5b85daa456d6902f18dac8a7f3c` |
| linux-x64 | `338ae53502d565fe0df96e3e1ecdc9869a02e079b03499e527733c8435e82fa6` |
| linux-arm64 | `f5e3a4bde8415153badf0b61a7181635ad8dbdc5d411a8439b7b82835debbe91` |

Full offline Go tests/vet and browser fixtures for app notifications, settings save/offline/opt-out, all27locales, wizard and hardware warnings passed on Apple Silicon. All4binaries architecture/hash checked. Mac Universal2 empty HTTP/API startup, persistent opt-out/offline/current-version metadata and5renamed-executable identity/content tests passed on Apple Silicon and Rosetta. No new physical Windows/Linux/Intel acceptance is claimed. See [APP-BUILD.json](APP-BUILD.json) and [LOCAL-MAC-VERIFICATION.json](LOCAL-MAC-VERIFICATION.json).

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
