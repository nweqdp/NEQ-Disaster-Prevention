Unicode true
; v2.0Beta1.0 Build 20.
!include "MUI2.nsh"
!include "FileFunc.nsh"

!ifndef SOURCE
  !define SOURCE "${__FILEDIR__}"
!endif
!ifndef OUTFILE
  !define OUTFILE "${__FILEDIR__}\NEQ-Disaster Prevention v2.0Beta1.0 Build 20 Installer.exe"
!endif

!define APP "NEQ-Disaster Prevention"
!define VERSION "2.0Beta1.0 Build 20"
!define BUILD_LABEL "v2.0Beta1.0 Build 20"
!define APP_EXE "NEQ-Disaster Prevention v2.0Beta1.0 Build 20.exe"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\NEQ-Disaster Prevention Build 20"

Name "${APP} ${BUILD_LABEL}"
OutFile "${OUTFILE}"
VIProductVersion "2.0.1.20"
VIAddVersionKey /LANG=1033 "ProductName" "${APP} ${BUILD_LABEL}"
VIAddVersionKey /LANG=1033 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "FileDescription" "${APP} installer"
VIAddVersionKey /LANG=1033 "LegalCopyright" "Copyright (c) 2026 NEQ-Disaster Prevention contributors"
VIAddVersionKey /LANG=1033 "Comments" "Official release package"
InstallDir "$LOCALAPPDATA\Programs\${APP} Build 20"
InstallDirRegKey HKCU "${UNINSTALL_KEY}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ShowInstDetails show
ShowUninstDetails show

!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Welcome to ${APP} Setup"
!define MUI_WELCOMEPAGE_TEXT "Setup will guide you through installing ${APP}.$\r$\n$\r$\nClose the application before continuing.$\r$\n$\r$\nClick Next to continue."
!insertmacro MUI_PAGE_WELCOME
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE VerifyDestination
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Run ${APP}"
!define MUI_FINISHPAGE_SHOWREADME
!define MUI_FINISHPAGE_SHOWREADME_TEXT "Create desktop shortcut"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION CreateDesktopShortcut
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function VerifyDestination
  ${GetRoot} "$INSTDIR" $0
  StrCmp "$INSTDIR" "$0" 0 +3
    MessageBox MB_ICONEXCLAMATION "Choose an application folder, not a drive root."
    Abort
  IfFileExists "$INSTDIR\*" 0 done
  IfFileExists "$INSTDIR\.neq-build20-install" done 0
  MessageBox MB_ICONEXCLAMATION "This folder contains files from another application. Choose an empty folder or an existing NEQ-Disaster Prevention installation."
  Abort
done:
FunctionEnd

Section "Install ${APP}" SecInstall
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  File "${SOURCE}\${APP_EXE}"
  FileOpen $0 "$INSTDIR\.neq-build20-install" w
  FileWrite $0 "${VERSION}"
  FileClose $0
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APP} Build 20"
  CreateShortcut "$SMPROGRAMS\${APP} Build 20\${APP}.lnk" "$INSTDIR\${APP_EXE}"
  CreateShortcut "$SMPROGRAMS\${APP} Build 20\Uninstall ${APP}.lnk" "$INSTDIR\Uninstall.exe"

  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${APP} ${BUILD_LABEL}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "NEQ"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" "$\"$INSTDIR\Uninstall.exe$\""
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd

Function CreateDesktopShortcut
  CreateShortcut "$DESKTOP\${APP} Build 20.lnk" "$INSTDIR\${APP_EXE}"
FunctionEnd

Section "Uninstall"
  SetShellVarContext current
  IfFileExists "$INSTDIR\.neq-build20-install" 0 not_ours
  Delete "$DESKTOP\${APP} Build 20.lnk"
  Delete "$SMPROGRAMS\${APP} Build 20\${APP}.lnk"
  Delete "$SMPROGRAMS\${APP} Build 20\Uninstall ${APP}.lnk"
  RMDir "$SMPROGRAMS\${APP} Build 20"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\.neq-build20-install"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Goto done
not_ours:
  MessageBox MB_ICONSTOP "This folder is not a NEQ-Disaster Prevention installation."
done:
SectionEnd





