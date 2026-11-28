#!/usr/bin/env bash
# Builds Cirrus for every platform into dist/.
#   scripts/build.sh            # full build (needs internet for Go modules)
#   NOTAILSCALE=1 scripts/build.sh   # home-network-only build, no Tailscale
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-$(git describe --tags --always 2>/dev/null || echo dev)}"
TAILSCALE_VERSION="${TAILSCALE_VERSION:-v1.106.1}"
export GOTOOLCHAIN="${GOTOOLCHAIN:-auto}" # Tailscale needs a recent Go

TAGS=""
if [[ "${NOTAILSCALE:-}" == "1" ]]; then
  TAGS="-tags notailscale"
else
  go get "tailscale.com@${TAILSCALE_VERSION}"
  go mod tidy
fi

LDFLAGS="-s -w -X main.version=${VERSION}"
rm -rf dist && mkdir -p dist/android-libs

build() { # GOOS GOARCH output [extra env...]
  local os=$1 arch=$2 out=$3; shift 3
  echo "→ ${out}"
  env CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" "$@" \
    go build -trimpath $TAGS -ldflags "$LDFLAGS ${EXTRA_LDFLAGS:-}" -o "dist/${out}" ./cmd/cirrus
}

# Windows: no console window; logs go to %AppData%\Cirrus\cirrus.log
EXTRA_LDFLAGS="-H=windowsgui" build windows amd64 cirrus-windows-amd64.exe
EXTRA_LDFLAGS="-H=windowsgui" build windows arm64 cirrus-windows-arm64.exe

# macOS
build darwin arm64 cirrus-darwin-arm64
build darwin amd64 cirrus-darwin-amd64
for arch in arm64 amd64; do
  app="dist/mac-${arch}/Cirrus.app"
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
  cp "dist/cirrus-darwin-${arch}" "$app/Contents/MacOS/Cirrus"
  sed "s/__VERSION__/${VERSION#v}/" packaging/macos/Info.plist > "$app/Contents/Info.plist"
  (cd "dist/mac-${arch}" && zip -qry "../Cirrus-macOS-${arch}.zip" Cirrus.app)
done

# Linux (PCs, Raspberry Pi)
build linux amd64 cirrus-linux-amd64
build linux arm64 cirrus-linux-arm64

# Tailscale compiles its HTTPS-certificate LocalAPI handler out of Android
# builds, so public (Funnel) links fail with "404 page not found". Patch a
# private copy of the module so the handler is included on Android.
patch_tailscale_certs() {
  local src dst f found=0
  src="$(go list -m -f '{{.Dir}}' tailscale.com)"
  dst="$PWD/.build/tailscale"
  rm -rf "$dst"; mkdir -p "$PWD/.build"
  cp -R "$src" "$dst"; chmod -R u+w "$dst"
  while IFS= read -r f; do
    found=1
    echo "  patching ${f#$dst/}"
    echo "    before: $(grep -m1 '^//go:build' "$f" || echo '(no build line)')"
    sed -E -i \
      -e '/^\/\/go:build/ s/ && !android//' \
      -e '/^\/\/go:build/ s/!android && //' \
      -e '/^\/\/go:build/ s/ \|\| android//' \
      -e '/^\/\/go:build/ s/android \|\| //' "$f"
    echo "    after:  $(grep -m1 '^//go:build' "$f" || echo '(no build line)')"
  done < <(grep -rlE 'func \(h \*Handler\) serveCert\b' "$dst/ipn/localapi" || true)
  if [[ $found == 1 ]]; then
    go mod edit -replace "tailscale.com=$dst"
  else
    echo "! Could not find Tailscale's certificate handler to patch; building unpatched."
  fi
}

# Android: standalone executables, bundled into the APK as libcirrus.so.
# With Tailscale they must be real GOOS=android builds (cgo + the NDK) so
# the embedded node can find the network and DNS inside an Android app.
mkdir -p dist/android-libs/{arm64-v8a,armeabi-v7a,x86_64}
NDK="${ANDROID_NDK_HOME:-${ANDROID_NDK_LATEST_HOME:-}}"
NDKBIN="${NDK:+$NDK/toolchains/llvm/prebuilt/linux-x86_64/bin}"
API=24
if [[ "${NOTAILSCALE:-}" != "1" && -n "$NDKBIN" && -x "$NDKBIN/aarch64-linux-android${API}-clang" ]]; then
  patch_tailscale_certs
  build android arm64 android-libs/arm64-v8a/libcirrus.so CGO_ENABLED=1 CC="$NDKBIN/aarch64-linux-android${API}-clang"
  build android arm   android-libs/armeabi-v7a/libcirrus.so GOARM=7 CGO_ENABLED=1 CC="$NDKBIN/armv7a-linux-androideabi${API}-clang"
  build android amd64 android-libs/x86_64/libcirrus.so CGO_ENABLED=1 CC="$NDKBIN/x86_64-linux-android${API}-clang"
else
  echo "! Android NDK not found (or NOTAILSCALE=1): building plain Linux binaries for Android."
  echo "! These cannot reach Tailscale from inside an Android app."
  build linux arm64 android-libs/arm64-v8a/libcirrus.so
  build linux arm   android-libs/armeabi-v7a/libcirrus.so GOARM=7
  build linux amd64 android-libs/x86_64/libcirrus.so
fi

echo "Done. Build the APK with: scripts/build-android.sh"
