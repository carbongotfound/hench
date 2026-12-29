#!/bin/sh
# Only on this branch: with another app in front, does the first click count on the lineup, and not below it?
W=$1; t=$(mktemp -d); bad=0
cat > $t/web.py <<'P'
import http.server
class H(http.server.BaseHTTPRequestHandler):
    def log_message(s,*a): pass
    def do_GET(s):
        if 'say' in s.path: print(s.path.split('?')[1],flush=True); b=b''
        else: b=b'<body style="margin:0;height:100vh;background:#345"><script>addEventListener("click",e=>fetch("/say?"+(e.clientY<172?"top":"below")))</script>'
        s.send_response(200); s.send_header('Content-Type','text/html'); s.send_header('Content-Length',str(len(b))); s.end_headers(); s.wfile.write(b)
http.server.ThreadingHTTPServer(('127.0.0.1',9972),H).serve_forever()
P
cat > $t/c.swift <<'S2'
import Cocoa
let l = (CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as! [[String: Any]]).filter { ($0[kCGWindowLayer as String] as? Int) == 0 }
func box(_ w: [String: Any]) -> CGRect { CGRect(dictionaryRepresentation: w[kCGWindowBounds as String] as! NSDictionary)! }
let me = Int(CommandLine.arguments[1])!, low = Double(CommandLine.arguments[2])!, high = Double(CommandLine.arguments[3])!
guard let w = l.first(where: { ($0[kCGWindowOwnerPID as String] as? Int) == me && box($0).height > 300 }) else { print("no window"); exit(1) }
let r = box(w)
print("in front:", NSWorkspace.shared.frontmostApplication?.localizedName ?? "?", "window", r)
for y in stride(from: r.minY + low, to: r.minY + high, by: 15) { for x in stride(from: r.minX + 120, to: min(r.maxX, 1000), by: 25) {
    let p = CGPoint(x: x, y: y)
    if y < 740, let top = l.first(where: { box($0).contains(p) }), (top[kCGWindowOwnerPID as String] as? Int) == me {
        for t in [CGEventType.mouseMoved, .leftMouseDown, .leftMouseUp] { CGEvent(mouseEventSource: nil, mouseType: t, mouseCursorPosition: p, mouseButton: .left)!.post(tap: .cghidEventTap); usleep(120000) }
        print("clicked", p); exit(0)
    } } }
print("covered"); exit(1)
S2
swiftc $t/c.swift -o $t/c; python3 $t/web.py > $t/said & S=$!; sleep 1
"$W" http://127.0.0.1:9972/ & P=$!; sleep 6
front() { open -a Calculator; sleep 4; } # small, so it doesn't cover the window
is() { got=$(cat $t/said | tr '\n' ' '); [ "$got" = "$1" ] && echo "PASS $2 ($got)" || { echo "FAIL $2 (got '$got', wanted '$1')"; bad=1; }; }
front; $t/c $P 60 160; sleep 2; is "top " "the first click on the lineup counts with another app in front"
front; $t/c $P 250 600; sleep 2; is "top " "below it the first click only brings the window forward"
$t/c $P 250 600; sleep 2; is "top below " "and the second one counts"
kill $P $S; pkill -x Calculator; exit $bad
