#!/usr/bin/env bash
# Builds build/loctamp.apk on Ubuntu, without Android Studio:
#   sudo apt install openjdk-21-jdk aapt apksigner zipalign dalvik-exchange libandroid-23-java
# Signing: set KEYSTORE and KEYPASS, or a new key is made in build/ on first run.
set -euo pipefail
cd "$(dirname "$0")"
JAR=${ANDROID_JAR:-/usr/lib/android-sdk/platforms/android-23/android.jar}
mkdir -p build; rm -rf build/gen build/classes build/*.apk build/classes.dex; mkdir -p build/gen build/classes
aapt package -f -m -J build/gen -M app/AndroidManifest.xml -S app/res -I "$JAR" -F build/raw.apk
javac -nowarn -Xlint:-options -source 8 -target 8 -bootclasspath "$JAR" -encoding UTF-8 -d build/classes $(find app/src build/gen -name '*.java')
dalvik-exchange --dex --min-sdk-version=26 --output=build/classes.dex build/classes
(cd build && aapt add raw.apk classes.dex >/dev/null)
zipalign -f -p 4 build/raw.apk build/aligned.apk
KEYSTORE=${KEYSTORE:-build/loctamp.keystore}; export KEYPASS=${KEYPASS:-loctamp-local}
[ -f "$KEYSTORE" ] || keytool -genkeypair -keystore "$KEYSTORE" -storetype PKCS12 -storepass:env KEYPASS -alias loctamp -keyalg RSA -keysize 3072 -validity 10000 -dname "CN=Loctamp"
apksigner sign --ks "$KEYSTORE" --ks-pass env:KEYPASS --min-sdk-version 26 --out build/loctamp.apk build/aligned.apk
rm -f build/raw.apk build/aligned.apk
apksigner verify --min-sdk-version 26 build/loctamp.apk && ls -l build/loctamp.apk
