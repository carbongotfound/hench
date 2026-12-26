#!/bin/sh
# Puts Hench in Applications on a Mac. A copy fetched this way isn't stopped by macOS, which a browser download is, since
# the app isn't notarized by Apple.
set -e
[ "$(uname -sm)" = "Darwin arm64" ] || { echo "This is for Macs with an Apple chip."; exit 1; }
to=/Applications/Hench.app; [ -w /Applications ] || { mkdir -p "$HOME/Applications"; to="$HOME/Applications/Hench.app"; }
dir=$(mktemp -d); trap 'rm -rf "$dir"' EXIT
curl -fsSL https://github.com/carbongotfound/hench/releases/latest/download/Hench-Mac.zip -o "$dir/Hench-Mac.zip"
ditto -xk "$dir/Hench-Mac.zip" "$dir"
codesign --verify --deep "$dir/Hench.app"
rm -rf "$to"; mv "$dir/Hench.app" "$to"
open "$to" # it tells an older copy that is still running to quit
echo "Hench is in $(dirname "$to") and open. It tells you when there is a new version."
