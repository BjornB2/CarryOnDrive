# Collected third-party texts

This directory contains license/copyright/notice texts and minimized existing extractor metadata, not dependency source trees, executables, font binaries, models or personal library data.

`inventory.json` is the index. Each retained text has a SHA-256 and either a relative source-package path or an immutable upstream URL. Lockfile package entries include exact versions and available integrity metadata. A `missing-license-text` status means no full text was recovered; it is not permission to omit a notice if that component is distributed. `extractorLockPackages` records the separately locked extractor dependencies and references existing exact-version notices.

The local collector is `publication/scripts/collect-notices.py` in the preparation workspace. It accepts explicit source, Go module-cache, Go toolchain, optional fallback-source and new-output paths; it makes no downloads and refuses to replace an existing output directory. It verifies installed npm versions before collecting. Source files with license-like filenames are excluded; only texts/explicit retained package metadata are copied.

Supplemental upstream texts were added after collection: PMTiles 4.5.0, qrcode-generator 2.0.4 and Chonkie chunk 0.9.3 use exact npm-version Git commits; boolbase 1.0.0 uses a pinned upstream revision with source bytes verified equal to the published package. Reproduce those additions using the immutable `sourceURL` and provenance fields in the inventory, then verify the recorded SHA-256. Do not fetch a moving default branch in their place.

`publication/scripts/fetch-extractor-notices.py` in the preparation workspace recovers remaining non-optional extractor dependency notices from official npm archives, verifies each lockfile integrity in memory and retains only notice text. It performs no package installation or source/binary extraction to disk. All 52 non-optional extractor lock entries have collected notice references; the 26 optional esbuild platform packages are inventoried but not distributed. The two retained `{}` metadata placeholders do not identify actual locked dependencies.

See [the main notices](../THIRD_PARTY_NOTICES.md) for scope and unresolved runtime/extractor gaps. No public release or completed corresponding-source offer is implied by this directory.
