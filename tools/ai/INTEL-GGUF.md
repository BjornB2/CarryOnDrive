# Intel Mac GGUF

The b13646 release supplies a Mac arm64 package. For Intel use our local CPU build from [ggml-org/llama.cpp b13646](https://github.com/ggml-org/llama.cpp/releases/tag/b13646), commit `15dd768f9eafca0a24d9e2e063876d8034019a57`. The source tarball from [codeload](https://codeload.github.com/ggml-org/llama.cpp/tar.gz/refs/tags/b13646) used for this build had SHA-256 `4aab7231a1bc85fae25a3ce91778bef36dbd9dab5687cdc07d484eb44676d2b8`. The shipped archive includes the upstream MIT license. Target macOS 13.3 or later for the Accelerate functions, with SSE4.2 and BMI2. Metal is disabled.

Build on macOS with Apple Clang and CMake in a separate workspace outside any unrelated Git checkout. Ensure the generated build metadata matches the source commit, target and build number. The tested build used the following settings.

```sh
cmake -S llama.cpp-b13646 -B intel-build -DCMAKE_OSX_ARCHITECTURES=x86_64 \
  -DCMAKE_OSX_DEPLOYMENT_TARGET=13.0 -DCMAKE_BUILD_TYPE=Release \
  -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=OFF -DGGML_AVX=OFF -DGGML_AVX2=OFF \
  -DGGML_FMA=OFF -DGGML_F16C=OFF -DGGML_METAL=OFF -DGGML_ACCELERATE=ON \
  -DLLAMA_BUILD_TESTS=OFF -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_OPENSSL=OFF \
  -DLLAMA_BUILD_SERVER=ON -DLLAMA_BUILD_UI=OFF -DLLAMA_USE_PREBUILT_UI=OFF \
  -DGGML_OPENMP=OFF -DLLAMA_BUILD_TOOLS=ON
cmake --build intel-build -j 4 --target llama-server llama-completion llama-mtmd-cli
```

Check each executable with `lipo -archs` and `otool -L`. Expect x86_64 and system libraries only. Ad hoc sign and verify each binary with codesign. Bundle the three binaries and LICENSE in a gzip-compressed tar archive. Update the digest and size in `internal/library/intel_gguf.go` for every rebuild. Verify the archive against the pin before installing under `Software/ai-llama-mac-x64/`. No online package URL exists for the local build.

On Intel or under Rosetta, set COD_INTEL_GGUF to a fixture directory containing the pinned archive and catalog-pinned Qwen3.5-4B-Q4_K_M.gguf. Run `GOARCH=amd64 CGO_ENABLED=0 go test -run '^TestIntel' ./internal/library`. The test uses temporary APFS clones. Network access is denied to the completion process by the existing macOS launcher sandbox.
