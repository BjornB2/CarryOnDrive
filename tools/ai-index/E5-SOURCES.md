# E5-small runtime and model provenance

Release launchers embed their matching E5 CPU runtime and a minimal execution
base. The universal Mac launcher contains both architecture slices. First use
unpacks the matching verified payload locally without an HTTP request. Model
weights and library contents are not embedded. One shared E5 model is an explicit
download directly from its author. Published legacy Node/libzim/Ollama runtimes
and Nomic bytes remain unchanged for existing users.

## Model

Publisher: `intfloat/multilingual-e5-small`. Immutable revision:
`614241f622f53c4eeff9890bdc4f31cfecc418b3`.
Original source and retained model card:
<https://huggingface.co/intfloat/multilingual-e5-small/tree/614241f622f53c4eeff9890bdc4f31cfecc418b3>.
The upstream model card declares MIT. The original model card is retained
byte-for-byte with all authors, contributors, credits and citations; this is an
official quantized model, not a local conversion. The model's existing
`COD-DISTRIBUTION-NOTICES.txt` also retains the complete MIT permission/warranty
text from the linked E5 project repository. `E5-MODEL-LICENSE.txt` and the separate
`ModelLicense` entry in `e5-upstream-pins.json` pin its immutable official source
and original copyright line. CarryOnDrive does not add a model copyright claim.
The notice is excluded from `runtime-manifest.json`, so this legal-text addition
does not change model/config/tokenizer/manifest bytes or embedding identity.

`onnx/model_qint8_avx512_vnni.onnx`: 118,346,824 bytes, SHA-256
`dd476dd0c2514e9b9be83aeb3853fac0763e0bdf4a71645407587d77c48a2d88`.
The filename describes the publisher's quantization; its portable ONNX
operators also execute through the CPU provider on tested Apple Silicon.
Exact immutable URLs, sizes and hashes for all retained model/config files
are in `e5-upstream-pins.json`.

Embedding model: `multilingual-e5-small:int8`, 384 dimensions, `query: ` and
`passage: ` prefixes, attention-masked mean pooling, L2 normalization. The
complete database identity also pins model/tokenizer hashes, tokenizer
implementation, extractor and windowing configuration; see `e5-embedding.mjs`.
Long text is represented by overlapping token windows without silent truncation.
E5 and Nomic vectors are incompatible. Existing Nomic indexes retain their own
identity/provider; an explicitly selected rebuild creates a separate replacement.

## ONNX execution

The embedded E5 payload uses the pinned Node executable from its E5-only base
and includes its own native CPU provider and SQLite helper. Only the target's binary files remain.
Upstream npm install scripts, install-only dependencies, optional GPU files
`DirectML.dll` and `dxcompiler.dll` are omitted. No npm scripts run at build or
application startup. The CPU provider alone is requested.

| Target | ONNX Runtime / common | Binary |
|---|---|---|
| macOS Apple Silicon | 1.31.1 | darwin/arm64 |
| macOS Intel | 1.23.2 | darwin/x64 |
| Windows x64 | 1.31.1 | win32/x64 |
| Linux x64 | 1.31.1 | linux/x64 |
| Linux ARM64 | 1.31.1 | linux/arm64 |

The actual official 1.31.1 npm distribution omits the Intel Mac binary despite
its platform documentation. The retained 1.23.2 distribution contains it.
Version differences are recorded in provenance and do not relabel model bytes.

ONNX Runtime is MIT, copyright Microsoft Corporation. Original MIT license and
complete third-party notices for the exact release are bundled. Official source:
<https://github.com/microsoft/onnxruntime/tree/v1.31.1> and
<https://github.com/microsoft/onnxruntime/tree/v1.23.2>. Original npm tarball and
notice URLs/hashes are in `e5-upstream-pins.json`.

`ORT_DISABLE_TELEMETRY=1` is set before binding initialization. No model-hub
lookup or external inference is needed. The Windows native binding depends on
the Microsoft Visual C++ runtime, handled through COD's explicit prerequisite
flow. Portable setup can fetch the exact pinned installer directly from Microsoft
on any OS, for a later explicit offline installation on Windows. The installer
and those DLLs are not redistributed in launchers. Hash/signature/chain checks,
Microsoft EULA and UAC remain in place. Native clean-platform acceptance remains
distinct from cross-compilation/Mac tests.

## Tokenizer

`@huggingface/tokenizers` **0.3.0**, Apache-2.0, copyright Hugging Face,
is retained from its official npm distribution, including its original license.
This is the pure JavaScript implementation, with zero npm dependencies.
Source: <https://github.com/huggingface/tokenizers.js>. The original npm package
URL/hash/version is pinned. It loads only local JSON files. Compatibility tests
compare representative token IDs and retrieval with the earlier native reference.

