@echo off
rem 一键构建（Windows 本机）：生成 dist\BIPTSrun.exe
rem 需先安装 Go 1.21+；如需打包安装程序，再安装 NSIS 3.x
setlocal
cd /d "%~dp0"

set "VERSION="
for /f "tokens=3" %%A in ('findstr /r /c:"appVersion[ ]*=" app.go') do set "V=%%A"
if defined V set "VERSION=%V: =%"
if defined VERSION set "VERSION=%VERSION:"=%"
echo ==^> 版本 %VERSION%

if not exist dist mkdir dist

echo ==^> 编译 BIPTSrun.exe
set CGO_ENABLED=0
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist\BIPTSrun.exe .
if errorlevel 1 goto :fail

echo ==^> 完成：dist\BIPTSrun.exe

set "MAKENSIS=%ProgramFiles(x86)%\NSIS\makensis.exe"
if not exist "%MAKENSIS%" set "MAKENSIS=%ProgramFiles%\NSIS\makensis.exe"
if exist "%MAKENSIS%" (
  echo ==^> 打包安装程序
  "%MAKENSIS%" installer\BIPTSrun.nsi
  echo ==^> 完成：dist\BIPTSrun-Setup-%VERSION%.exe
) else (
  echo !! 未找到 NSIS，已跳过安装包
)
exit /b 0

:fail
echo !! 编译失败
exit /b 1
