#!/bin/sh
set -eu
launcher=$1
app="$launcher.app"
[ ! -e "$app" ] || exit 1
work=$(mktemp -d)
trap 'rm -f "$work/arm64" "$work/x86_64"; rmdir "$work" 2>/dev/null || true' EXIT
for arch in arm64 x86_64;do
 target=12.0; if [ "$arch" = x86_64 ]; then target=14.0; fi
 swiftc -O -target "$arch-apple-macosx$target" tools/CarryOnApp.swift -o "$work/$arch"
done
dest="$app"
app="$work/CarryOnDrive.app"
c="$app/Contents"
mkdir -p "$c/MacOS" "$c/Resources"
lipo -create "$work/arm64" "$work/x86_64" -output "$c/MacOS/CarryOnDrive"
cp -X "$launcher" "$c/MacOS/CarryOnServer"
cp -X tools/CarryOnDrive.icns "$c/Resources/"
cat >"$c/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>CarryOnDrive</string>
<key>CFBundleExecutable</key><string>CarryOnDrive</string>
<key>CFBundleIdentifier</key><string>nl.carryondrive.desktop</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>10.2.1</string>
<key>CFBundleShortVersionString</key><string>10.2.1</string>
<key>CFBundleIconFile</key><string>CarryOnDrive.icns</string>
<key>LSMinimumSystemVersion</key><string>12.0</string>
<key>LSMinimumSystemVersionByArchitecture</key><dict><key>x86_64</key><string>14.0</string><key>arm64</key><string>12.0</string></dict>
<key>NSHighResolutionCapable</key><true/>
<key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
</dict></plist>
PLIST

codesign --force --sign - --timestamp=none "$c/MacOS/CarryOnServer"
codesign --force --sign - --timestamp=none "$app"
codesign --verify --deep --strict --all-architectures "$app"
cp -RX "$app" "$dest"
rm -r "$app"
