#!/usr/bin/env bash
# Packs the Android binaries from dist/android-libs into an APK.
# Needs the Android SDK (ANDROID_HOME) and Gradle 8.11+ (or Android Studio).
set -euo pipefail
cd "$(dirname "$0")/.."
[[ -d dist/android-libs ]] || { echo "Run scripts/build.sh first"; exit 1; }
rm -rf android/app/src/main/jniLibs
cp -r dist/android-libs android/app/src/main/jniLibs
VERSION="${VERSION:-$(git describe --tags --always 2>/dev/null || echo 0.1.0)}"
(cd android && gradle assembleRelease -PcirrusVersion="${VERSION#v}")
cp android/app/build/outputs/apk/release/app-release.apk dist/Cirrus-android.apk
echo "→ dist/Cirrus-android.apk"
