#!/usr/bin/env bash
# Checks the files in dist-linux/: every architecture has to start and answer,
# and every kind of package has to install on its own distribution. Needs Docker.
set -euo pipefail
cd "$(dirname "$0")/../../dist-linux"
VERSION=$(sed -n 's/^var version = "\(.*\)"/\1/p' ../main.go)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

docker run --privileged --rm tonistiigi/binfmt --install all > /dev/null

port=18100
for f in SmartHub-linux-*.tar.gz; do
  port=$((port + 1))
  mkdir "$tmp/$port"
  tar -C "$tmp/$port" -xzf "$f"
  echo "{\"listen\":\"127.0.0.1:$port\",\"services\":[]}" > "$tmp/$port/SmartHub/smarthub.config.json"
  SMARTHUB_NOWINDOW=1 "$tmp/$port/SmartHub/smarthub" > "$tmp/$port/out" 2>&1 &
  pid=$!
  got=$(curl -fsS --retry 30 --retry-delay 1 --retry-connrefused "http://127.0.0.1:$port/api/config" || true)
  kill "$pid"
  if [[ $got != *"\"version\":\"$VERSION\""* ]]; then
    echo "FAILED: $f"; cat "$tmp/$port/out"; exit 1
  fi
  echo "ok: $f"
done

for f in SmartHub-linux-x86_64.AppImage SmartHub-linux-x86.AppImage; do
  [ "$(./$f --appimage-extract-and-run --version)" = "SmartHub $VERSION" ]
  echo "ok: $f"
done

# install <platform> <image> <command> <file>
install() {
  local got
  got=$(docker run --rm --platform "$1" -v "$PWD:/d:ro" "$2" sh -c "($3 /d/$4) >&2 && smarthub --version" || true)
  if [ "$got" = "SmartHub $VERSION" ]; then
    echo "ok: $4 on $2 ($1)"
  else
    echo "FAILED: $4 on $2 ($1)"
    failed=1
  fi
}
failed=0
dnf="dnf install -y --setopt=install_weak_deps=False"
zypper="zypper --non-interactive install --no-recommends --allow-unsigned-rpm"
install linux/amd64 debian:12 "dpkg -i" SmartHub-linux-x86_64.deb
install linux/386 debian:12 "dpkg -i" SmartHub-linux-x86.deb
install linux/arm64 debian:12 "dpkg -i" SmartHub-linux-arm64.deb
install linux/arm/v7 debian:12 "dpkg -i" SmartHub-linux-armhf.deb
install linux/amd64 fedora:latest "$dnf" SmartHub-linux-x86_64.rpm
install linux/arm64 fedora:latest "$dnf" SmartHub-linux-arm64.rpm
install linux/amd64 opensuse/tumbleweed "$zypper" SmartHub-linux-x86_64.rpm
install linux/amd64 archlinux:latest "pacman -U --noconfirm" SmartHub-linux-x86_64.pkg.tar.zst
install linux/amd64 alpine:latest "apk add --allow-untrusted" SmartHub-linux-x86_64.alpine.apk
install linux/386 alpine:latest "apk add --allow-untrusted" SmartHub-linux-x86.alpine.apk
install linux/arm64 alpine:latest "apk add --allow-untrusted" SmartHub-linux-arm64.alpine.apk
install linux/arm/v7 alpine:latest "apk add --allow-untrusted" SmartHub-linux-armhf.alpine.apk
exit $failed
