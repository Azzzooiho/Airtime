#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
# Installs, uses, updates, undoes and removes Airtime on a Debian machine with
# systemd. Usage: run.sh BASE_IMAGE RELEASES_DIR (from build.sh)
# shellcheck disable=SC2015,SC2016 # die always ends the script; quotes are meant for the other shell
set -euo pipefail
base="$1" rel="$(cd "$2" && pwd)"
here="$(cd "$(dirname "$0")" && pwd)"
name="airtime-test-$(tr -c 'a-z0-9\n' '-' <<<"$base")"
site="$(mktemp -d)"
chmod 755 "$site"
cp -r "$rel/." "$site/"
"$here/../e2e/clip.sh" "$site/clip.mp4"
docker rm -f "$name" >/dev/null 2>&1 || true
# shellcheck disable=SC2086 # several options
docker build -q ${BUILD_ARGS:-} --build-arg BASE="$base" -t "$name" "$here" >/dev/null
# shellcheck disable=SC2086
docker run -d --name "$name" ${RUN_ARGS:-} --privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock --tmpfs /tmp \
  -v "$site:/site:ro" "$name" >/dev/null
cleanup() {
  code=$?
  if [ $code -ne 0 ]; then
    echo "--- logs"
    docker exec "$name" journalctl -u 'airtime*' --no-pager -n 60 -o short || true
    docker exec "$name" cat /var/lib/airtime-helper/state.json || true
  fi
  docker rm -f "$name" >/dev/null 2>&1 || true
  rm -rf "$site"
  exit $code
}
trap cleanup EXIT
in_c() { docker exec "$name" "$@"; }
sh_c() { docker exec "$name" bash -euo pipefail -c "$1"; }
ok() { echo "ok: $*"; }
die() { echo "FAIL: $*" >&2; exit 1; }

for _ in $(seq 60); do
  case "$(in_c systemctl is-system-running 2>/dev/null || true)" in running|degraded) break ;; esac
  sleep 0.5
done

# A web server for the fake releases, made of systemd and shell only. And a
# stand-in for Tailscale that remembers what it is told to serve.
sh_c 'cat > /srv.sh <<"E"
#!/bin/bash
read -r _ path _; while read -r l && [ "$l" != $'"'"'\r'"'"' ]; do :; done
f="/site$path"; [ -f "$f" ] || { printf "HTTP/1.0 404 no\r\n\r\n"; exit; }
printf "HTTP/1.0 200 ok\r\nContent-Length: %s\r\n\r\n" "$(stat -c %s "$f")"; cat "$f"
E
chmod +x /srv.sh
cat > /etc/systemd/system/site.socket <<E
[Socket]
ListenStream=127.0.0.1:9000
Accept=yes
E
cat > /etc/systemd/system/site@.service <<E
[Service]
ExecStart=/srv.sh
StandardInput=socket
StandardOutput=socket
E
mkdir -p /etc/systemd/system/airtime.service.d
printf "[Service]\nEnvironment=AIRTIME_TEST_RELEASES=http://127.0.0.1:9000\n" > /etc/systemd/system/airtime.service.d/test.conf
systemctl daemon-reload; systemctl start site.socket'
fake_tailscale() {
  sh_c 'cat > /usr/bin/tailscale <<"E"
#!/bin/bash
case "$*" in
  "status --json --peers=false") printf "{\n  \"BackendState\": \"Running\",\n  \"Self\": {\n    \"DNSName\": \"box.tail1234.ts.net.\"\n  }\n}\n" ;;
  "serve status --json") cat /serve.json 2>/dev/null || echo "{}" ;;
  "serve --yes --bg --https=8460 http://127.0.0.1:8460") printf "{\"TCP\":{\"8460\":{\"HTTPS\":true}},\"Web\":{\"box.tail1234.ts.net:8460\":{\"Handlers\":{\"/\":{\"Proxy\":\"http://127.0.0.1:8460\"}}}}}" > /serve.json ;;
  "serve --yes --https=8460 off") rm /serve.json ;;
  *) echo "unexpected: $*" >&2; exit 1 ;;
esac
E
chmod +x /usr/bin/tailscale'
}
latest() { cp "$site/repos/Azzzooiho/Airtime/releases/$1.json" "$site/repos/Azzzooiho/Airtime/releases/latest"; }
# The installer as people run it: piped into bash, so it can never ask anything.
install_sh() { sh_c "cat /site/install.sh | bash" 2>&1; }
installed() { in_c dpkg-query -W -f '${Version}' airtime 2>/dev/null; }

