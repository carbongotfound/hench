#!/bin/sh
# Only on this branch: does just macOS's own popup come up, and do video and PDF work in the Mac's window?
mkdir -p /tmp/pics; t=$(mktemp -d); export HENCH_DATA=$t/data; A=/Applications/Hench.app; bad=0
post() { python3 - "$1" "$2" <<'P'
import json,os,sys,urllib.request as u
c=json.load(open(os.environ["HENCH_DATA"]+"/config.json")); r=u.Request(f"http://127.0.0.1:{c['port']}/api/{sys.argv[1]}",data=sys.argv[2].encode(),headers={"Cookie":"hench="+c["token"],"Content-Type":"application/json"})
try: print("  ",sys.argv[2],"->",u.urlopen(r,timeout=90).read().decode().strip()[:300])
except Exception as e: print("ERR",e)
P
}
ok() { if eval "$1"; then echo "PASS $2"; else echo "FAIL $2"; bad=1; fi; }
pic() { screencapture -x /tmp/p.png; sips -Z 1200 -s format jpeg /tmp/p.png --out /tmp/pics/$1.jpg >/dev/null; }
cat > $t/click.swift <<'S'
import Cocoa
let l = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID) as! [[String: Any]]
for w in l where (w[kCGWindowLayer as String] as? Int ?? 0) < 25 { print(w[kCGWindowOwnerName as String] ?? "", w[kCGWindowLayer as String] ?? "", w[kCGWindowBounds as String] ?? "") }
guard let r = l.first(where: { ($0[kCGWindowOwnerName as String] as? String) == "universalAccessAuthWarn" }).flatMap({ CGRect(dictionaryRepresentation: $0[kCGWindowBounds as String] as! NSDictionary) }) else { print("no popup window"); exit(1) }
let x = Double(CommandLine.arguments[1])!, y = Double(CommandLine.arguments[2])!, p = CGPoint(x: r.minX + r.width * x, y: r.minY + r.height * y)
for t in [CGEventType.mouseMoved, .leftMouseDown, .leftMouseUp] { CGEvent(mouseEventSource: nil, mouseType: t, mouseCursorPosition: p, mouseButton: .left)!.post(tap: .cghidEventTap); usleep(200000) }
S
swiftc $t/click.swift -o $t/click
sudo rm -rf $A; cp -R out/Hench.app $A; open --env HENCH_DATA="$HENCH_DATA" $A; sleep 14; pkill -x HenchWindow; osascript -e 'quit app "System Settings"' 2>/dev/null; sleep 2
for k in eyes hands; do
  echo "=== $k"; post screens "{\"id\":\"\",\"do\":\"allow\",\"text\":\"$k\"}"; sleep 5; pic popup-$k
  ok "pgrep -x universalAccessAuthWarn >/dev/null" "$k: macOS's popup is there"
  ok "! pgrep -x 'System Settings' >/dev/null" "$k: and the settings aren't"
  $t/click ${CX:-0.5} ${CY:-0.82}; for i in $(seq 30); do pgrep -x 'System Settings' >/dev/null && break; sleep 1; done; sleep 4; pic after-$k
  pgrep -x 'System Settings' >/dev/null && echo "the button opened the settings" || echo "the click missed the button"
  osascript -e 'quit app "System Settings"' 2>/dev/null; pkill -x 'System Settings'; pkill -f "HenchScreen --guide"; killall universalAccessAuthWarn 2>/dev/null; sleep 3
done
cat > $t/web.py <<'P'
import http.server,re,os,sys
D=sys.argv[1]
class H(http.server.BaseHTTPRequestHandler):
    def log_message(s,*a): pass
    def do_GET(s):
        n=s.path.strip('/').split('?')[0]
        if not n: b=b'<body style="background:#17181b;color:#fff;font:20px system-ui"><p id=o>waiting</p><video id=v src=/v.mp4 autoplay controls width=520></video><iframe src=/d.pdf width=520 height=390></iframe><script>setTimeout(()=>{o.textContent="video at "+v.currentTime.toFixed(1)+"s, "+v.videoWidth+" wide, fullscreen "+!!(v.requestFullscreen||v.webkitRequestFullscreen);fetch("/say?"+encodeURIComponent(o.textContent))},6000)</script>'; t='text/html'
        elif n=='say': print('WEB',s.path,flush=True); b=b''; t='text/plain'
        else: b=open(D+'/'+n,'rb').read(); t={'v.mp4':'video/mp4','d.pdf':'application/pdf'}[n]
        m=re.match(r'bytes=(\d+)-(\d*)',s.headers.get('Range') or ''); z=len(b)
        if m: i=int(m[1]); j=min(int(m[2] or z-1),z-1); s.send_response(206); s.send_header('Content-Range',f'bytes {i}-{j}/{z}'); b=b[i:j+1]
        else: s.send_response(200)
        s.send_header('Accept-Ranges','bytes'); s.send_header('Content-Type',t); s.send_header('X-Content-Type-Options','nosniff'); s.send_header('Content-Length',str(len(b))); s.end_headers(); s.wfile.write(b)
http.server.ThreadingHTTPServer(('127.0.0.1',9971),H).serve_forever()
P
echo "=== video and pdf"; python3 $t/web.py "$PWD/try" & W=$!; sleep 1; $A/Contents/MacOS/HenchWindow http://127.0.0.1:9971/ & sleep 12; pic webview; pkill -x HenchWindow; kill $W; pkill -x Hench; sleep 1; sudo rm -rf $A
exit $bad
