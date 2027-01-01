# Loctamp for computers

Keeps a log of changes on **your own** Windows or Linux computer for 1 week, 1 month or 1 year. Use it only on a computer that is yours. It works offline and is one file, with nothing to install.

- **Windows 10 or 11:** [dist/loctamp-windows.exe](dist/loctamp-windows.exe)
- **Linux, 64-bit Intel or AMD:** [dist/loctamp-linux](dist/loctamp-linux)

## Start

1. Put the file somewhere it can stay, such as a `Loctamp` folder in your home folder.
2. Windows: right-click it and choose **Run as administrator** (needed to record wrong passwords). Linux: run `chmod +x loctamp-linux`, then `./loctamp-linux`. Don't use `sudo`.
3. Your browser opens the Loctamp window. Tap **Log all events**, then follow **Finish setup** on the Home screen.

To open the window again, run the file again. On Windows you can also click the shield icon by the clock.

## What it records

| Item | Recorded | Limits |
|---|---|---|
| Sign-ins | Locks, sign-ins, wrong passwords | Wrong passwords need administrator (Windows) or the systemd-journal group (Linux) |
| Remote access | Incoming connections with time and IP, and MAC when on your network; SSH, remote desktop or VNC turned on; known remote control programs | Checked every 5 seconds, so a very short connection can be missed. Spying programs that call out by themselves are not seen as incoming |
| USB | Devices plugged in or removed | |
| Network | Wi-Fi changes, devices on your network with MAC, a changed router MAC | Only devices this computer exchanged data with. New Windows 11 versions may hide the Wi-Fi name |
| Bluetooth | Devices that connect, with MAC | Windows: not low-energy devices |
| Files | Added, modified, deleted in the folders you choose | Checked every 5 minutes. Does not show who did it |
| Programs, startup, accounts | Installed, updated, removed, added | |

It never records typing, passwords, the screen or messages. The window is reachable only from this computer. The program sends the log nowhere; it only asks your network for the names of new devices.

Someone with administrator rights can stop Loctamp or change its log. Gaps are written down, and a copy saved elsewhere helps.

## Remove

Home: **Stop logging**, **Don't start when I sign in**, **Close Loctamp**. Then delete the file and the log folder shown at the bottom of the Save screen.

## Build

`./build.sh` with Go 1.22 or newer. It uses no outside code.
