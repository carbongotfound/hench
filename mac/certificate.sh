#!/bin/sh
# Once, on a Mac with gh signed in: makes the certificate every Mac build is signed with, so macOS keeps the permissions after an
# update. It goes to GitHub as a secret and stays in ~/.hench-certificate. Losing it means everyone has to allow Hench once more.
# Whoever has it can make an app that macOS takes for Hench, so it never goes into the repo.
set -e
d=~/.hench-certificate; umask 077; mkdir -p "$d"
if [ ! -f "$d/hench.p12" ]; then
  printf '[req]\ndistinguished_name=n\nx509_extensions=e\nprompt=no\n[n]\nCN=Hench\n[e]\nbasicConstraints=critical,CA:false\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=critical,codeSigning\n' > "$d/how"
  /usr/bin/openssl req -x509 -newkey rsa:2048 -nodes -days 7300 -config "$d/how" -keyout "$d/key.pem" -out "$d/cert.pem" 2>/dev/null
  /usr/bin/openssl pkcs12 -export -name Hench -inkey "$d/key.pem" -in "$d/cert.pem" -out "$d/hench.p12" -passout pass:hench
  rm "$d/key.pem" "$d/how"
fi
[ "$1" = local ] && exit
for r in hench hench-test; do base64 < "$d/hench.p12" | tr -d '\n' | gh secret set HENCH_CERT -R "carbongotfound/$r"; done
gh workflow run build.yml -R carbongotfound/hench-test -r beta || true # the next beta was waiting for this
echo "Done. Keep a copy of $d/hench.p12 somewhere safe."
