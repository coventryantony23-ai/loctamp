@echo off
rem Installs Loctamp on a phone connected by USB. Works with no internet.
setlocal EnableExtensions DisableDelayedExpansion
cd /d "%~dp0"
set "APK=loctamp.apk"
if not exist "%APK%" set "APK=..\apk\loctamp.apk"
if not exist "%APK%" (set "WHY=loctamp.apk is missing. Put it next to this file." & goto fail)
call :check "%APK%"
if errorlevel 1 goto fail
set "ADB=adb-tool\adb.exe"
if exist "%ADB%" goto look
set "WHEEL="
for %%F in (wheels\adbutils-*win_amd64.whl) do set "WHEEL=%%F"
if not defined WHEEL (set "WHY=The Windows wheel is missing. On a computer with internet, run download-wheels.bat." & goto fail)
call :check "%WHEEL%"
if errorlevel 1 goto fail
if not exist adb-tool md adb-tool
"%SystemRoot%\System32\tar.exe" -xf "%WHEEL%" -C adb-tool --strip-components=2 adbutils/binaries
if not exist "%ADB%" (set "WHY=Could not unpack ADB. This needs Windows 10 or 11." & goto fail)

:look
echo.
echo Plug in your phone, unlock it, and turn on USB debugging.
"%ADB%" devices
"%ADB%" get-state >nul 2>&1
if not errorlevel 1 goto found
echo Waiting for one phone that says "device".
echo  - unauthorized: tap Allow on the phone
echo  - nothing listed: try another cable, set USB mode to File transfer,
echo    or install the phone maker's USB driver
echo  - more than one listed: unplug the others. If you don't recognise one, take a photo of this.
echo Press a key to check again, or close this window to stop.
pause >nul
goto look

:found
echo Ready to install Loctamp on this phone:
"%ADB%" shell getprop ro.product.model
echo Press a key to install, or close this window to stop.
pause >nul
"%ADB%" install -r "%APK%"
if errorlevel 1 (set "WHY=The phone refused the install. Copy the message above and send it to Claude." & goto fail)
"%ADB%" kill-server
echo.
echo DONE. Before you tap "Log all events" on the phone:
echo  1. In Developer options, tap Revoke USB debugging authorisations.
echo  2. Turn off USB debugging, and Wireless debugging if it is on.
echo  3. Unplug the cable.
pause
exit /b 0

:check
set "SUM="
for /f "skip=1 delims=" %%H in ('certutil -hashfile "%~1" SHA256') do if not defined SUM set "SUM=%%H"
if not defined SUM set "SUM=none"
set "SUM=%SUM: =%"
findstr /i /l /c:"%SUM%  %~nx1" SHA256SUMS.txt >nul
if not errorlevel 1 exit /b 0
set "WHY=%~nx1 is damaged or has been changed. Download the kit again."
exit /b 1

:fail
echo.
echo STOPPED: %WHY%
pause
exit /b 1
