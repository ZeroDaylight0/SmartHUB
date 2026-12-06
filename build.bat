@echo off
rem Builds SmartHub.exe (needs Go and Node.js)
cd /d "%~dp0web" || exit /b 1
call npm install || exit /b 1
call npm run build || exit /b 1
cd /d "%~dp0"
go build -ldflags "-H windowsgui -s -w" -o SmartHub.exe . || exit /b 1
echo Done: %~dp0SmartHub.exe
