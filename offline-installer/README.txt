LOCTAMP OFFLINE INSTALLER (Windows 10/11 and 64-bit Linux)

The wheels folder already has ADB for both systems, so you can copy this
whole folder to the offline computer and start. No internet or Python needed.

ON THE PHONE
  Settings > About phone: tap Build number 7 times.
  Settings > Developer options: turn on USB debugging.
  Plug the phone into the computer and unlock it.

WINDOWS   Double-click install-windows.bat
LINUX     Open a terminal in this folder and run:  bash install-linux.sh

TO DOWNLOAD THE WHEELS AGAIN (computer with internet and Python)
  Windows: download-wheels.bat     Linux: bash download-wheels.sh

The installers check every file against SHA256SUMS.txt before using it.
ADB comes from the adbutils 2.12.0 package on PyPI, not directly from Google.
To use Google's own copy, put its adb files in a folder named adb-tool here.
