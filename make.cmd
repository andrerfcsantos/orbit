@echo off
rem The Makefile's targets on Windows, with nothing to install: .\make check
rem Runs scripts\make.ps1 with PowerShell 7 if installed, else Windows PowerShell,
rem each found on PATH or in System32 only, never in the current directory.
setlocal
set "ORBIT_PS=%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe"
set "ORBIT_PWSH="
for /f "delims=" %%p in ('"%SystemRoot%\System32\where.exe" $PATH:pwsh.exe 2^>nul') do if not defined ORBIT_PWSH set "ORBIT_PWSH=%%p"
if defined ORBIT_PWSH set "ORBIT_PS=%ORBIT_PWSH%"
"%ORBIT_PS%" -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\make.ps1" %*
exit /b %ERRORLEVEL%
