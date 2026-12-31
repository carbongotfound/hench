#!/bin/sh
# Puts a beta that was built and tested on the branch `tests` of the public repo into a release of the private one. Run on the
# maker's Mac, which has the certificate: the build is locked with it, so nobody else can open it. Needs gh, signed in.
#   sh mac/beta.sh RUN [BRANCH]     RUN is the number of the run at GitHub, BRANCH where its code is in the private repo (next)
set -e
run=$1 branch=${2:-next} from=carbongotfound/hench to=carbongotfound/hench-test cert=$HOME/.hench-certificate/hench.p12
[ -n "$run" ] || { echo "Which run?"; exit 1; }
[ -f "$cert" ] || { echo "There's no certificate in $cert. This has to run on the Mac that made it."; exit 1; }
[ "$(gh api "repos/$from/actions/runs/$run" --jq .conclusion)" = success ] || { echo "That run didn't pass, so nothing gets released."; exit 1; }
[ "$(gh api "repos/$to" --jq .private)" = true ] || { echo "$to isn't private, so this stops here."; exit 1; }
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT
echo "Getting the build"
gh run download "$run" -R "$from" -n locked -D "$t"
P=$(printf 'hench-build%s' "$(base64 < "$cert" | tr -d '\n')" | shasum -a 256 | cut -d' ' -f1); export P
/usr/bin/openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 -md sha256 -pass env:P -in "$t/apps.enc" -out "$t/apps.tar"
mkdir "$t/out"; tar xf "$t/apps.tar" -C "$t/out"; cd "$t/out"; shasum -a 256 -c sums
unzip -q Hench-Mac.zip -d "$t/app"; codesign --verify --deep --strict "$t/app/Hench.app"; v=v$("$t/app/Hench.app/Contents/MacOS/Hench" --version)
case "$v" in v*-beta.*) ;; *) echo "$v isn't a beta, so this stops here."; exit 1;; esac
if gh release view "$v" -R "$to" >/dev/null 2>&1; then echo "$v is out already."; exit 1; fi
gh release create "$v" Hench-Setup.exe Hench.exe Hench.dmg Hench-Mac.zip -R "$to" --target "$(gh api "repos/$to/commits/$branch" --jq .sha)" --title "Hench ${v#v}" --notes "Beta" --prerelease --latest=false
echo "Done. Your computers offer $v within the hour, or right away with Settings, General, Check now."
