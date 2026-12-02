#!/usr/bin/env bash
# Builds a disposable test APK. The caller supplies an empty output directory.
set -eu
src="$(cd "$(dirname "$0")" && pwd)"
out="$(cd "${1:?specify an empty output directory}" && pwd)"
[[ -z "$(ls -A "$out")" ]] || { echo "Output directory must be empty" >&2; exit 1; }
bt="${ANDROID_HOME:?}/build-tools/${BUILD_TOOLS:-35.0.0}"
jar="$ANDROID_HOME/platforms/android-35/android.jar"
cd "$out"
mkdir classes generated
"$bt/aapt2" compile --dir "$src/res" -o res.zip
"$bt/aapt2" link -o unsigned.apk -I "$jar" --manifest "$src/AndroidManifest.xml" --java generated res.zip
javac --release 8 -classpath "$jar" -d classes "$src/Records.java" generated/dev/deviceuimcp/fixture/R.java
"$bt/d8" --lib "$jar" --min-api 26 --output . classes/dev/deviceuimcp/fixture/*.class
zip -q -0 unsigned.apk classes.dex
"$bt/zipalign" -f 4 unsigned.apk aligned.apk
keytool -genkeypair -keystore test.p12 -storepass android -alias fixture -keyalg RSA -validity 7 -dname CN=Fixture >/dev/null
"$bt/apksigner" sign --ks test.p12 --ks-pass pass:android --out fixture.apk aligned.apk