# Refusals leave a clean machine clean.
for v in 0.9.3 0.9.4; do
  latest "$v"
  out="$(install_sh || true)"
  grep -q "Nothing was changed" <<<"$out" || die "the installer took $v: $out"
  in_c test ! -e /usr/bin/airtime || die "$v was installed"
done
ok "the installer refuses a changed and an unsigned release"

latest 0.9.0
out="$(install_sh)" || die "install: $out"
grep -q "running, and starts with this machine" <<<"$out" || die "summary: $out"
code="$(in_c airtime setup-code)"
grep -qF "$code" <<<"$out" || die "no setup code: $out"
grep -q "sudo airtime-connect" <<<"$out" || die "no next step: $out"
in_c systemctl is-enabled -q airtime.service || die "does not start with the machine"
ok "clean install of 0.9.0, with a setup code"

api="http://127.0.0.1:8460/api"
sh_c "curl -fsS -c /jar -d '{\"code\":\"$code\",\"username\":\"tester\",\"password\":\"three random words\"}' $api/setup >/dev/null
curl -fsS -b /jar $api/status | jq -r .csrf > /csrf"
post() { sh_c "curl -sS -b /jar -H \"X-CSRF-Token: \$(cat /csrf)\" -X POST -d '${2:-{\}}' $api/$1"; }
get() { sh_c "curl -fsS -b /jar $api/$1" 2>/dev/null || true; }
view() { get update; }

# A real video, inside the service's own cage.
sh_c "curl -fsS -b /jar -H \"X-CSRF-Token: \$(cat /csrf)\" --data-binary @/site/clip.mp4 '$api/videos?name=clip.mp4' >/dev/null"
for _ in $(seq 60); do
  s="$(get videos | jq -r '.. | .status? // empty' | head -n1)"
  case "$s" in ready|failed) break ;; esac
  sleep 0.5
done
[ "$s" = ready ] || die "video: $(get videos)"
ok "a video is processed inside the locked-down service"

in_c runuser -u airtime -- test ! -r /var/lib/airtime-helper || die "the app can read the helper's folder"
in_c runuser -u nobody -- curl -s --unix-socket /run/airtime/helper.sock http://h/v1/update >/dev/null 2>&1 && die "anyone can talk to the helper"
in_c runuser -u nobody -- ls /var/lib/airtime >/dev/null 2>&1 && die "other users can see the data"
ok "only the app can talk to the helper, and only the app can read its data"

offer() { latest "$1"; post update/check | jq -e --arg v "$1" '.latest==$v and .available' >/dev/null || die "offer $1: $(view)"; }
# update VERSION: press "Update now" and wait for the end; prints the phase.
update() {
  offer "$1"
  post update/install "{\"version\":\"$1\"}" >/dev/null
  for _ in $(seq 400); do
    p="$(view | jq -r --arg v "$1" '.. | objects | select(.phase? and .to?==$v) | .phase' 2>/dev/null | head -n1 || true)"
    case "$p" in done|rolled_back|failed) echo "$p"; return ;; esac
    sleep 0.5
  done
  echo timeout
}
[ "$(update 0.9.3)" = failed ] && [ "$(installed)" = 0.9.0 ] || die "changed package: $(view)"
[ "$(update 0.9.4)" = failed ] && [ "$(installed)" = 0.9.0 ] || die "unsigned: $(view)"
ok "Update now refuses a changed and an unsigned release"

