@echo off
rem The Makefile's targets on Windows, with nothing to install: .\make check
rem Runs scripts\make.ps1 with PowerShell 7 if installed, else Windows PowerShell.
setlocal
set "ORBIT_PS=powershell"
where pwsh >nul 2>nul && set "ORBIT_PS=pwsh"
"%ORBIT_PS%" -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\make.ps1" %*
exit /b %ERRORLEVEL%
