# Loctamp

An Android app that keeps a log of changes on **your own phone**, so you can look for signs of tampering. It records in the background for 1 week, 1 month or 1 year, always with a notification showing.

**Download:** [apk/loctamp.apk](apk/loctamp.apk) (Android 8 or newer)

## What it records

| Item | Recorded | Not possible |
|---|---|---|
| Unlocks | Unlocks and wrong PINs | Who did it |
| ADB and USB | Debugging turned on or off, connection to a computer | Who connected over wireless debugging |
| Wi-Fi | Your network and router MAC | Other devices' MAC addresses |
| Bluetooth | Name and MAC of devices that pair or connect | The real MAC of devices that use a random one |
| NFC, hotspot, SIM | Turned on or off, SIM changes (depends on the phone) | Who tapped or joined |
| Files | Added, changed or deleted in shared storage | Private app files, system files, who changed them. Not available on Android 10 |
| Apps | Installed, updated, removed, new screen or notification access | |

It has no internet permission. The log leaves the phone only when you copy or save it. Don't put your saved logs in this repository if it is public.

## Limits

- Nothing is recorded while the phone is off. Some phones also close background apps; gaps are written in the log.
- Stopping the log or deleting it in the app needs the phone's screen lock. Someone with the unlocked phone can still force-stop the app in settings.
- To uninstall, first turn off Loctamp under device admin apps in the phone's settings.

## Build

`./build.sh` on Ubuntu (packages are listed in the script). `test/run.sh` tests the report. A build made with a different signing key can't update an installed copy.

## Install from an offline computer

[offline-installer](offline-installer) has ADB and install scripts for Windows and Linux. Start with its README.txt. After a new APK build, update its line in SHA256SUMS.txt.

## For computers

[desktop](desktop) has the same kind of log for Windows and Linux computers.
