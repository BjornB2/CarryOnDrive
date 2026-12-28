# Native SQLite + sqlite-vec build matrix

The embedded SQLite amalgamation and stock sqlite-vec C compile into the Go executable. CGO is required at build time; a system SQLite installation, Node, Docker and database servers are not required at runtime. Target system C/runtime libraries may still be linked. Compilation alone does not establish runtime correctness on another platform.

Use the pinned go.mod/go.sum and vec sources recorded in SHA256SUMS. The existing Go module cache must already contain dependencies: build-native.sh sets GOPROXY=off and GOTOOLCHAIN=local and uses -mod=readonly. It installs no compiler/SDK. Repeatable output requires matching Go, C compiler and SDK versions; the script records those plus Go build metadata and a SHA-256 file when the host hashing utility exists. Different toolchains are not promised to produce identical bytes.

| Target | Existing build-host prerequisites | Command |
| --- | --- | --- |
| Windows x64 | Windows x64, Go, POSIX shell such as existing MSYS2/Git Bash, MinGW-w64 x64 GCC (not MSYS-runtime GCC) | `./build-native.sh windows-amd64` |
| Linux x64 | Linux x64, Go, GCC/Clang, libc development files | `./build-native.sh linux-amd64` |
| Linux ARM64 | Linux ARM64, Go, GCC/Clang, libc development files | `./build-native.sh linux-arm64` |
| Mac Intel | macOS, Go, Apple clang, installed macOS SDK; Apple Silicon can cross-build with the same SDK | `./build-native.sh darwin-amd64` |
| Mac ARM | macOS, Go, Apple clang, installed macOS SDK | `./build-native.sh darwin-arm64` |

Set GO_BIN to the existing Go binary path (this workspace uses ../../.tools/go/bin/go). CC names an existing compiler executable; extra flags belong in CGO_CFLAGS/CGO_LDFLAGS. BUILD_DIR redirects outputs. The Mac script records the SDK and selects the architecture explicitly. MACOSX_DEPLOYMENT_TARGET defaults to 13.0, matching the existing Go 1.27 minimum (macOS Ventura); the SDK default was 27.0, so relying on that default would unnecessarily prevent use on older supported Macs. Do not select a deployment target below the Go toolchain minimum. Intel Macs unable to run macOS 13 are not supported by this toolchain.

Run `go test ./...` natively on each target before release. Native Windows x64, Linux x64 and Apple Silicon runtime acceptance is recorded separately in the main project platform reports. Physical Linux ARM64 and Intel Mac inference remain unperformed. This source/build matrix is not additional hardware acceptance. A Mac Intel compile or Rosetta run does not establish physical Intel validation.

SQLite Windows file URIs need forward slashes and `/X:/...` for an absolute drive pathname. Relative input is resolved by the native Go filepath implementation first. URL escaping preserves literal spaces, #, %, and Unicode without converting them into URI query/fragment syntax. Windows path-shape tests run on the host; they do not establish Windows/UNC/device-path runtime correctness.

Primary references: [SQLite URI filenames](https://www.sqlite.org/uri.html), [go-sqlite3 compilation](https://github.com/mattn/go-sqlite3#compilation), [Go CGO](https://pkg.go.dev/cmd/cgo).

Go minimum reference: [Go 1.27 macOS requirement](https://go.dev/doc/go1.27).
