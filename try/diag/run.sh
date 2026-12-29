sw_vers; C="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"; "$C" --version; swiftc try/diag/d.swift -o /tmp/d
mkdir -p /tmp/w; echo '<title>Hench login</title><h1>Sign in</h1><input aria-label="Your email"><input type=password aria-label="Your secret">' > /tmp/w/index.html; (cd /tmp/w; python3 -m http.server 9970 >/dev/null 2>&1 &) ; sleep 1
go1() { echo "=== $1"; shift; h=$1; shift; "$C" --use-mock-keychain --no-first-run --no-default-browser-check --user-data-dir=$(mktemp -d) "$@" http://127.0.0.1:9970/ >/dev/null 2>&1 & P=$!; sleep ${WAIT:-6}; /tmp/d $P $h; kill $P; sleep 3; }
go1 "enhanced" AXEnhancedUserInterface
WAIT=1 go1 "enhanced, right after start" AXEnhancedUserInterface
go1 "manual and enhanced, as in the app" AXManualAccessibility,AXEnhancedUserInterface
go1 "nothing" AXNothing
go1 "forced, to compare" AXNothing --force-renderer-accessibility
