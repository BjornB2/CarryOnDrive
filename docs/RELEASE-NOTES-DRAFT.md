# Release v1.0.2

Fixes startup after renaming a standalone launcher ([issue #1](https://github.com/BjornB2/CarryOnDrive/issues/1)). Previously, names such as `startlinux64` or `Start Windows (1).exe` failed the data-folder check: the browser opened, then the local server stopped.

- Standalone launchers for macOS, Windows x64, Linux x64 and Linux ARM64 can now be renamed. They use the adjacent `CarryOnData` folder instead of requiring a particular executable name.
- Existing legacy `Launchers` layouts retain their data root. A standalone launcher called `CarryOnServer` is no longer mistaken for a native Mac app bundle.
- Existing library material, models, preferences, indexes, maps and runtime pins are unchanged. There is no need to redownload content or rebuild an index for this fix.

**Validation:** full offline Go tests and vet passed. All four launchers were rebuilt and their architectures/hashes checked. The Mac Universal2 build passed strict signature checks, empty startup and five renamed-executable HTTP/API/reopen tests on Apple Silicon and through Rosetta, preserving the same library identity and content. These are isolated software tests; no new physical Windows/Linux or Intel Mac acceptance is claimed.

**Update:** close CarryOnDrive and replace the launcher files with this version. Keep `CarryOnData`. Download **CarryOnDrive-all-platforms.zip** to keep all four launchers together beside one data folder when switching computers.

The base installer contains no downloaded material. Runtime components and full corresponding source remain pinned to [v1.0.0-rc.1](https://github.com/BjornB2/CarryOnDrive/releases/tag/v1.0.0-rc.1). macOS is ad-hoc signed, not Apple-notarized. Original code is GPL-3.0-only; retained third-party notices, source and build records accompany the packages. SHA256SUMS covers the five ZIPs and source archive.

## Previous release: v1.0.1

Fixes map downloads failing with **“Protomaps HTTP 404: unexpected range”**. The previously pinned daily build expired under the provider’s one-week retention policy.

- All **127 download choices** are regenerated against an officially retained build: 42 European country/area triplets and the optional world overview.
- The source is the final Protomaps **4.15.1** build, dated **11 August 2026**. This deliberately older snapshot avoids relying on a daily file that will disappear again.
- Installed maps and their receipts remain available. New plans use separate source identities, files and resumable staging; old partial downloads are never mixed with the replacement source.
- HTTP 404/410 now produces an explicit unavailable-source error.
- GitHub browser checks reuse the allocated Mac runner, avoiding a separate runner request.

Actual checks downloaded and installed all three Andorra editions and the world overview in a temporary empty library, verified receipts and reads, and paused/resumed the Extended download. Full offline Go tests/vet, frontend build and map browser fixtures passed. Exact Mac Universal2 startup passed on Apple Silicon and through Rosetta, including browser reopening. Hosted platform tests are recorded in the source workflow. These do not replace physical Windows/Linux hardware acceptance.

**Update:** close the app and replace the launcher files with this version. Keep `CarryOnData`. Select the maps again from the current download list; old failed entries may still refer to the expired edition. Download **CarryOnDrive-all-platforms.zip** to keep all four launchers together beside one `CarryOnData` folder when switching computers.

The base installer contains no downloaded material. Runtime/model bytes and index identities are unchanged. Runtime components and full corresponding source remain pinned to [v1.0.0-rc.1](https://github.com/BjornB2/CarryOnDrive/releases/tag/v1.0.0-rc.1). macOS is ad-hoc signed, not Apple-notarized. Original code is GPL-3.0-only; retained third-party notices, source and build records accompany the packages. SHA256SUMS covers the five ZIPs and source archive.
