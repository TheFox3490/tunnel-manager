#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ -x .local/go/bin/go ]; then
    export PATH="$PWD/.local/go/bin:$PATH" GOPATH="$PWD/.local/modules" GOCACHE="$PWD/.local/cache"
fi
app="dist/Tunnel Manager.app"
contents="$app/Contents"
mkdir -p "$contents/MacOS" "$contents/Resources"
go build -ldflags="-s -w" -o "$contents/MacOS/TunnelManager" .
icons=$(mktemp -d)/Tunnel.iconset
mkdir "$icons"
for n in 16 32 128 256 512; do
    sips -z "$n" "$n" icon.png --out "$icons/icon_${n}x${n}.png" >/dev/null
    sips -z "$((n*2))" "$((n*2))" icon.png --out "$icons/icon_${n}x${n}@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$contents/Resources/Tunnel.icns"
cat > "$contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Tunnel Manager</string>
<key>CFBundleExecutable</key><string>TunnelManager</string>
<key>CFBundleIdentifier</key><string>local.tunnelmanager.demo</string>
<key>CFBundleIconFile</key><string>Tunnel.icns</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>11</string>
<key>CFBundleShortVersionString</key><string>0.7.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
codesign --force --sign - "$app"
codesign --verify --strict "$app"
du -sh "$app"