## SQLite helper and preparation

The helper is original CarryOnDrive GPL-3.0-only code with SQLite/public domain,
`go-sqlite3` MIT and sqlite-vec MIT. Licenses are bundled. Exact corresponding
source is `tools/ai-index/sqlite-rag` in the same version's source archive,
including dependency pins and the retained sqlite-vec C code. The only new
incremental dimension accepted is 384 with the full explicit E5 identity;
legacy 768-dimensional behavior remains. Exact helper source-file checksums are
in `sqlite-rag/SHA256SUMS`. The driver module itself is not vendored here;
`sqlite-rag/DEPENDENCY-SOURCES.json` and its README identify the exact v1.14.32
proxy source ZIP and metadata retained in the published legacy corresponding-
source bundle, including immutable URLs, sizes and SHA-256 values.

The helper binaries retain their independently pinned payloads; changing them
requires updating the helper/source dossier together. Build helpers using
`build-native.sh` and `build-portable.sh`, Go 1.27.5, clang
on macOS and Zig 0.14.1 for other targets. Cross-building is not native hardware
acceptance. The retained v1.0.6 input add-ons can be reproduced with:

```
python3 tools/ai-index/package-e5.py --cache /path/to/private/pinned-inputs \
  --helpers /path/to/helper-directory --out /path/to/new-output \
  --tag v1.0.6 --fetch
```

`--fetch` explicitly permits pinned downloads; omit it for verified local
inputs only. The tool rejects altered input sizes/hashes, npm links/traversal,
missing bindings/helpers and existing output directories. It generates per-file
manifests, separately pinned distribution notices, six ZIPs, SHA256SUMS and
disabled download descriptors (`Published=false`). Real upstream/build file
dates are preserved. Source pins/scripts remain in the corresponding source.

## Embedded E5 base and release build

`stage-bundled-runtimes.py` verifies the immutable original runtime ZIPs and
creates an E5-only subset with independent per-file/archive pins in
`internal/library/e5-base-downloads.json`. It excludes `ollama/` and
`lib/ollama/` binaries, retaining exact Node, libzim, extraction, helper and
license bytes. It retains the full original distribution notice collection,
even when that collection describes more components than the subset contains.
Legacy manifests and installed directories are never modified. The reviewed
subset is installed separately under `Apps/AI/e5-base-<target>`.

The Node/libzim and retained support-library corresponding source stays available
in the immutable legacy `CarryOnDrive-ai-runtime-corresponding-source.tar.gz`:
<https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.0-rc.1/CarryOnDrive-ai-runtime-corresponding-source.tar.gz>.
Size 526,199,190 bytes; SHA256
`50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`.
The subset copies retained binaries without modifying their bytes, so their
existing source correspondence is preserved. The current source archive supplies
the new GPL application orchestration, subset recipe and its independent pins.
ONNX/tokenizer upstream source/license pins are documented above. Keep the
legacy source bundle available when distributing release launchers.

After obtaining the exact runtime inputs named in `ai-runtime-downloads.json`
and `ai-e5-downloads.json`, stage and build each native slice:

```
python3 tools/ai-index/stage-bundled-runtimes.py \
  --runtime-dir /path/to/legacy-runtime-zips --e5-dir /path/to/e5-runtime-zips
go build -tags cod_bundled_ai -trimpath -buildvcs=false ./cmd/launcher
```

Stage files are ignored build inputs, not model/library content in the source
archive. Ordinary staging verifies existing pins; `--pin` is reserved for an
explicitly reviewed subset change. Combine separately built Mac slices with
`lipo`, retaining both native payloads. An ordinary untagged `go build` remains
an unbundled source-development build and must not be used for release launchers.

## Resource adaptation

The 8 GB baseline means total system RAM, not model size or a fixed upper cap.
One worker chooses a bounded 1–8 ONNX thread budget and 8–32-row atomic commit
buffer using CPU capacity and available/reclaimable memory with system headroom.
Indexing briefly calibrates representative windows; model bytes, tokenization,
dimensions and vector identity remain unchanged. The Darwin reader accounts for
inactive/speculative pages because bundled Node22 otherwise reports only free
pages. It uses bounded cached local commands and conservative pressure/failure
fallbacks. No larger embedding model is selected automatically. Full hardware
acceptance is reported separately from isolated measurements; Linux ARM64's
retained native libzim binding requires glibc 2.39.
