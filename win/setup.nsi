; One click: installs for this user only, so Windows never asks for an administrator. Built with: makensis -DVERSION=0.1.0 -DNUMBERS=0.1.0 win/setup.nsi
Unicode true
!include LogicLib.nsh
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Hench"
Name "Hench"
OutFile "..\out\Hench-Setup.exe"
Icon "..\icon.ico"
UninstallIcon "..\icon.ico"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\Hench"
SetCompressor /SOLID lzma
AutoCloseWindow true
ShowInstDetails nevershow
ShowUninstDetails nevershow
BrandingText " "
VIProductVersion "${NUMBERS}.0"
VIAddVersionKey ProductName "Hench"
VIAddVersionKey FileDescription "Hench Setup"
VIAddVersionKey FileVersion "${VERSION}"
VIAddVersionKey LegalCopyright " "
Page instfiles
UninstPage uninstConfirm
UninstPage instfiles

Section
  SetOutPath "$INSTDIR"
  ; A running copy can't be overwritten, but it can be moved aside. The new one tells it to quit and cleans up.
  Delete "$INSTDIR\Hench.old.exe"
  Rename "$INSTDIR\Hench.exe" "$INSTDIR\Hench.old.exe"
  Delete "$INSTDIR\Hench.new.exe"
  File "..\out\Hench.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\Hench.lnk" "$INSTDIR\Hench.exe"
  CreateShortcut "$DESKTOP\Hench.lnk" "$INSTDIR\Hench.exe"
  WriteRegStr HKCU "${KEY}" "DisplayName" "Hench"
  WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\Hench.exe"
  WriteRegStr HKCU "${KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${KEY}" "Publisher" "carbongotfound"
  WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${KEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${KEY}" "EstimatedSize" 16000
  Exec '"$INSTDIR\Hench.exe"'
SectionEnd

Section Uninstall
  nsExec::Exec 'taskkill /IM Hench.exe /F'
  Sleep 800
  Delete "$INSTDIR\Hench.exe"
  Delete "$INSTDIR\Hench.old.exe"
  Delete "$INSTDIR\Hench.new.exe"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  ; speech models and their engine, up to 2 GB, and they can be downloaded again
  RMDir /r "$APPDATA\Hench\voice\models"
  RMDir /r "$APPDATA\Hench\voice\engine"
  Delete "$SMPROGRAMS\Hench.lnk"
  Delete "$DESKTOP\Hench.lnk"
  DeleteRegKey HKCU "${KEY}"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "Hench"
  ; Chats and memory stay unless the user says otherwise. A silent uninstall keeps them.
  ${IfNot} ${Silent}
    MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "Also delete your bots, chats and memory from this PC? This can't be undone." IDNO keep
    RMDir /r "$APPDATA\Hench"
    keep:
  ${EndIf}
SectionEnd
