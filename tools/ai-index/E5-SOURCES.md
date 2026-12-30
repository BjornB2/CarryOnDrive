# E5-small runtime and model provenance

E5 is a separately selected download. Neither the launcher ZIP nor a fresh
installation contains model weights, an E5 add-on or library contents.
Published legacy Node/libzim/Ollama runtimes and Nomic bytes remain unchanged.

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
identity/provider; a voluntary upgrade builds a separate replacement.

## ONNX execution

The add-on reuses the already pinned Node executable and includes its own
native CPU provider and SQLite helper. Only the target's binary files remain.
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
flow. Those DLLs are not silently installed or bundled in this add-on. Native
clean-platform acceptance remains distinct from cross-compilation/Mac tests.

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

Build helpers using `build-native.sh` and `build-portable.sh`, Go 1.27.5, clang
on macOS and Zig 0.14.1 for other targets. Cross-building is not native hardware
acceptance. Then run:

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

The 8 GB baseline is total system RAM, not model file size. Use one CPU worker,
two threads and a small batch; free chat before indexing. Full application
memory/hardware acceptance is reported separately from isolated measurements.
