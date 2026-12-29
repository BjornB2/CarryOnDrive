# Release v1.0.1

Fixes map downloads failing with “Protomaps HTTP404: unexpected range”. The previous daily build expired under the provider’s one-week retention policy.

- Regenerates all127choices against the officially retained final patch4.15.1 build, dated11August2026:42country/area triplets and an optional zoom6world overview. This is intentionally an older retained snapshot, not a moving daily URL.
- Binds each plan to its sourceURL, ETag, size, header and byte offsets. New identities have separate files and resumable staging; no old partial data is mixed into a replacement.
- Preserves installed historical maps and their receipts. Retired editions remain readable/removable and count towards installed detail coverage. New choices remain visible even when an installed legacy edition has a newer date.
- Gives an explicit source-unavailable error for404/410.
- Reuses the allocated Mac CI runner for browser checks instead of requesting a separate runner, avoiding the queue failure in the previous source-check run.

Actual provider checks installed all three Andorra editions in an isolated empty library, verified receipts and MapBytes reads, and paused/resumed the Extended download. Source generation fetched metadata only; no map content is included in launchers. FullGo/vet and map browser fixtures passed locally. Physical Windows/Linux hardware rounds have not been repeated for this patch. Runtime/model bytes and index identities remain unchanged. See [map source dossier](MAP-DOWNLOADS.md), [platform record](PLATFORM-STATUS.md), [build record](APP-BUILD.json) and [known limitations](KNOWN-LIMITATIONS.md).

Download the recommended all-platformsZIP, close the app and replace only the launcher files. Keep CarryOnData. All four launchers should stay together beside the same CarryOnData folder for switching computers. The base installation contains no downloaded material. Runtime components and full corresponding source remain pinned to[v1.0.0-rc.1](https://github.com/BjornB2/CarryOnDrive/releases/tag/v1.0.0-rc.1).

Mac Universal2 is ad-hoc signed, not Apple-notarized. Original code is GPL-3.0-only; retained third-party notices and source/build records accompany the packages.
