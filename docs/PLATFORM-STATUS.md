# Platform test record

The application release candidate is built from canonical source snapshot `dac2d4f51bce3b4694013e08a2812fc28daeb842`. Runtime component assets are hosted in `v1.0.0-rc.1`; application packages use `v1.0.0-rc.2`.

## Prepared application artifacts

| Target | Launcher SHA-256 | Current evidence |
|---|---|---|
| macos-universal | `2a4de6a072a26376c8b0b25abc4320554c8eb4b9862ad49cf164a7e54d726df6` | Universal2 strict ad-hoc signature; actual empty full-process startup on Apple Silicon and through Rosetta. Real fresh runtime/model/index rounds are recorded separately. |
| windows-x64 | `dfb3a84370ff38d755809cd5fd9f83b773b4db33f4b1defb0fe0dd7a787e8306` | New cross-build and architecture/hash checks. This is not a new physical installer/model execution round. |
| linux-x64 | `2f41ab2ba9188d5fa67b5ae51945fe8bda35b1a8191fbf898aa45188945f13a5` | New cross-build and architecture/hash checks. This is not a new physical installer/model execution round. |
| linux-arm64 | `3161fa24ec2200027ff267bfd82896e9141c4548284996d32531dc6034b300fb` | New cross-build and architecture/hash checks. This is not a new physical installer/model execution round. |

## Actual empty-install rounds

Native Apple Silicon: real explicit runtime and Qwen2B/Nomic downloads from a loopback provider, real MLX answer, index pause/resume/query/reopen; PASS71.03s. All five indexer ZIPs were installed and verified as files. Foreign runtimes were not executed.

Rosetta x86_64 on Apple Silicon: real Intel engine/GGUF0.8B/Nomic setup, answer and semantic index/query/reopen; PASS49.59s. This is not physical Intel hardware.

Actual exFAT on CarryOn, isolated temporary folder: five runtime activations plus Nomic interruption/resume; PASS20.18s. Installation-only round; existing content/launchers/indexes/fallback unchanged and the temporary folder removed.

Real ZIM binding smoke: native ARM created/read/iterated one original ZIM article; Rosetta amd64 read the same article. Exact ZIP payloads/pins/modes verified before running.

See [detailed acceptance](RUNTIME-INSTALLATION-ACCEPTANCE.md), its bounded JSON evidence, [APP-BUILD.json](APP-BUILD.json) and [RELEASE-ARTIFACTS.json](RELEASE-ARTIFACTS.json). Public delivery was then verified independently by streaming every runtime/source asset from its real published URL.

## Previous physical baseline and limits

Physical Windows x64 and Linux x64 functional acceptance previously passed for the existing runtime bytes, including models, Nomic, offline reading/search/maps and restart. The new persistent installer is covered by software fixtures and the Mac-hosted rounds above, not a repeated physical round on those computers.

Physical Intel Mac and Linux ARM64, Windows GPU/Vulkan, abrupt USB/power loss, thermal endurance and exhaustive private collections remain unperformed. The low-power Linux laptop is substantially slower for AI; no Mac-like speed is promised. One isolated synthetic Linux null-byte observation remains in historical evidence; later save/open/restart checks passed without modifying user data.

The Mac launcher is ad-hoc signed, not Apple-notarized. MCP is Experimental. The all-platform ZIP includes every launcher, with no downloaded collection, runtime or model. See [known limitations](KNOWN-LIMITATIONS.md).
