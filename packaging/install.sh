#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Installs or updates Airtime on Debian 12 or 13.
#
#   curl -fsSL https://raw.githubusercontent.com/Azzzooiho/Airtime/main/packaging/install.sh | sudo bash
#
# It checks the machine first, downloads the latest release, refuses it unless
# its signature and checksum are right, and starts Airtime. Run it again to
# update: your settings, jumps and videos stay.
#
# Options (after "bash -s --" when piping):
#   --version X.Y.Z   this release instead of the latest
#   --deb FILE        this local package, without checking who made it
set -euo pipefail

REPO="Azzzooiho/Airtime"
API="https://api.github.com/repos/$REPO/releases"
DOWNLOADS="https://github.com/$REPO/releases/download"
# The keys in internal/release/signing.pub, separated by spaces. A test keeps
# the two the same.
SIGNING_KEYS=""
DATA=/var/lib/airtime
HELPER_DIR=/var/lib/airtime-helper
WORK=""

say()  { printf '\033[1m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33mNote:\033[0m %s\n' "$*" >&2; }
die()  { printf '\n\033[1;31mStopped:\033[0m %s\n' "$1" >&2; shift; printf '%s\n' "$@" >&2; exit 1; }

apt_install() {
  local out
  out="$(DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends -o DPkg::Lock::Timeout=300 \
    -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold "$@" </dev/null 2>&1)" ||
    die "Debian could not install $1." "$(tail -n 15 <<<"$out")"
}

check_system() {
  [ "$(id -u)" -eq 0 ] || die "This needs administrator rights. Put sudo before the command, as in the guide."
  [ "$(uname -m)" = x86_64 ] || die "Airtime needs a 64-bit Intel or AMD processor. This machine has: $(uname -m)."
  local os
  # In a subshell: the file defines names that this script uses too.
  # shellcheck disable=SC1091
  os="$(. /etc/os-release 2>/dev/null && echo "${ID:-} ${VERSION_ID:-} ${PRETTY_NAME:-}")" || os="unknown"
  case "$os" in
    "debian 12 "*|"debian 13 "*) ;;
    *) die "Airtime needs Debian 12 or 13. This machine has: ${os#* * }." "Nothing was changed." ;;
  esac
  [ -d /run/systemd/system ] || die "Airtime needs systemd, the part of Debian that starts services. This machine runs without it." "Nothing was changed."
  local free
  free="$(df -Pm /var/lib | awk 'NR==2 {print $4}')"
  [ "$free" -ge 1024 ] || die "Airtime needs at least 1 GB of free disk space. This machine has $free MB." "Nothing was changed."
  [ "$free" -ge 5120 ] || warn "only $((free / 1024)) GB of disk space is free. Videos need more, so keep an eye on Settings, Storage."
}

installed() { dpkg-query -W -f='${Status} ${Version}' airtime 2>/dev/null | sed -n 's/^install ok installed //p' || true; }

port() {
  local l
  l="$(sed -n 's/^ *AIRTIME_LISTEN=.*:\([0-9]*\) *$/\1/p' /etc/default/airtime 2>/dev/null | tail -n1 || true)"
  echo "${l:-8460}"
}

# answers PORT: something listens there on this machine.
answers() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }

# free_port: if another program has Airtime's port, take the next free one.
free_port() {
  local p
  p="$(port)"
  answers "$p" || return 0
  while answers "$p"; do p=$((p + 1)); done
  warn "another program uses port $(port), so Airtime takes port $p."
  printf '# Where Airtime listens; see the guide.\nAIRTIME_LISTEN=127.0.0.1:%s\n' "$p" > /etc/default/airtime
}

