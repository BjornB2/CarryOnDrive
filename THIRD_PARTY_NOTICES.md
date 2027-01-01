# Third-party software and asset notices

CarryOnDrive's own code is licensed under GNU GPL version 3 only; see [LICENSE](LICENSE). That choice does not replace the licenses of external code, fonts, data or downloaded material.

This notice set accompanies the source export and launcher-only release packages. It preserves actual license/copyright texts rather than treating SPDX labels alone as notices. Exact versions, collected-file hashes, lockfile identities, unresolved texts and source provenance are recorded in [third-party/inventory.json](third-party/inventory.json).

## Included notice sets

| Component | Scope and retained texts |
|---|---|
| Frontend npm dependencies | Every one of the 116 locked package entries is inventoried, including transitive dependencies, development tools and platform-specific optional packages. Exact-version locally available texts are retained under `third-party/npm/`. Inventory is broader than code actually bundled into a launcher. |
| PDF.js 5.4.624 | Apache license plus separate notices for CMaps, ICC profiles, Foxit/Liberation standard fonts, OpenJPEG, QCMS and JBIG2 WebAssembly components are preserved under `third-party/npm/pdfjs-dist_5.4.624/`. Do not replace these with the top-level Apache notice alone. |
| Go main module | All 16 required modules from `go.mod`, with actual license files and accompanying notices/patent notices available in their exact-version module caches. Includes the MongoDB driver's third-party notices. See `third-party/go/`. |
| Go toolchain | Go 1.27.5 LICENSE and PATENTS, retained under `third-party/go-toolchain/`. |
| Fonts | Roboto: Copyright 2011 The Roboto Project Authors. Noto Symbols: Copyright 2022 The Noto Project Authors. Inter: Copyright (c) 2016 The Inter Project Authors. Their complete SIL Open Font License 1.1 texts are retained under `third-party/assets/` and beside the original source font files. |
| Tracker-derived code | MIT license, Copyright (c) 2026 Tomi Tuhkanen, retained under `third-party/assets/tracker_source-snapshot/` and `web/tracker.LICENSE`. |
| Extractor provenance | Existing Project NOMAD Apache-2.0 and exact existing extractor notices/metadata retained under `third-party/extractor/`. Original extraction source/provenance remains in `tools/ai-index/`. Additional exact locked dependency notices were recovered from integrity-verified official npm archives and immutable upstream revisions; see `third-party/extractor-npm/`. |
| Separate SQLite indexer source | Exact `github.com/mattn/go-sqlite3` v1.14.32 license from the module cache, the existing SQLite-driver license and sqlite-vec MIT notice retained under `third-party/indexer-go/` and `third-party/indexer-assets/`. |

PMTiles 4.5.0 and qrcode-generator 2.0.4 do not include a standalone license text in the installed npm package. Their complete upstream LICENSE files were retrieved at the exact Git commits identified by the official npm version metadata. Those immutable source URLs and the retrieved text hashes are in the inventory. MurmurHash's complete MIT notice was extracted from the installed package's own README license section, with the original README hash recorded.

## Explicit collection gaps

The inventory does not mark a declared SPDX identifier or an empty metadata file as a collected license text.

- Platform-specific optional packages unavailable in the local installation remain inventoried with `missing-license-text`, rather than acquiring guessed notices from a different version. The installed `@napi-rs/canvas-darwin-arm64` and build-only `@rolldown/binding-darwin-arm64` packages also lack standalone texts in their package directories. Their parent-package notices are collected, but this is not evidence that all native component obligations have been satisfied. No optional native binary from this frontend notice inventory is copied separately into this text notice set. The reviewed indexing binaries embedded in launchers have the separate exact-payload dossier described below.
- Existing extractor entries `AI Doomsday_unknown` and `esm_unknown` contain only `{}` metadata. Neither identifies a real locked dependency, and neither constitutes a license text. They remain explicitly labeled historical placeholders. The old `boolbase` metadata is now linked to the complete ISC notice recovered from a pinned upstream revision whose `index.js` bytes exactly match the official 1.0.0 npm archive. `project-nomad-admin` metadata points to the actual retained Project NOMAD Apache text; it is not treated as an additional unnamed software component.
- The extractor's separate lockfile has 78 package entries. All 52 non-optional locked entries now have collected exact-version or exact-source-matched notices. The other 26 entries are optional esbuild platform binaries; they are inventoried and are not included in the source or launcher-only ZIPs. Native runtime payloads require their own payload-specific review below.
- Native runtime payloads have their own completed, exact-payload notice and corresponding-source/build dossier described below. Keep that dossier and the actual runtime notices with the distributed assets; this general source/launcher collection does not replace them.

These gaps must be assessed against the actual artifact contents before distribution. A dependency appearing in a lockfile does not prove that its code or optional binary is embedded in a particular launcher, and omission from the launcher does not authorize redistribution elsewhere.

## Catalog material and website

Catalog references do not relicense publications, maps, Kiwix collections, models, software installers or firmware. Those remain separate downloads under their publisher's terms. No such collection content or model weights are included in the source/launcher packages. Technical E5 runtime binaries are included as described below. Dataset attribution and scope are documented separately in `DATA-SOURCES.md` and the app's source information.

