# Map download sources and preservation

CarryOnDrive 1.0.1 replaces expired daily-build download choices with metadata-only extract plans for an officially retained, superseded Protomaps patch build. There are 42 European country/area triplets (Compact zoom 12, Standard zoom 14, Extended zoom 15) and one optional world overview at zoom 6. Nothing is downloaded before the user selects it.

## Why the source changed

The previous source, `20261222.pmtiles`, returned HTTP404 after the provider removed it. Protomaps documents retention of the past week plus the final build for each patch version. A moving daily URL is therefore unsuitable for a fixed released download plan. See [official retention policy](https://docs.protomaps.com/basemaps/downloads) and [official build metadata](https://build-metadata.protomaps.dev/builds.json).

The replacement is the retained final build of patch **4.15.1**, dated **11 August 2026**. It is intentionally an older snapshot, rather than a newer daily build that will disappear again. This remains an external provider with its own availability policy; no permanent availability guarantee is claimed.

## Exact source identity

- URL: `https://build.protomaps.com/20260811.pmtiles`
- ETag: `"e4343a15fa4bf60f81112ba7784a3f73-512"`
- Size: `137295889397` bytes
- SHA-256 of exact 127-byte PMTiles header: `0ad3d5e1b680c0101399e9ada02355c859039149265ea3d500f93ac45baeed00`
- Tile payload interval: `[16384,136944963595)`

The generator only reads header, directories and metadata; tile payload requests are prohibited during plan generation. Geographic bounds and tile selection are regenerated against this source. Every complete plan has a content-addressed SHA-256 identity. Downloads verify the source header, ETag, total size and exact byte ranges before combining data. Output files receive an observed SHA-256 receipt; that is not represented as a publisher-provided whole-file checksum.

## Existing material

Old source definitions and plans remain available for validating and reading existing installed maps. Retired editions are shown only when installed; they are not offered as fresh download choices. New plan identities and versions have separate files and staging/checkpoints. An incomplete old download is never resumed against the replacement source. Source404/410 errors explicitly describe an unavailable map source. No installed map, preference, index or user document is converted or removed.

Vector data remains attributed to OpenStreetMap under ODbL and Protomaps. Existing Natural Earth geometry provenance and the explicitly bounded European areas remain unchanged.

## Bounded actual provider check

All three Andorra editions were downloaded and installed in a temporary empty library using the production Go download path: Compact 3,303,270 bytes; Standard 5,427,436 bytes; Extended 7,514,910 bytes. All three passed source/range checks, output receipt verification and MapBytes reads; the Extended check also paused and resumed its download. The complete bounded round took 55.01 seconds. No user drive or existing material was accessed. Plan generation fetched 50,460,683 bytes of metadata and no tile payload. The new optional world overview is 44,759,671 bytes. These are native Mac/provider tests, not fresh physical Windows/Linux acceptance.

The optional world overview also passed a real isolated production-route download, receipt verification and read: 44,759,671 bytes in 6.324 seconds.
