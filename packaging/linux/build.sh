#!/usr/bin/env bash
# Builds every Linux file of a release into dist-linux/.
# Needs Go, nfpm, mksquashfs, curl and the built interface (web/dist).
set -euo pipefail
cd "$(dirname "$0")/../.."

out=dist-linux
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
rm -rf "$out" && mkdir "$out"
VERSION=$(sed -n 's/^var version = "\(.*\)"/\1/p' main.go)
export VERSION PKG_ARCH BIN

# The AppImage launcher: a pinned release, checked against its hash
runtime=https://github.com/AppImage/type2-runtime/releases/download/20251108
declare -A runtime_sha=(
  [x86_64]=2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d
  [i686]=e72ea0b140a0a16e680713238a6f30aad278b62c4ca17919c554864124515498
  [aarch64]=00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444
  [armhf]=e9060d37577b8a29914ec12d8740add24e19ff29012fb1fa0f60daf62db0688d
)

# build <name in the file> <GOARCH> [GOARM]: the program and its portable archive
build() {
  local dir="$tmp/$1/SmartHub"
  mkdir -p "$dir"
  CGO_ENABLED=0 GOOS=linux GOARCH=$2 GOARM=${3:-} go build -trimpath -ldflags "-s -w" -o "$dir/smarthub" .
  cp LICENSE docs/logo.svg packaging/linux/smarthub.service "$dir/"
  tar -C "$tmp/$1" --owner=0 --group=0 -czf "$out/SmartHub-linux-$1.tar.gz" SmartHub
  BIN="$dir/smarthub"
}

# package <name in the file> <nfpm arch> <deb|rpm|apk|archlinux>...
package() {
  local name=$1 kind ext
  PKG_ARCH=$2
  shift 2
  for kind in "$@"; do
    case $kind in
      apk) ext=alpine.apk ;; # so nobody takes it for the Android app
      archlinux) ext=pkg.tar.zst ;;
      *) ext=$kind ;;
    esac
    nfpm package -f packaging/linux/nfpm.yaml -p "$kind" -t "$out/SmartHub-linux-$name.$ext" > /dev/null
  done
}

# appimage <name in the file> <runtime arch>
appimage() {
  local dir="$tmp/$1/AppDir"
  mkdir -p "$dir"
  cp "$BIN" "$dir/AppRun"
  cp packaging/linux/smarthub.desktop "$dir/"
  cp docs/logo.svg "$dir/smarthub.svg"
  cp docs/logo.svg "$dir/.DirIcon"
  curl -fsSL --retry 3 -o "$tmp/runtime" "$runtime/runtime-$2"
  echo "${runtime_sha[$2]}  $tmp/runtime" | sha256sum -c --quiet
  mksquashfs "$dir" "$tmp/fs" -root-owned -noappend -comp zstd -quiet -no-progress
  cat "$tmp/runtime" "$tmp/fs" > "$out/SmartHub-linux-$1.AppImage"
  chmod +x "$out/SmartHub-linux-$1.AppImage"
}

build x86_64 amd64
package x86_64 amd64 deb rpm apk archlinux
appimage x86_64 x86_64

build x86 386
package x86 386 deb rpm apk archlinux
appimage x86 i686

build arm64 arm64
package arm64 arm64 deb rpm apk archlinux
appimage arm64 aarch64

# One 32-bit ARM build for every Raspberry Pi: ARMv6 code also runs on ARMv7.
# Raspberry Pi OS calls both of them armhf.
build armhf arm 6
package armhf arm6 deb
package armhf arm7 rpm apk archlinux
appimage armhf armhf

build riscv64 riscv64
package riscv64 riscv64 deb rpm apk

build ppc64le ppc64le
build s390x s390x
build loong64 loong64

(cd "$out" && sha256sum -- * > SHA256SUMS-linux.txt)
ls -l "$out"
