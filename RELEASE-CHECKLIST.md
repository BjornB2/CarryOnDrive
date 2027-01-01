# Release checklist

Maintainer checklist for a concrete public release. The current local development deployment is not itself a published release. Complete this list against the final artifacts, not an earlier intermediate build.

## Publication scope

- [x] Owner selected GNU GPL version 3 only (`GPL-3.0-only`) for the project’s own code.
- [ ] Verify the official `LICENSE` is present in the final export and confirm ownership/reuse rights for the exact source and assets being published. Third-party terms remain separate.
- [ ] Review dependencies, embedded assets and attribution/notice obligations. Keep downloaded publications, software, firmware, models and personal material out of the source/release bundles unless distribution rights were separately established.
- [ ] Choose the public version/tag and prerelease/stability label. Write release notes with current features, known issues and real-versus-simulated test coverage.
- [ ] Confirm the actual minimum OS/runtime requirements for every target. Use the current platform test record: Apple Silicon, Windows x64 and Linux x64 passed bounded native functional acceptance; physical Intel Mac and Linux ARM64 acceptance remain unperformed. Do not retain obsolete wording that Windows indexing is still unverified.
- [ ] Review the source tree and Git history for personal paths, configuration, libraries, logs, conversations, tokens, private keys and generated/downloaded content. A clean working tree alone is not a history review.

## Build and package

- [ ] Build/test from a clean checkout with documented tools and locked dependencies. Verify that no private development cache or unreleased file is a hidden build dependency.
- [ ] Run applicable Go tests/vet, TypeScript/build and isolated browser regressions. Use fixtures by default; keep live downloads explicit and bounded.
- [ ] Confirm all five intended ZIPs and their launcher names. Finalize these planned names or update documentation/workflows together:
  - `CarryOnDrive-macos-universal.zip` — `Start macOS`
  - `CarryOnDrive-windows-x64.zip` — `Start Windows.exe`
  - `CarryOnDrive-linux-x64.zip` — `Start Linux x64`
  - `CarryOnDrive-linux-arm64.zip` — `Start Linux ARM64`
- [ ] After the project licence and third-party notices are reviewed, use `python3 tools/package-release.py --project . --build <staged-launchers> --artifact-plan <reviewed-artifact-plan.json> --out <new-output-folder>` to package the five launchers. Run with `--check-only` first. The helper does not upload files and refuses missing licence/notices, mismatched launcher hashes or an existing output folder. Unresolved blockers permit only explicit local `--candidate` packaging; candidate ZIPs are not cleared for publication. Keep the document tree and the entire `third-party/` notice set with each launcher.
- [ ] Each ZIP extracts into a usable folder with the expected layout and no downloaded library material. Check names with spaces, execution permissions and architecture.
- [ ] Compute SHA-256 over the **final ZIP bytes** and publish their checksum manifest. Verify the uploaded files against that manifest after upload.
- [ ] Verify macOS universal architectures and the actual signature status. Do not imply Apple notarization or Developer ID signing if absent.

## Runtime downloads and source

- [x] Implement five pinned indexing/Ollama runtime choices, the separate Intel Mac GGUF engine and a shared Nomic choice through the explicit queue. Preserve an initially empty installation and avoid downloads during startup, questions or indexing.
- [x] Verify archive/payload hashes, executable modes, extraction allowlists, cancellation/resume, staged activation and existing-library preservation with applicable software/browser checks.
- [x] Prepare and verify the corresponding runtime source/build/notice archive: `CarryOnDrive-ai-runtime-corresponding-source.tar.gz`, 526,199,190 bytes, SHA-256 `50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`. Preserve original third-party terms; do not claim legal certification or bit-identical rebuilding.
- [x] Record real empty-install native Apple Silicon and Rosetta-backed x86_64 setup/model/index/query/reopen results separately from earlier physical Windows/Linux acceptance. Foreign package storage is not execution acceptance.
- [x] Publish the six reviewed runtime assets and their matching source archive only as an authorized publication action. Verify final filenames, byte sizes and hashes against the exact release metadata.
- [x] Run `python3 tools/ai-index/activate-downloads.py --definitions internal/library/ai-runtime-downloads.json --out verified-runtime-downloads.json`. It must verify all seven remote assets before emitting `Published:true`; retain `Published:false` while future URLs are not available.
- [x] Review and use the activated metadata for the public application build, then recheck its source/artifact identities. The activation tool does not upload files or modify an installed app.

## Product acceptance

- [ ] Start and restart the exact release with a new empty library and a representative existing library. Confirm library identity, write/read-only behavior and safe shutdown.
- [ ] Verify a new library has zero downloaded documents, maps, water payloads, models or external software; technical download metadata is allowed.
- [ ] Test offline reading/search and the independent reading guide; distinguish index fallback from complete full-text search.
- [ ] Check model compatibility, separate RAM figures, total-RAM recommendation, shared dependencies and explicit Apple-only labeling.
- [ ] Verify selections across filters, additional-space totals, queue behavior, interruption/resume, integrity failures and confirmed removal. Incomplete files must not become installed.
- [ ] Check current map triplets/world option, partial/installed states and retained legacy identities. Validate extract plan identity separately from completed output hashes.
- [ ] Verify water-layer geometry, attribution, real pinned sizes/hashes and limited scope. Recheck changed source snapshots before updating metadata.
- [ ] Review EU guide gaps, older editions and language claims. Validate all translation keys/placeholders; record the actual quality review performed.
- [ ] Keep MCP marked Experimental. Do not describe partial CAD trials as complete reliable design automation.
- [x] Summarize received physical tests per OS/architecture in [docs/PLATFORM-STATUS.md](docs/PLATFORM-STATUS.md), including hashes and untested scope. This is received evidence, not final-package acceptance. Rosetta, cross-compilation, browser fixtures and mocked hardware are not substitutes for physical tests.

## Existing installations and final publication

- [ ] Prepare rollback instructions before replacing an existing installation. For managed CarryOn deployment, retain exactly one complete verified launcher fallback set; do not confuse this with backing up all user data.
- [ ] Close the app and hold exclusive write access during replacement. Preserve content, models, preferences, receipts and indexes. Verify all new and fallback launcher bytes before removing the preceding complete fallback set.
- [ ] Publish only the reviewed tag, source and artifact set. Do not copy a private working folder wholesale.
- [ ] Verify README, install/limitations/security pages, release notes and the website agree on status, filenames, supported targets and counts.
- [ ] Test final links at `Bjornb2/CarryOnDrive` and `https://Bjornb2.github.io/CarryOnDrive/` after publication. Remove draft wording only when the corresponding fact is true.
- [ ] Download each published asset afresh, check its hash and inspect its contents. Record results and remaining issues in the release notes.
