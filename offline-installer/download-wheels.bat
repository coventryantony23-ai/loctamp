@echo off
rem Run on a computer WITH internet and Python. Fills the wheels folder for Windows and Linux.
setlocal
cd /d "%~dp0"
set "PY=py"
where py >nul 2>&1 || set "PY=python"
for %%P in (win_amd64 manylinux1_x86_64) do (
  %PY% -m pip download adbutils==2.12.0 --no-deps --only-binary=:all: --platform %%P --python-version 3.11 -d wheels
  if errorlevel 1 goto fail
)
echo Done. Copy this whole folder to the offline computer. The installer checks the files.
pause
exit /b 0
:fail
echo STOPPED: the download failed. Check the internet connection and that Python is installed.
pause
exit /b 1
