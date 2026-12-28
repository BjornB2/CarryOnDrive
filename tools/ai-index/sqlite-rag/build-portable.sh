#!/bin/sh
# Build the auxiliary SQLite executables for package-portable.py on macOS.
# No dependencies are fetched. The tested host used Go 1.27 and Zig 0.14.1.
set -eu
dest=${1:?Usage: build-portable.sh STAGING_DIRECTORY}
mkdir -p "$dest/helper"
dest=$(cd "$dest/helper" && pwd)
cd "$(dirname "$0")"
export CGO_ENABLED=1 GOPROXY=off GOTOOLCHAIN=local
go mod verify
zig=${ZIG:-zig}
"$zig" version
for target in darwin-amd64 windows-amd64 linux-amd64 linux-arm64; do
  export GOOS=${target%-*} GOARCH=${target#*-}
  suffix=''
  ldflags='-s -w'
  unset CGO_CFLAGS CGO_LDFLAGS
  case "$target" in
    darwin-amd64)
      export CC=clang CGO_CFLAGS='-O2 -g -arch x86_64 -mmacosx-version-min=13.0' CGO_LDFLAGS='-arch x86_64 -mmacosx-version-min=13.0' ;;
    windows-amd64)
      export CC="$zig cc -target x86_64-windows-gnu"
      suffix='.exe' ;;
    linux-*)
      cpu=x86_64
      if [ "$GOARCH" = arm64 ]; then cpu=aarch64; fi
      export CC="$zig cc -target $cpu-linux-musl"
      ldflags='-s -w -extldflags=-static' ;;
  esac
  go build -mod=readonly -trimpath -buildvcs=false -ldflags="$ldflags" -o "$dest/sqlite-rag-$target$suffix" .
done
