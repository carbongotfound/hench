#!/bin/sh
# Builds everything into out/. GitHub runs this on a Mac for each release. On Linux it works too, but the Mac app then has no window of its own and uses Chrome.
# Needs Go 1.27, makensis for the Windows installer, and codesign (on a Mac) or rcodesign.
set -e
cd "$(dirname "$0")"; export CGO_ENABLED=0 GOFLAGS=-mod=vendor; mkdir -p out
v=$(sed -n 's/^const version = "\(.*\)"/\1/p' main.go)
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o out/Hench.exe .
makensis -V2 -DVERSION="$v" win/setup.nsi
app=out/Hench.app; rm -rf "$app"; mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$app/Contents/MacOS/Hench" .
cp icon.icns "$app/Contents/Resources/Hench.icns"; cp ui/name.ttf ui/sans.ttf "$app/Contents/Resources/"
cat > "$app/Contents/Info.plist" <<P
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Hench</string>
<key>CFBundleIdentifier</key><string>app.hench</string>
<key>CFBundleExecutable</key><string>Hench</string>
<key>CFBundleIconFile</key><string>Hench</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>$v</string>
<key>CFBundleVersion</key><string>$v</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
<key>NSLocalNetworkUsageDescription</key><string>So your other computers can reach your bots.</string>
</dict></plist>
P
if command -v swiftc >/dev/null; then for x in Window Screen; do swiftc -O -target arm64-apple-macos13 "mac/$(echo $x | tr WS ws).swift" -o "$app/Contents/MacOS/Hench$x"; done; fi
if command -v codesign >/dev/null; then codesign --force --deep --sign - "$app"; else rcodesign sign "$app"; fi
(cd out && rm -f Hench-Mac.zip && zip -qry Hench-Mac.zip Hench.app)
if command -v hdiutil >/dev/null; then d=$(mktemp -d); python3 -m venv "$d"; "$d/bin/pip" install -q dmgbuild==2.0.0; rm -f out/Hench.dmg; "$d/bin/dmgbuild" -s mac/dmg.py Hench out/Hench.dmg; rm -rf "$d"; fi
ls -l out
