#!/bin/sh
# Builds everything into out/. GitHub runs this on a Mac for each release. On Linux it works too, but the Mac app then has no window of its own and uses Chrome.
# Needs Go 1.27, makensis for the Windows installer, and codesign (on a Mac) or rcodesign. Dictation (voice/) needs cargo and cmake, and only a Mac can
# build it for a Mac. The one for Windows comes from a Windows machine and waits in win/voice, see build.yml.
set -e
cd "$(dirname "$0")"; export CGO_ENABLED=0 GOFLAGS=-mod=vendor; mkdir -p out
v=$(sed -n 's/^const version = "\(.*\)"/\1/p' main.go); n=${v%%-*} # n: without -beta.1, for the places that only take numbers
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o out/Hench.exe .
makensis -V2 -DVERSION="$v" -DNUMBERS="$n" win/setup.nsi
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
<key>CFBundleShortVersionString</key><string>$n</string>
<key>CFBundleVersion</key><string>$n</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
<key>NSMicrophoneUsageDescription</key><string>For dictation, only if you turn it on. What you say is turned into text on this Mac.</string>
<key>NSLocalNetworkUsageDescription</key><string>So your other computers can reach your bots.</string>
</dict></plist>
P
if [ "$(uname)" = Darwin ]; then
  export MACOSX_DEPLOYMENT_TARGET=13.0; (cd voice && cargo build --release --locked); cp voice/target/release/hench-voice "$app/Contents/MacOS/HenchVoice"
  w=voice/target/whisper; [ -d $w ] || git clone -q --depth 1 -b b5907 https://github.com/ggml-org/whisper.cpp $w # the same version as on Windows, see pack in voice/core/src/engine.rs
  cmake -S $w -B $w/build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DGGML_METAL_EMBED_LIBRARY=ON -DGGML_NATIVE=OFF -DWHISPER_BUILD_TESTS=OFF >/dev/null
  cmake --build $w/build -j 4 --target whisper-server >/dev/null; mkdir "$app/Contents/Resources/engine"; cp $w/build/bin/whisper-server "$app/Contents/Resources/engine/"
fi
[ -f win/voice/HenchVoice.exe.gz ] || echo "NOTE: this Windows build has no dictation in it"
if command -v swiftc >/dev/null; then for x in Window Screen; do swiftc -O -target arm64-apple-macos13 "mac/$(echo $x | tr WS ws).swift" -o "$app/Contents/MacOS/Hench$x"; done; fi
# Signed with the same certificate each time, macOS keeps what the user allowed. Without one (HENCH_CERT, see mac/certificate.sh) every build is a stranger to it.
who=-
if [ -n "$HENCH_CERT" ]; then
  k=$(mktemp -d); echo "$HENCH_CERT" | base64 -d > "$k/c.p12"; security create-keychain -p x "$k/k.keychain"; security unlock-keychain -p x "$k/k.keychain"
  security import "$k/c.p12" -k "$k/k.keychain" -P hench -T /usr/bin/codesign >/dev/null; security set-key-partition-list -S apple-tool:,apple: -s -k x "$k/k.keychain" >/dev/null
  security list-keychains -d user -s "$k/k.keychain" $(security list-keychains -d user | tr -d '"')
  who=$(security find-identity "$k/k.keychain" | sed -n 's/.*) \([0-9A-F]\{40\}\) .*/\1/p' | head -1); rm "$k/c.p12"
fi
if command -v codesign >/dev/null; then [ ! -d "$app/Contents/Resources/engine" ] || codesign --force --sign "$who" "$app/Contents/Resources/engine/whisper-server"; codesign --force --deep --sign "$who" "$app"; codesign -d -r- "$app" 2>&1 | grep designated; else rcodesign sign "$app"; fi
(cd out && rm -f Hench-Mac.zip && zip -qry Hench-Mac.zip Hench.app)
if command -v hdiutil >/dev/null; then d=$(mktemp -d); python3 -m venv "$d"; "$d/bin/pip" install -q dmgbuild==2.0.0; rm -f out/Hench.dmg; "$d/bin/dmgbuild" -s mac/dmg.py Hench out/Hench.dmg; rm -rf "$d"; fi
ls -l out