Website screenshots, example documents and fonts have separate provenance in `site/assets/PROVENANCE.md` in the source tree. Do not silently include personal documents or downloaded publications as examples.

## Runtime corresponding source

The five manifest-pinned indexing/Ollama runtime ZIPs and separate Intel Mac
GGUF engine are technical download choices, not preinstalled content. Each
indexer ZIP retains every original manifest-pinned payload and a separately
hash-pinned `COD-DISTRIBUTION-NOTICES.txt`; the Intel engine retains its MIT
notice. Nomic model weights are a separate explicit choice under their own
Apache-2.0 terms, with pinned manifest/config/params/license metadata.

The common `CarryOnDrive-ai-runtime-corresponding-source.tar.gz` asset is
526,199,190 bytes, SHA-256
`50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`.
Its 344-file manifest covers exact source variants, original licenses, immutable
upstream identities, source archives, patches and build recipes for the actual
runtime components. It includes Node/Ollama/native sources, released ZIM-binding
sources and dependencies, exact GNU support-library sourceRPMs, NOMAD/worker
variants and SQLite/sqlite-vec source. All archived file hashes were reread and
verified. Upstream preferred-form sources accompany the locked JavaScript
packages rather than relying solely on generated bundles.

Build and correspondence documentation is inside the source archive. These are
observed/source-provenance claims, not legal certification, a bit-identical
rebuild promise or additional physical-platform acceptance. General unmodified
compiler/system SDK tools are build prerequisites, not a preinstalled toolchain.

Runtime `SourceCodeURL` links expose the matching dossier through technical
source details. All six runtime assets and the common source archive are
published in component release `v1.0.0-rc.1`. The publication verifier checked
all seven public HTTPS downloads before `Published:true` definitions were
used to build original application build `v1.0.0-rc.2`.

## Embedded E5 indexing components

Application release 1.0.7 embeds each target’s E5 CPU runtime and a minimal
Node/libzim/extractor/SQLite prerequisite subset in its launcher. The universal
Mac executable includes both Mac targets. The subset excludes legacy Ollama/MLX
chat binaries and uses a separate directory and manifest; existing Nomic runtime
pins, models, indexes and partial jobs remain unchanged. First use prepares the
matching embedded runtime locally. No model weights are embedded.

The text-only `third-party/bundled-ai/` dossier retains exact COD distribution
notices, Node/native-binding licences and nested runtime/helper/tokenizer texts
from all ten verified base/add-on archives. Its inventory records each outer
archive SHA256 and each retained text’s size/hash. The collection helper verifies
outer archive size/hash, runtime-manifest hash and each text identity before
copying; it never includes model or binary payloads. These texts are included in
the single offline README.txt, with exact duplicate texts combined unchanged.

The Node/libzim/helper subset retains exact original component bytes from the
frozen legacy runtimes. Their complete preferred-form sources, build recipes and
notices remain available in the corresponding-source archive linked above:
https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.0-rc.1/CarryOnDrive-ai-runtime-corresponding-source.tar.gz
The 526,199,190-byte archive keeps SHA256
`50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`.
The current source archive additionally includes the subset-staging helper,
application worker changes, immutable descriptors and E5 helper source.

The shared E5 model is an explicit direct download from its official author,
with pinned file sizes/hashes; it is no longer hosted as a new application
release asset. Existing v1.0.6 asset URLs remain available to older launchers.

The shared model is the upstream `intfloat/multilingual-e5-small` quantized ONNX
model at revision `614241f622f53c4eeff9890bdc4f31cfecc418b3`.
Its original model card declares MIT and is retained without relabeling the
publisher's model. Distribution notices include the MIT permission text. Model
weights, tokenizer/configuration and pooling files retain their upstream terms;
the CarryOnDrive GPL does not replace them.

The platform add-ons use ONNX Runtime under Microsoft's MIT license, retaining
its original license and complete version-specific third-party notices. Four
targets use 1.31.1; Intel Mac uses 1.23.2 because the official 1.31.1 npm package
does not contain that target's native binary. The retained pure JavaScript
`@huggingface/tokenizers` 0.3.0 distribution includes its Apache-2.0 license.
The original CarryOnDrive SQLite helper is GPL-3.0-only; SQLite is public domain,
and the retained `go-sqlite3` driver and sqlite-vec code retain their MIT notices.
Microsoft Visual C++ prerequisites remain direct-Microsoft user downloads and
explicit installation choices. Neither the installer nor extracted Microsoft
CRT DLLs are redistributed in these launcher ZIPs.

Exact package contents, upstream identities and immutable hashes, source links,
helper build recipes and corresponding-source details are recorded in
[tools/ai-index/E5-SOURCES.md](tools/ai-index/E5-SOURCES.md) and its referenced
`e5-upstream-pins.json`. The helper source and retained C code are in
`tools/ai-index/sqlite-rag`; its documentation identifies the exact pinned
SQLite Go dependency source. These records do not promise a bit-identical
rebuild or add physical-platform acceptance claims.

## AI software archive validation

The AI software library additionally uses github.com/ulikunitz/xz v0.5.12 for XZ archive integrity checks. Its BSD-3-Clause license is retained under third-party/go/github.com_ulikunitz_xz_v0.5.12/LICENSE and is included in the offline release notices.
