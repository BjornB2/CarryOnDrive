# Release v1.0.1

Fixes map downloads failing with **“Protomaps HTTP 404: unexpected range”**. The previously pinned daily build expired under the provider’s one-week retention policy.

- All **127 download choices** are regenerated against an officially retained build: 42 European country/area triplets and the optional world overview.
- The source is the final Protomaps **4.15.1** build, dated **11 August 2026**. This deliberately older snapshot avoids relying on a daily file that will disappear again.
- Installed maps and their receipts remain available. New plans use separate source identities, files and resumable staging; old partial downloads are never mixed with the replacement source.
- HTTP 404/410 now produces an explicit unavailable-source error.
- GitHub browser checks reuse the allocated Mac runner, avoiding a separate runner request.

Actual checks downloaded and installed all three Andorra editions and the world overview in a temporary empty library, verified receipts and reads, and paused/resumed the Extended download. Full offline Go tests/vet, frontend build and map browser fixtures passed. Exact Mac Universal2 startup passed on Apple Silicon and through Rosetta, including browser reopening. Hosted platform tests are recorded in the source workflow. These do not replace physical Windows/Linux hardware acceptance.

**Update:** close the app and replace the launcher files with this version. Keep `CarryOnData`. Select the maps again from the current download list; old failed entries may still refer to the expired edition. Download **CarryOnDrive-all-platforms.zip** to keep all four launchers together beside one `CarryOnData` folder when switching computers.

The base installer contains no downloaded material. Runtime/model bytes and index identities are unchanged. Runtime components and full corresponding source remain pinned to [v1.0.0-rc.1](https://github.com/BjornB2/CarryOnDrive/releases/tag/v1.0.0-rc.1). macOS is ad-hoc signed, not Apple-notarized. Original code is GPL-3.0-only; retained third-party notices, source and build records accompany the packages. SHA256SUMS covers the five ZIPs and source archive.