# Ask the helper directly, as a hijacked app could.
sh_c 'install -d -o airtime /var/lib/airtime/updates; cp -r /site/dl/v0.9.3 /var/lib/airtime/updates/0.9.3; chown -R airtime /var/lib/airtime/updates'
direct() { in_c runuser -u airtime -- curl -sS --unix-socket /run/airtime/helper.sock -d "$1" http://h/v1/update; }
direct '{"version":"0.9.3"}' | grep -q not_genuine || die "helper accepted a changed package"
direct '{"version":"../../tmp"}' | grep -q bad_version || die "helper accepted a path"
direct '{"version":"0.8.0"}' | grep -q not_newer || die "helper accepted a downgrade"
direct '{"version":"0.9.1","command":"id"}' | grep -q bad_request || die "helper accepted an extra field"
sh_c 'rm -rf /var/lib/airtime/updates'
ok "the helper itself refuses bad requests"

sh_c 'echo "# my own note" >> /etc/default/airtime'
[ "$(update 0.9.1)" = "done" ] && [ "$(installed)" = 0.9.1 ] || die "good update: $(view)"
in_c grep -q "my own note" /etc/default/airtime || die "the settings file was replaced"
[ "$(get videos | jq '[.. | .status? // empty] | length')" = 1 ] || die "the video is gone"
in_c test ! -e /var/lib/airtime-helper/db || die "the temporary copy is still there"
ok "Update now to 0.9.1: still signed in, video and settings kept, temporary copy deleted"

[ "$(update 0.9.2)" = rolled_back ] && [ "$(installed)" = 0.9.1 ] || die "broken update: $(view)"
view | grep -q "broken on purpose" || die "no log: $(view)"
[ "$(get videos | jq '[.. | .status? // empty] | length')" = 1 ] || die "the video is gone after the undo"
in_c test ! -e /var/lib/airtime-helper/db || die "the temporary copy is still there after the undo"
ok "broken 0.9.2 undone, everything is back"
for _ in $(seq 20); do
  log="$(get activity)"
  [[ "$log" == *update_undone* && "$log" == *update_done* ]] && break
  sleep 1
done
[[ "$log" == *update_undone* && "$log" == *update_done* ]] || die "activity: $log"
ok "both results are in the activity list"

out="$(install_sh || true)"
grep -q "your old version is back" <<<"$out" && [ "$(installed)" = 0.9.1 ] || die "installer with the broken version: $out"
ok "the installer also undoes a broken update"
latest 0.9.0
out="$(install_sh || true)"
grep -q "0.9.0 is older" <<<"$out" && [ "$(installed)" = 0.9.1 ] || die "downgrade: $out"
fake_tailscale
sh_c 'echo "{\"TCP\":{\"443\":{\"HTTPS\":true}}}" > /serve.json'
latest 0.9.1
out="$(install_sh)" || die "same version: $out"
grep -q "already installed" <<<"$out" && grep -q "https://box.tail1234.ts.net:8460" <<<"$out" || die "same version: $out"
ok "the installer refuses an older version, and shows the private address"

# Power cut in the middle of an update.
sh_c 'systemctl stop airtime; mkdir -p /var/lib/airtime-helper/db; cp /var/lib/airtime/db/* /var/lib/airtime-helper/db/
  echo garbage > /var/lib/airtime/db/airtime.db; rm -f /var/lib/airtime/db/*-wal
  echo "{\"phase\":\"installing\",\"from\":\"0.9.1\",\"to\":\"0.9.2\",\"startedAt\":\"2026-01-01T00:00:00Z\"}" > /var/lib/airtime-helper/state.json
  systemctl is-enabled -q airtime-update.service; systemctl start airtime-update.service'
view | grep -q rolled_back || die "power cut: $(view)"
ok "recovers from a power cut during an update"

docker exec -i "$name" airtime reset-password <<<"four other random words" | grep -q "Sign in as tester" || die "reset-password"
[ -z "$(in_c find /var/lib/airtime -user root)" ] || die "root owns files: $(in_c find /var/lib/airtime -user root)"
sh_c "curl -fsS -d '{\"username\":\"tester\",\"password\":\"four other random words\"}' $api/login >/dev/null" || die "new password"
ok "sudo airtime reset-password works, and leaves no files of the administrator"

in_c airtime-connect --off >/dev/null
in_c test ! -e /serve.json || die "connect --off"
in_c airtime-connect | grep -q "https://box.tail1234.ts.net:8460" || die "connect"
ok "airtime-connect on and off"

in_c airtime-uninstall >/dev/null 2>&1
in_c test ! -e /usr/bin/airtime -a ! -e /var/lib/airtime-helper -a ! -e /serve.json -a -s /var/lib/airtime/db/airtime.db || die "uninstall: $(in_c ls -d /usr/bin/airtime /var/lib/airtime-helper /serve.json 2>&1)"
ok "uninstall keeps the data"

# A machine where another program has the port, with the old data still there.
sh_c 'rm -f /usr/bin/tailscale; printf "[Socket]\nListenStream=127.0.0.1:8460\nAccept=yes\n" > /etc/systemd/system/other.socket
  cp /etc/systemd/system/site@.service /etc/systemd/system/other@.service; systemctl daemon-reload; systemctl start other.socket'
out="$(install_sh)" || die "second install: $out"
grep -q "takes port 8461" <<<"$out" || die "port: $out"
sh_c "curl -fsS -d '{\"username\":\"tester\",\"password\":\"four other random words\"}' http://127.0.0.1:8461/api/login >/dev/null" || die "the old account is gone"
ok "installs next to another program on its port, and finds the old data"

docker exec -i "$name" airtime-uninstall --delete-data <<<"no" >/dev/null 2>&1 && die "deleted without the name"
in_c test -s /var/lib/airtime/db/airtime.db || die "data gone too early"
docker exec -i "$name" airtime-uninstall --delete-data <<<"airtime" >/dev/null 2>&1
in_c test ! -e /var/lib/airtime || die "delete-data"
ok "deleting the data asks for the name first"
echo "PASS on $base"
