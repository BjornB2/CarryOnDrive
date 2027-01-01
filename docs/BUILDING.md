# Building release launchers

The released launchers include E5 indexing runtimes. An ordinary untagged `go build` remains an unbundled source-development build; it must not be substituted for a release artifact.

Use the Go version in `go.mod` and the locked Node/npm frontend dependencies. The release host needs `lipo` and `codesign` for the universal Mac executable. Cross-compilation verifies architecture and compilation, not execution on another computer.

## Stage public, verified inputs

The runtime ZIPs are build inputs, not checked-in binaries or private cache requirements. Obtain the five legacy indexer ZIPs named in `internal/library/ai-runtime-downloads.json`, using their exact public URLs, and the five E5 runtime ZIPs named in `internal/library/ai-e5-downloads.json`. These existing component/application-release URLs remain available. Do not fetch the model ZIP or model weights to build launchers.

Keep the two input sets in separate folders, then run:

```sh
npm ci
npm run build
python3 tools/ai-index/stage-bundled-runtimes.py \
  --runtime-dir /path/to/verified-legacy-runtime-zips \
  --e5-dir /path/to/verified-e5-runtime-zips
```

The staging helper verifies archive sizes, SHA256 identities and manifests, derives the E5-only Node/reader/helper subset, and compares it with the tracked independent pins. It excludes Ollama/MLX chat binaries and model weights. Outputs under `internal/library/bundled-ai/` are ignored build payloads. Normal builds must not use `--pin`; changing pins requires a new review.

## Build matching native slices

Use `CGO_ENABLED=0`, `GOTOOLCHAIN=local` and `GOTELEMETRY=off`. For example:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
  -tags cod_bundled_ai -trimpath -buildvcs=false \
  -o 'staged-launchers/Start Linux x64' ./cmd/launcher
```

Build `windows/amd64`, `linux/arm64`, `darwin/arm64` and `darwin/amd64` with the same tag. Combine the two Mac slices using `lipo -create`, then ad-hoc sign the universal file with `codesign --force --sign - --timestamp=none`. Verify it with `codesign --verify --strict --all-architectures` and check `lipo -archs`. The four final names are `Start macOS`, `Start Windows.exe`, `Start Linux x64` and `Start Linux ARM64`.

Record the clean source commit, actual build date, architecture, size and SHA256 for each artifact. Preserve the real build timestamps when packaging; do not introduce a fixed placeholder date.

## Retain notices and corresponding source

Before packaging, collect the exact text-only runtime notice dossier from those same verified staged inputs:

```sh
python3 tools/collect-bundled-ai-notices.py \
  --source . --out third-party/bundled-ai
```

The helper refuses an existing output folder. Review an existing collected dossier instead of overwriting it blindly. It verifies the outer ZIP and runtime-manifest hashes and each selected notice, excludes binaries/models, and records text identities. `tools/package-release.py` includes these texts in the single offline README.txt and combines only exact duplicates.

The original component preferred-form sources and build recipes remain publicly available in the existing [runtime corresponding-source archive](https://github.com/BjornB2/CarryOnDrive/releases/download/v1.0.0-rc.1/CarryOnDrive-ai-runtime-corresponding-source.tar.gz): 526,199,190 bytes, SHA256 `50d2175ed798ca660bfe412fe5c6e2f8b9eb594dea2abfab098c49e81900a667`. The current source archive also includes application/worker changes, subset staging, immutable descriptors and E5 helper source. See [third-party notices](../THIRD_PARTY_NOTICES.md) and [E5 provenance](../tools/ai-index/E5-SOURCES.md).

Use a reviewed artifact plan with `bundledAIRuntimes: true`, matching source provenance and no release blockers. Package the six ZIP choices: each of the five individual launchers plus README.txt, and all five launchers plus the same README.txt. No separate runtime/model assets are required for new ordinary releases. Keep older public component URLs intact for existing launchers. Source archives and checksums remain separate release assets.

Windows ARM64 is an experimental launcher/catalogue target; it embeds no built-in chat or E5-indexing runtime. Its PE machine is ARM64 (0xAA64). The other runtime input pins remain unchanged.
