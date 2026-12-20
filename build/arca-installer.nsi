Unicode true
RequestExecutionLevel user
ManifestSupportedOS win10
SetCompressor /SOLID lzma
!include "MUI2.nsh"

!ifndef ARCA_PAYLOAD_DIR
  !error "ARCA_PAYLOAD_DIR is required"
!endif
!ifndef ARCA_OUTPUT
  !error "ARCA_OUTPUT is required"
!endif
!ifndef ARCA_VERSION
  !define ARCA_VERSION "1.0.0"
!endif

Name "Arca"
OutFile "${ARCA_OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Arca"
InstallDirRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Arca" "InstallLocation"
ShowInstDetails show
ShowUninstDetails show

!define MUI_ICON "..\internal\branding\assets\arca.ico"
!define MUI_UNICON "..\internal\branding\assets\arca.ico"
!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\Arca.exe"
!insertmacro MUI_FINISHPAGE_RUN_NOTCHECKED
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

VIProductVersion "${ARCA_VERSION}.0"
VIAddVersionKey /LANG=${LANG_ENGLISH} "ProductName" "Arca"
VIAddVersionKey /LANG=${LANG_ENGLISH} "FileDescription" "Arca Setup"
VIAddVersionKey /LANG=${LANG_ENGLISH} "FileVersion" "${ARCA_VERSION}"
VIAddVersionKey /LANG=${LANG_ENGLISH} "LegalCopyright" "Copyright (c) He-Ruisi"

Section "Install"
  SetOutPath "$INSTDIR"
  File /r "${ARCA_PAYLOAD_DIR}\*.*"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateShortcut "$SMPROGRAMS\Arca.lnk" "$INSTDIR\Arca.exe"
  CreateShortcut "$DESKTOP\Arca.lnk" "$INSTDIR\Arca.exe"

  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Arca" "DisplayName" "Arca"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Arca" "DisplayVersion" "${ARCA_VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Arca" "Publisher" "He-Ruisi"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Arca" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Arca" "DisplayIcon" "$INSTDIR\Arca.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Arca" "UninstallString" "$\"$INSTDIR\Uninstall.exe$\""
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\Arca.lnk"
  Delete "$DESKTOP\Arca.lnk"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Arca"
  RMDir /r "$INSTDIR"
SectionEnd
