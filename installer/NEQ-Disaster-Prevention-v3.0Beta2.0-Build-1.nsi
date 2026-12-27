Unicode true
; v3.0Beta2.0 Build 1.
!include "MUI2.nsh"
!include "FileFunc.nsh"

!ifndef SOURCE
  !define SOURCE "${__FILEDIR__}"
!endif
!ifndef OUTFILE
  !define OUTFILE "${__FILEDIR__}\NEQ-Disaster Prevention v3.0Beta2.0 Build 1 Installer.exe"
!endif

!define APP "NEQ-Disaster Prevention"
!define VERSION "3.0Beta2.0 Build 1"
!define BUILD_LABEL "v3.0Beta2.0 Build 1"
!define APP_EXE "NEQ-Disaster Prevention v3.0Beta2.0 Build 1.exe"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\NEQ-Disaster Prevention v3.0Beta2.0 Build 1"

Name "${APP} ${BUILD_LABEL}"
OutFile "${OUTFILE}"
VIProductVersion "3.0.2.1"
VIAddVersionKey /LANG=1033 "ProductName" "${APP} ${BUILD_LABEL}"
VIAddVersionKey /LANG=1033 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "FileDescription" "${APP} installer"
VIAddVersionKey /LANG=1033 "LegalCopyright" "Copyright (c) 2026 NEQ-Disaster Prevention contributors"
VIAddVersionKey /LANG=1033 "Comments" "Official release package"
InstallDir "$LOCALAPPDATA\Programs\${APP} v3.0Beta2.0 Build 1"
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
  IfFileExists "$INSTDIR\.neq-v3beta2-build1-install" done 0
  MessageBox MB_ICONEXCLAMATION "This folder contains files from another application. Choose an empty folder or an existing NEQ-Disaster Prevention installation."
  Abort
done:
FunctionEnd

Section "Install ${APP}" SecInstall
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  File "${SOURCE}\${APP_EXE}"
  FileOpen $0 "$INSTDIR\.neq-v3beta2-build1-install" w
  FileWrite $0 "${VERSION}"
  FileClose $0
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APP} v3.0Beta2.0 Build 1"
  CreateShortcut "$SMPROGRAMS\${APP} v3.0Beta2.0 Build 1\${APP}.lnk" "$INSTDIR\${APP_EXE}"
  CreateShortcut "$SMPROGRAMS\${APP} v3.0Beta2.0 Build 1\Uninstall ${APP}.lnk" "$INSTDIR\Uninstall.exe"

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
  CreateShortcut "$DESKTOP\${APP} v3.0Beta2.0 Build 1.lnk" "$INSTDIR\${APP_EXE}"
FunctionEnd

Section "Uninstall"
  SetShellVarContext current
  IfFileExists "$INSTDIR\.neq-v3beta2-build1-install" 0 not_ours
  Delete "$DESKTOP\${APP} v3.0Beta2.0 Build 1.lnk"
  Delete "$SMPROGRAMS\${APP} v3.0Beta2.0 Build 1\${APP}.lnk"
  Delete "$SMPROGRAMS\${APP} v3.0Beta2.0 Build 1\Uninstall ${APP}.lnk"
  RMDir "$SMPROGRAMS\${APP} v3.0Beta2.0 Build 1"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\.neq-v3beta2-build1-install"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Goto done
not_ours:
  MessageBox MB_ICONSTOP "This folder is not a NEQ-Disaster Prevention installation."
done:
SectionEnd
