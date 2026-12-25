#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
# Builds fake releases signed with a throwaway key into $1:
#   0.9.0  the starting point
#   0.9.1  a good update
#   0.9.2  a broken one: it damages the database and does not start
#   0.9.3  a good one whose package was changed after signing
#   0.9.4  a good one without a signature
# Needs web/dist, dist/third-party.txt, nfpm and minisign.
set -euo pipefail
out="$(mkdir -p "$1" && cd "$1" && pwd)"
cd "$(dirname "$0")/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
rm -rf "${out:?}/dl" "$out/repos"
minisign -G -W -p "$work/key.pub" -s "$work/key" >/dev/null
key="$(sed -n 2p "$work/key.pub")"
repo="$out/repos/Azzzooiho/Airtime/releases"
mkdir -p "$repo"

for v in 0.9.0 0.9.1 0.9.2 0.9.3 0.9.4; do
  rm -rf bin
  make -s build VERSION="$v" TEST_SIGNING_KEY="$key"
  if [ "$v" = 0.9.2 ]; then
    printf '#!/bin/sh\necho broken > /var/lib/airtime/db/airtime.db\necho "this version is broken on purpose"\nexit 1\n' > bin/airtime
  fi
  make -s deb VERSION="$v" >/dev/null
  dir="$out/dl/v$v"
  mkdir -p "$dir"
  mv "dist/airtime_${v}_amd64.deb" "$dir/"
  (cd "$dir" && sha256sum airtime_* > checksums.txt)
  minisign -S -s "$work/key" -m "$dir/checksums.txt" -t "airtime $v" >/dev/null
  printf '{"tag_name": "v%s","html_url":"https://github.com/x","body":"Notes for %s"}' "$v" "$v" > "$repo/$v.json"
done
echo x >> "$out/dl/v0.9.3/airtime_0.9.3_amd64.deb"
rm "$out/dl/v0.9.4/checksums.txt.minisig"
rm -rf bin
# The real installer, pointed at the fake releases and their key.
sed -e "s|^API=.*|API=http://127.0.0.1:9000/repos/Azzzooiho/Airtime/releases|" -e "s|^DOWNLOADS=.*|DOWNLOADS=http://127.0.0.1:9000/dl|" \
  -e "s|^SIGNING_KEYS=.*|SIGNING_KEYS=\"RWQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA $key\"|" packaging/install.sh > "$out/install.sh"
echo "releases ready in $out"
