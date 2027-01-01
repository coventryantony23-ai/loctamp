#!/usr/bin/env bash
# Run on a computer WITH internet. Fills the wheels folder for Windows and Linux.
set -euo pipefail
cd "$(dirname "$0")"
for P in win_amd64 manylinux1_x86_64; do
    python3 -m pip download adbutils==2.12.0 --no-deps --only-binary=:all: --platform "$P" --python-version 3.11 -d wheels
done
for F in wheels/*.whl; do
    grep -qi "^$(sha256sum "$F" | cut -d' ' -f1)  $(basename "$F")\$" SHA256SUMS.txt || { echo "STOPPED: $F does not match SHA256SUMS.txt"; exit 1; }
done
echo "Done. Copy this whole folder to the offline computer."
