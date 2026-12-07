; BIPT 校园网助手 安装脚本
; 生成的安装包为单文件 exe，安装到当前用户目录，无需管理员权限。

Unicode true
SetCompressor /SOLID lzma
SetCompressorDictSize 32

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"

!define APP_NAME      "BIPT 校园网助手"
!define APP_EXE       "BIPTSrun.exe"
!define APP_VERSION   "1.0.0"
!define APP_PUBLISHER "BIPT 校园网助手"
!define APP_COMMENT   "北京石油化工学院 深澜认证 图形化客户端"
!define UNINST_KEY    "Software\Microsoft\Windows\CurrentVersion\Uninstall\BIPTSrun"
!define RUN_KEY       "Software\Microsoft\Windows\CurrentVersion\Run"
!define RUN_VALUE     "BIPTSrun"

Name "${APP_NAME}"
OutFile "../dist/BIPTSrun-Setup-${APP_VERSION}.exe"
InstallDir "$LOCALAPPDATA\Programs\BIPTSrun"
InstallDirRegKey HKCU "Software\BIPTSrun" "InstallDir"
RequestExecutionLevel user
BrandingText "${APP_NAME} v${APP_VERSION}"
ShowInstDetails show
ShowUninstDetails show

VIProductVersion "1.0.0.0"
VIAddVersionKey "ProductName"      "${APP_NAME}"
VIAddVersionKey "FileDescription"  "${APP_COMMENT}"
VIAddVersionKey "FileVersion"      "${APP_VERSION}"
VIAddVersionKey "ProductVersion"   "${APP_VERSION}"
VIAddVersionKey "LegalCopyright"   "协议实现基于 zu1k/srun (GPL-3.0)"

!define MUI_ICON   "../assets/app.ico"
!define MUI_UNICON "../assets/app.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "立即启动 ${APP_NAME}"
!define MUI_FINISHPAGE_LINK "协议来源：github.com/zu1k/srun"
!define MUI_FINISHPAGE_LINK_LOCATION "https://github.com/zu1k/srun"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

Function .onInit
  SetShellVarContext current
  ; 升级安装时先关闭正在运行的旧版本，避免文件占用
  ${If} ${FileExists} "$INSTDIR\${APP_EXE}"
    nsExec::Exec 'taskkill /f /im ${APP_EXE}'
  ${EndIf}
FunctionEnd

Section "主程序（必需）" SEC_MAIN
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "/oname=${APP_EXE}" "../dist/BIPTSrun.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  WriteRegStr HKCU "Software\BIPTSrun" "InstallDir" "$INSTDIR"

  ; 开始菜单
  CreateDirectory "$SMPROGRAMS\${APP_NAME}"
  CreateShortCut "$SMPROGRAMS\${APP_NAME}\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"
  CreateShortCut "$SMPROGRAMS\${APP_NAME}\卸载 ${APP_NAME}.lnk" "$INSTDIR\uninstall.exe"

  ; 控制面板 - 程序和功能
  WriteRegStr   HKCU "${UNINST_KEY}" "DisplayName"      "${APP_NAME}"
  WriteRegStr   HKCU "${UNINST_KEY}" "DisplayVersion"   "${APP_VERSION}"
  WriteRegStr   HKCU "${UNINST_KEY}" "Publisher"        "${APP_PUBLISHER}"
  WriteRegStr   HKCU "${UNINST_KEY}" "DisplayIcon"      "$INSTDIR\${APP_EXE}"
  WriteRegStr   HKCU "${UNINST_KEY}" "InstallLocation"  "$INSTDIR"
  WriteRegStr   HKCU "${UNINST_KEY}" "UninstallString"  '"$INSTDIR\uninstall.exe"'
  WriteRegStr   HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegStr   HKCU "${UNINST_KEY}" "Comments"         "${APP_COMMENT}"
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify"         1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair"         1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" "$0"
SectionEnd

Section "开机自动启动（静默到托盘）" SEC_AUTOSTART
  WriteRegStr HKCU "${RUN_KEY}" "${RUN_VALUE}" '"$INSTDIR\${APP_EXE}" --silent'
SectionEnd

Section "创建桌面快捷方式" SEC_DESKTOP
  CreateShortCut "$DESKTOP\${APP_NAME}.lnk" "$INSTDIR\${APP_EXE}"
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_MAIN} "程序主体：托盘常驻、图形化设置界面、断线自动重连。"
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_AUTOSTART} "登录 Windows 后自动在后台登录校园网，不弹窗口、不弹 UAC。"
  !insertmacro MUI_DESCRIPTION_TEXT ${SEC_DESKTOP} "在桌面创建启动快捷方式。"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  nsExec::Exec 'taskkill /f /im ${APP_EXE}'
  Sleep 300

  DeleteRegValue HKCU "${RUN_KEY}" "${RUN_VALUE}"
  DeleteRegKey HKCU "${UNINST_KEY}"
  DeleteRegKey HKCU "Software\BIPTSrun"

  Delete "$DESKTOP\${APP_NAME}.lnk"
  RMDir /r "$SMPROGRAMS\${APP_NAME}"

  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  MessageBox MB_YESNO|MB_ICONQUESTION \
    "是否同时删除本机保存的账号配置和日志？$\r$\n位置：$APPDATA\BIPTSrun" \
    IDNO +2
  RMDir /r "$APPDATA\BIPTSrun"
SectionEnd