# download VERSION_OR_EMPTY: fetches a release into $WORK and checks it. Sets VERSION.
download() {
  [ -n "$SIGNING_KEYS" ] || die "Airtime has no published release yet, so there is nothing to install." "Nothing was changed."
  say "Looking for the ${1:-latest} release"
  if [ -n "$1" ]; then
    VERSION="$1"
  else
    local json
    json="$(curl -fsSL "$API/latest")" || die "GitHub did not answer, or there is no release yet. Try again in a few minutes." "Nothing was changed."
    VERSION="$(sed -n 's/.*"tag_name": *"v\([^"]*\)".*/\1/p' <<<"$json" | head -n1)"
  fi
  [[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || die "GitHub gave an answer that this installer does not understand." "Nothing was changed."
  local now
  now="$(installed)"
  if [ "$now" = "${VERSION/-/\~}" ]; then return; fi
  if [ -n "$now" ] && dpkg --compare-versions "$now" gt "${VERSION/-/\~}"; then
    die "Version $now is installed, and $VERSION is older. Going back could damage your data." "Nothing was changed."
  fi

  local base="$DOWNLOADS/v$VERSION" file="airtime_${VERSION}_amd64.deb" key comment=""
  say "Downloading Airtime $VERSION"
  { curl -fsSL -o "$WORK/$file" "$base/$file" && curl -fsSL -o "$WORK/checksums.txt" "$base/checksums.txt"; } ||
    die "The download failed. Check the internet connection and try again." "Nothing was changed."
  curl -fsSL -o "$WORK/checksums.txt.minisig" "$base/checksums.txt.minisig" ||
    die "Version $VERSION is not signed, so it may not be real." "Nothing was changed."
  for key in $SIGNING_KEYS; do
    comment="$(minisign -V -Q -P "$key" -m "$WORK/checksums.txt" 2>/dev/null)" && break
    comment=""
  done
  [ "$comment" = "airtime $VERSION" ] || die "The signature of version $VERSION is wrong, so it may not be real." "Nothing was changed."
  (cd "$WORK" && grep -E "^[0-9a-f]{64} [ *]$file\$" checksums.txt | sha256sum -c --quiet -) >/dev/null 2>&1 ||
    die "The file does not match its signed checksum: it is damaged or was changed." "Nothing was changed."
  say "The signature and checksum are right"
  DEB="$WORK/$file"
}

install_new() {
  say "Installing Airtime, and FFmpeg for the videos. This takes a few minutes."
  free_port
  apt_install "$DEB"
  # Kept so that a failed update can go back to this version.
  install -d -m 0700 "$HELPER_DIR"
  install -m 0600 "$DEB" "$HELPER_DIR/installed.deb"
}

# update: hands the release to the same helper as "Update now" in the app, which
# tests the new version and puts the old one back if it does not start.
update() {
  say "Updating from $(installed) to $VERSION"
  local answer state="" i
  # As the app's own user: the administrator never writes in a folder that the
  # app controls. The helper checks the files again.
  # shellcheck disable=SC2016 # $1 belongs to the inner shell
  tar -C "$WORK" -c . | runuser -u airtime -- sh -c 'rm -rf "$1" && mkdir -p "$1/$2" && tar -x -C "$1/$2"' sh "$DATA/updates" "$VERSION" ||
    die "The update could not be put ready." "Your version still runs."
  answer="$(curl -sS --unix-socket /run/airtime/helper.sock -d "{\"version\":\"$VERSION\"}" http://h/v1/update)" ||
    die "The update helper does not answer." "Your version still runs."
  runuser -u airtime -- rm -rf "$DATA/updates"
  if grep -q '"error"' <<<"$answer"; then
    die "The update was refused: $answer" "Your version still runs."
  fi
  for i in $(seq 600); do
    state="$(sed -n 's/.*"phase": *"\([^"]*\)".*/\1/p' "$HELPER_DIR/state.json" 2>/dev/null || true)"
    case "$state" in
      done) return ;;
      rolled_back) die "Version $VERSION did not start, so your old version is back. Nothing is lost." "Settings, About in Airtime shows why." ;;
      failed) die "The update failed. To see why, type: sudo journalctl -u airtime-update -n 50" ;;
    esac
    sleep 1
  done
  die "The update takes longer than 10 minutes. To follow it, type: sudo journalctl -fu airtime-update"
}

summary() {
  local p i address=""
  p="$(port)"
  for i in $(seq 60); do
    if curl -fsS -o /dev/null "http://127.0.0.1:$p/api/status" 2>/dev/null; then break; fi
    [ "$i" -lt 60 ] || die "Airtime is installed but does not start. To see why, type: sudo journalctl -u airtime -n 50"
    sleep 1
  done
  # The address puts the machine's name on a public list. Do it unasked only
  # when Tailscale already does so for something else here.
  if command -v tailscale >/dev/null && tailscale serve status --json 2>/dev/null | grep -q '"HTTPS"'; then
    timeout 60 airtime-connect >/dev/null 2>&1 </dev/null || true
  fi
  address="$(airtime-connect --show 2>/dev/null || true)"

  printf '\n'
  say "Airtime $(installed) is running, and starts with this machine."
  printf '\n'
  if [ -n "$address" ]; then
    printf '  Open this on your phone or computer. Tailscale must be on there too:\n\n    %s\n\n' "$address"
  else
    printf '  One more step: give Airtime an address for your phone. Type:\n\n    sudo airtime-connect\n\n'
  fi
  if [ -s "$DATA/setup-token" ]; then
    printf '  Your setup code, which works once:\n\n    %s\n\n' "$(cat "$DATA/setup-token")"
    printf '  To see it again, type: sudo airtime setup-code\n\n'
  fi
}

main() {
  local want=""
  VERSION="" DEB=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --version) want="${2:?--version needs a number}"; want="${want#v}"; shift 2 ;;
      --deb) DEB="$(readlink -f "${2:?--deb needs a file}")"; shift 2 ;;
      *) die "Unknown option $1." ;;
    esac
  done
  check_system
  WORK="$(mktemp -d)"
  trap 'rm -rf "$WORK"' EXIT
  say "Getting the list of Debian packages"
  apt-get update -qq || die "Debian's package list could not be fetched. Check the internet connection." "Nothing was changed."
  apt_install curl ca-certificates minisign
  if [ -n "$DEB" ]; then
    warn "this local package is installed without checking who made it."
    install_new
  else
    download "$want"
    if [ -z "$DEB" ]; then
      say "Version $VERSION is already installed and is the one you asked for"
      systemctl start airtime.service
    elif [ -n "$(installed)" ]; then
      update
    else
      install_new
    fi
  fi
  summary
}

# In a function, so that a download cut off half-way runs nothing.
main "$@"
