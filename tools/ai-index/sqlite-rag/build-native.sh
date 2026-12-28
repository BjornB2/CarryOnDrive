#!/bin/sh
# Existing native compilers only; no downloads or runtime execution.
set -eu
build_source=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$build_source"
go_binary=${GO_BIN:-go}
target=${1:-}
case "$target" in
 darwin-arm64) target_os=darwin; target_arch=arm64; suffix= ;;
 darwin-amd64) target_os=darwin; target_arch=amd64; suffix= ;;
 linux-amd64) target_os=linux; target_arch=amd64; suffix= ;;
 linux-arm64) target_os=linux; target_arch=arm64; suffix= ;;
 windows-amd64) target_os=windows; target_arch=amd64; suffix=.exe ;;
 *) printf 'Usage: %s darwin-arm64|darwin-amd64|linux-amd64|linux-arm64|windows-amd64\n' "$0" >&2; exit 2 ;;
esac
host_os=$("$go_binary" env GOHOSTOS)
host_arch=$("$go_binary" env GOHOSTARCH)
[ "$host_os" = "$target_os" ] || { printf 'Native %s build host required; no toolchains are fetched.\n' "$target_os" >&2; exit 2; }
export CGO_ENABLED=1 GOOS="$target_os" GOARCH="$target_arch" GOPROXY=off GOTOOLCHAIN=local
case "$target_os" in
 darwin)
  export CC=${CC:-clang}
  SDKROOT=${SDKROOT:-$(xcrun --show-sdk-path)}; export SDKROOT
  MACOSX_DEPLOYMENT_TARGET=${MACOSX_DEPLOYMENT_TARGET:-13.0}; export MACOSX_DEPLOYMENT_TARGET
  if [ "$target_arch" = amd64 ]; then cpu_arch=x86_64; else cpu_arch=arm64; fi
  CGO_CFLAGS="${CGO_CFLAGS:--O2 -g} -arch $cpu_arch -mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET"; export CGO_CFLAGS
  CGO_LDFLAGS="${CGO_LDFLAGS:-} -arch $cpu_arch -mmacosx-version-min=$MACOSX_DEPLOYMENT_TARGET"; export CGO_LDFLAGS ;;
 linux)
  [ "$host_arch" = "$target_arch" ] || exit 2
  export CC=${CC:-gcc} ;;
 windows)
  [ "$host_arch" = amd64 ] || exit 2
  export CC=${CC:-x86_64-w64-mingw32-gcc}
  case "$("$CC" -dumpmachine)" in x86_64*-mingw32*) ;; *) printf 'MinGW-w64 x64 GCC required (not MSYS-runtime GCC).\n' >&2; exit 2;; esac ;;
esac
command -v "$CC" >/dev/null
build_dir=${BUILD_DIR:-"$build_source/build"}
mkdir -p "$build_dir"
artifact="$build_dir/sqlite-rag-$target$suffix"
"$go_binary" mod verify
"$go_binary" build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w' -o "$artifact" .
{
 printf 'target=%s\ncgo=1\n' "$target"
 "$go_binary" version
 printf 'compiler=%s\ncgo_cflags/cgo_ldflags:\n' "$CC"
 "$go_binary" env CGO_CFLAGS CGO_LDFLAGS
 "$CC" --version
 if [ "$target_os" = darwin ]; then printf 'sdk=%s\ndeployment_target=%s\n' "$SDKROOT" "$MACOSX_DEPLOYMENT_TARGET"; xcrun --show-sdk-version; fi
 "$go_binary" version -m "$artifact"
} > "$artifact.build-info.txt"
if command -v sha256sum >/dev/null 2>&1; then sha256sum "$artifact" > "$artifact.sha256";
elif command -v shasum >/dev/null 2>&1; then shasum -a 256 "$artifact" > "$artifact.sha256"; fi
printf 'Built %s (not executed).\n' "$artifact"
