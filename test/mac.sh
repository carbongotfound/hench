#!/bin/sh
# Runs on a real Mac at GitHub: opens the app, takes its picture, then lets an old copy update itself.
set -e
cd "$(dirname "$0")/.."; v=$(sed -n 's/^const version = "\(.*\)"/\1/p' main.go); t=$(mktemp -d); export HENCH_DATA=$t/data
here() { python3 - <<P
import json,urllib.request as u
c=json.load(open("$HENCH_DATA/config.json")); r=u.Request(f"http://127.0.0.1:{c['port']}/api/here",headers={"Cookie":"hench="+c["token"]}); print(json.load(u.urlopen(r,timeout=5))["$1"])
P
}
until_is() { for _ in $(seq "$2"); do [ "$(here version 2>/dev/null)" = "$1" ] && return; sleep 1; done; echo "FAIL: version is '$(here version)', wanted $1"; exit 1; }
codesign --verify --deep out/Hench.app; [ "$(out/Hench.app/Contents/MacOS/Hench --version)" = "$v" ]
open --env HENCH_DATA="$HENCH_DATA" out/Hench.app; until_is "$v" 30; sleep 8
pgrep -x HenchWindow || { echo "FAIL: no window"; exit 1; }
screencapture -x out/mac-window.png || true
# While a bot uses the screen or dictation is on, macOS thinks the app is open already. A click on its icon still has to open the window, or bring it to the front.
export HENCH_DATA; export DICTATION_HOME="$t/voice"; mkdir "$DICTATION_HOME"; echo '{"model":"base.en-q5_1","version":2}' > "$DICTATION_HOME/settings.json"
for how in HenchScreen "HenchScreen --esc" "HenchVoice --on"; do
  pkill -x HenchWindow; sleep 2; (sleep 60 | exec out/Hench.app/Contents/MacOS/$how) >/dev/null & sleep 4; pgrep -x "${how%% *}" || echo "($how needs a permission this Mac didn't give)"
  open out/Hench.app; sleep 8; pgrep -x HenchWindow || { echo "FAIL: no window with $how running"; exit 1; }
  open -a Calculator; sleep 4; open out/Hench.app; sleep 5; p=$(lsappinfo info -only pid "$(lsappinfo front)" | tr -dc 0-9)
  ps -o comm= -p "$p" | grep -q HenchWindow || { echo "FAIL: with $how in front is $(ps -o comm= -p "$p")"; exit 1; }
  [ "$(pgrep -x HenchWindow | wc -l)" -eq 1 ] || { echo "FAIL: more than one window"; exit 1; }
  pkill -x "${how%% *}"; pkill -x Calculator; echo "icon opens the window with $how"
done
pkill -x HenchWindow; pkill -x Hench; sleep 2

hdiutil attach -quiet out/Hench.dmg; codesign --verify --deep /Volumes/Hench/Hench.app; ls -d /Volumes/Hench/Applications /Volumes/Hench/.DS_Store /Volumes/Hench/.background.tiff
open /Volumes/Hench; sleep 6; screencapture -x out/mac-dmg.png || true; hdiutil detach -quiet -force /Volumes/Hench || true

mkdir "$t/web"; cp out/Hench-Mac.zip "$t/web/"; (cd "$t/web" && python3 -m http.server 9955 --bind 127.0.0.1 >/dev/null 2>&1 &)
echo "{\"tag_name\":\"v$v\",\"assets\":[{\"name\":\"Hench-Mac.zip\",\"digest\":\"sha256:$(shasum -a 256 out/Hench-Mac.zip | cut -d' ' -f1)\",\"url\":\"http://127.0.0.1:9955/Hench-Mac.zip\"}]}" > "$t/web/latest"
cp -R out/Hench.app "$t/Hench.app"; cp main.go "$t/main.go"
sed -i '' 's/^const version = .*/const version = "0.0.1"/' main.go
CGO_ENABLED=0 go build -ldflags "-X main.releases=http://127.0.0.1:9955/latest" -o "$t/Hench.app/Contents/MacOS/Hench" .; cp "$t/main.go" main.go
codesign --force --deep --sign - "$t/Hench.app"
"$t/Hench.app/Contents/MacOS/Hench" --serve --hidden & until_is 0.0.1 30
ask() { python3 - <<P
import json,urllib.request as u
c=json.load(open("$HENCH_DATA/config.json")); r=u.Request(f"http://127.0.0.1:{c['port']}/api/update",data=json.dumps({"do":"$1"}).encode(),headers={"Cookie":"hench="+c["token"],"Content-Type":"application/json"})
try: print(u.urlopen(r,timeout=90).read().decode())
except u.HTTPError as e: print("FAIL: $1:",e.read().decode()); raise SystemExit(1)
P
}
ask check; sleep 70; until_is 0.0.1 5; echo "waits for a yes"; ask now
until_is "$v" 60; codesign --verify --deep "$t/Hench.app"; pkill -x Hench; echo "updated itself from 0.0.1 to $v"
