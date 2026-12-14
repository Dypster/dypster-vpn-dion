; Установщик Dypster VPN для Windows (NSIS). Ставится в профиль пользователя, без прав администратора.
Unicode true
!include "MUI2.nsh"
!define APP "Dypster VPN"
!define EXE "DypsterVPN.exe"
!ifndef VERSION
  !define VERSION "2.0"
!endif
Name "${APP}"
OutFile "dist\DypsterVPN-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\${APP}"
RequestExecutionLevel user
SetCompressor /SOLID lzma
VIProductVersion "${VERSION}.0.0"
VIAddVersionKey "ProductName" "${APP}"
VIAddVersionKey "FileDescription" "Установка ${APP}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "CompanyName" "Dypster"
VIAddVersionKey "LegalCopyright" "GPL-3.0"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Запустить ${APP}"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Russian"

Section "Install"
  ; закрыть запущенную копию
  nsExec::Exec 'taskkill /IM ${EXE} /F'
  Sleep 800
  SetOutPath "$INSTDIR"
  File "dist\${EXE}"
  File "LICENSE.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortCut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXE}"
  CreateShortCut "$DESKTOP\${APP}.lnk" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DypsterVPN" "DisplayName" "${APP}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DypsterVPN" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DypsterVPN" "Publisher" "Dypster"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DypsterVPN" "DisplayIcon" "$INSTDIR\${EXE}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DypsterVPN" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DypsterVPN" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DypsterVPN" "NoRepair" 1
  ; окну нужен Microsoft Edge WebView2 (в Windows 11 он уже есть)
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $0 "" 0 +4
  ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $0 "" 0 +2
  MessageBox MB_OK|MB_ICONINFORMATION "Для окна программы нужен компонент Microsoft Edge WebView2. Сейчас откроется страница Microsoft — скачайте и установите его (Evergreen Bootstrapper)." IDOK 0
  StrCmp $0 "" 0 +2
  ExecShell "open" "https://developer.microsoft.com/microsoft-edge/webview2/#download-section"
SectionEnd

Section "Uninstall"
  nsExec::Exec 'taskkill /IM ${EXE} /F'
  Sleep 800
  nsExec::Exec '"$INSTDIR\${EXE}" off'
  nsExec::Exec 'schtasks /Delete /TN "${APP}" /F'
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DypsterVPN"
SectionEnd
