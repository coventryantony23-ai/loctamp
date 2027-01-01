#!/usr/bin/env bash
# Installs Loctamp on a phone connected by USB. Works with no internet.
set -euo pipefail
cd "$(dirname "$0")"
fail() { echo; echo "STOPPED: $*"; exit 1; }
APK=loctamp.apk; [ -f "$APK" ] || APK=../apk/loctamp.apk
[ -f "$APK" ] || fail "loctamp.apk is missing. Put it next to this script."
check() { # file must match its line in SHA256SUMS.txt
    local sum; sum=$(sha256sum "$1" | cut -d' ' -f1)
    grep -qi "^$sum  $(basename "$1")\$" SHA256SUMS.txt || fail "$(basename "$1") is damaged or has been changed. Download the kit again."
}
check "$APK"
ADB=adb-tool/adb; TMP=
cleanup() { [ -z "$TMP" ] || rm -rf "$TMP"; [ ! -x "$ADB" ] || "$ADB" kill-server >/dev/null 2>&1 || true; }
trap cleanup EXIT
if [ ! -f "$ADB" ]; then
    [ "$(uname -m)" = x86_64 ] || fail "The ADB in this kit needs a 64-bit Intel or AMD computer. Put your own adb in adb-tool/ and run this again."
    WHEEL=$(ls wheels/adbutils-*manylinux*x86_64.whl 2>/dev/null | head -1 || true)
    [ -n "$WHEEL" ] || fail "The Linux wheel is missing. On a computer with internet, run ./download-wheels.sh."
    check "$WHEEL"
    TMP=$(mktemp -d)
    if command -v unzip >/dev/null; then unzip -q "$WHEEL" 'adbutils/binaries/*' -d "$TMP"
    elif command -v python3 >/dev/null; then python3 -m zipfile -e "$WHEEL" "$TMP"
    else fail "This computer needs either unzip or python3."; fi
    mkdir -p adb-tool; cp "$TMP/adbutils/binaries/adb" "$ADB"
fi
chmod +x "$ADB"
echo "Plug in your phone, unlock it, and turn on USB debugging."
until "$ADB" get-state >/dev/null 2>&1; do
    echo; "$ADB" devices
    echo "Waiting for one phone that says 'device'."
    echo " - unauthorized: tap Allow on the phone"
    echo " - no permissions: set the phone's USB mode to File transfer, or run this script with sudo"
    echo " - more than one listed: unplug the others. If you don't recognise one, take a photo of this."
    read -r -p "Press Enter to check again, or Ctrl+C to stop. " || fail "No phone was ready."
done
MODEL=$("$ADB" shell getprop ro.product.model | tr -d '\r')
read -r -p "Install Loctamp on $MODEL? Press Enter to install, or Ctrl+C to stop. " || fail "Not installed."
"$ADB" install -r "$APK" || fail "The phone refused the install. Copy the message above and send it to Claude."
cat <<'T'

DONE. Before you tap "Log all events" on the phone:
 1. In Developer options, tap Revoke USB debugging authorisations.
 2. Turn off USB debugging, and Wireless debugging if it is on.
 3. Unplug the cable.
T
