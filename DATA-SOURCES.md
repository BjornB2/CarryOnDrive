# Catalog sources and data attribution

CarryOnDrive's GPL-3.0-only project license applies to original project code,
not to the publications, map data, models, programs or firmware described in
its catalog. A source being free to read or publicly downloadable does not
make it GPL-licensed or authorize a redistributed collection.

A new library starts without those payloads. The app contacts publishers only
as permitted by connection settings and chosen catalog/download actions. When
preparing a collection, retain its source information and comply with the
publisher's terms. Publication of this repository does not grant additional
rights to downloaded material.

## Source records

The catalog records the publisher, source URL, license description, version,
country/language and scope where available. Consult the entry's source
information and the original publisher for its exact terms. Current metadata
is retained in:

- `internal/library/guides.json`: country-specific official guide choices.
- `internal/library/openstax.json`: educational book choices.
- `internal/library/software.json`, `mlx.json`, `mlx-models.json`,
  `ollama-models/` and `radio-cli.json`: software, model and radio-tool choices.
- `internal/library/water*.json` and the matching `water_*.go` adapters:
  per-country water-data choices and normalization/snapshot logic.
- `internal/library/mapdata/` and map catalog code: required map headers,
  extraction plans, source identities and zoom/detail choices. These build
  inputs are not a preinstalled map collection.

Kiwix catalog entries refer to separately published ZIM collections. Individual
collections and their contents may have different licenses and attribution
requirements; a language selection does not mean all Wikipedia editions or
other collections have already been downloaded.

## Maps and water information

OpenStreetMap-derived data retains OpenStreetMap contributor attribution and
the applicable ODbL terms. Protomaps/source-provider attribution remains in the
map interface and source information. Natural Earth geometry used for the
country selector and website illustration is public-domain geographical data;
its upstream terms are at
<https://www.naturalearthdata.com/about/terms-of-use/>.

Water layers keep their individual source attribution and license descriptions,
including OpenStreetMap/ODbL and national-source terms such as CC BY, NLOD and
GeoNutzV where declared by their entries. Those labels do not imply identical
rights or national completeness. Keep the exact publisher/version/feature
provenance with any derived output; do not strip source properties.

Maps and water layers are for orientation. They are not certified navigation
charts, current notices to mariners or automatic route guidance. Missing
geometry/classes and regional coverage limits are described per source.

## Models, software and firmware

Models and runtimes have their own licenses. The project GPL does not replace
model terms, a runtime's source-distribution obligations or a software vendor's
installer conditions. Store-and-carry availability does not prove offline
installation or compatibility with every host computer or radio device.

The explicit fresh-install route and matching runtime source/build/notice
dossier have been implemented and verified locally. Five indexing/Ollama
runtime targets, the separate Intel Mac GGUF engine and one shared Nomic
embedding model are download choices, not preinstalled material. Runtime
archives contain technical software, not model weights or a user library.

The common source asset is
`CarryOnDrive-ai-runtime-corresponding-source.tar.gz`, 526,199,190 bytes,
SHA-256 `50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`.
Its file manifest, exact source identities, notices, patches and build recipes
accompany the runtime assets. Keep those original terms; this preparation is
not legal certification or a bit-identical rebuild claim. Technical source
details provide the matching `SourceCodeURL` after publication.

No release asset is online as a result of this work. Before a public app build
enables these runtime downloads, `tools/ai-index/activate-downloads.py` must
verify all six published runtime assets and the common source archive against
their actual sizes and hashes. The tool writes a new reviewed definition file;
it does not publish or install anything. Do not copy a populated development
drive into a release.

## Website examples

The website's original example documents and genuine desktop captures contain
no personal user library or conversations. Their capture/build provenance and
hashes are retained in `site/assets/PROVENANCE.md` and the screenshot manifest.
Font notices remain alongside the fonts. An image of a catalog choice shows
availability to choose, not an already downloaded or universally available
publication.
