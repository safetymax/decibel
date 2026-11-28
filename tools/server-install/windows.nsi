; Decibel Server installer for Windows (built by tools/release-server.sh with makensis).
; No admin rights needed: installs for this user, starts with Windows, opens the admin panel.
; Expects: /DVERSION=0.8.0 /DSRC=<dir with Decibel Server.exe, decibel.exe, icon.ico> /DOUT=<setup.exe>
Unicode true
SetCompressor /SOLID lzma
!include "MUI2.nsh"
!include "nsDialogs.nsh"
!include "LogicLib.nsh"

Name "Decibel Server"
OutFile "${OUT}"
InstallDir "$LOCALAPPDATA\Decibel Server"
RequestExecutionLevel user
BrandingText "Decibel Server ${VERSION}"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "Decibel Server"
VIAddVersionKey "FileDescription" "Decibel Server installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Decibel"

!define MUI_ICON "${SRC}\icon.ico"
!define MUI_UNICON "${SRC}\icon.ico"
; The moth under a glowing lamp (your server) on the welcome and finish pages (tools/server-install/side.bmp).
!define MUI_WELCOMEFINISHPAGE_BITMAP "${SRC}\side.bmp"
!define MUI_WELCOMEPAGE_TITLE "Host your own Decibel server"
!define MUI_WELCOMEPAGE_TEXT "This puts a Decibel server on this computer: your own place to chat, talk and share screens with friends. No company in the middle, no subscription.$\r$\n$\r$\nThe server starts with Windows and runs quietly in the background. You manage it in your browser.$\r$\n$\r$\nClick Next to continue."
!define MUI_FINISHPAGE_TITLE "Your server is running"
!define MUI_FINISHPAGE_TEXT "Decibel Server is installed and started.$\r$\n$\r$\nThe admin panel opens in your browser: it shows how the server is doing and the link that makes you its owner.$\r$\n$\r$\nIf Windows asks whether Decibel Server may use the network, choose Allow, so your friends can connect.$\r$\n$\r$\nLater: Start menu > Decibel Server opens the admin panel again."
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Open the admin panel now"
!define MUI_FINISHPAGE_RUN_FUNCTION OpenPanel

Var NameField
Var ServerName

!insertmacro MUI_PAGE_WELCOME
; Host notice: Decibel has no central moderation, the host runs and moderates the server.
!define MUI_PAGE_HEADER_TEXT "You run this server"
!define MUI_PAGE_HEADER_SUBTEXT "Decibel has no central moderation. Please read this once."
!define MUI_LICENSEPAGE_TEXT_TOP "Scroll down to read everything."
!define MUI_LICENSEPAGE_CHECKBOX
!define MUI_LICENSEPAGE_CHECKBOX_TEXT "I run and moderate this server myself and have read the notice."
!insertmacro MUI_PAGE_LICENSE "${SRC}\HOST-NOTICE.txt"
Page custom NamePage NamePageLeave
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

Function NamePage
  ${If} ${FileExists} "$INSTDIR\decibel.toml"
    Abort ; updating: keep the existing settings
  ${EndIf}
  !insertmacro MUI_HEADER_TEXT "Name your server" "Friends see this name in Decibel. You can change it later."
  nsDialogs::Create 1018
  Pop $0
  ${NSD_CreateLabel} 0 0 100% 24u "What should your server be called?"
  Pop $0
  ${NSD_CreateText} 0 28u 100% 13u "Decibel Server"
  Pop $NameField
  nsDialogs::Show
FunctionEnd

Function NamePageLeave
  ${NSD_GetText} $NameField $ServerName
  ${If} $ServerName == ""
    StrCpy $ServerName "Decibel Server"
  ${EndIf}
FunctionEnd

; TOML literal strings ('...') can't hold a single quote: drop them from the name.
Function CleanName
  StrCpy $1 ""
  StrCpy $2 0
  loop:
    StrCpy $3 $ServerName 1 $2
    StrCmp $3 "" done
    StrCmp $3 "'" skip
    StrCpy $1 "$1$3"
    skip:
    IntOp $2 $2 + 1
    Goto loop
  done:
  StrCpy $ServerName $1
FunctionEnd

Section "Install"
  ; Stop a running server first (updates replace the program).
  nsExec::Exec 'taskkill /IM "Decibel Server.exe" /F'
  Sleep 800
  SetOutPath "$INSTDIR"
  File "${SRC}\Decibel Server.exe"
  File "${SRC}\decibel.exe"
  File "${SRC}\icon.ico"
  File "${SRC}\HOST-NOTICE.txt"
  File "${SRC}\LICENSE.txt"
  CreateDirectory "$INSTDIR\data"
  ${IfNot} ${FileExists} "$INSTDIR\decibel.toml"
    Call CleanName
    FileOpen $0 "$INSTDIR\decibel.toml" w
    FileWrite $0 "# Decibel Server settings. Most of these can be changed in the admin panel.$\r$\n"
    FileWrite $0 "[server]$\r$\nname = '$ServerName'$\r$\nlisten = '0.0.0.0:7700'$\r$\ndata_dir = '$INSTDIR\data'$\r$\n$\r$\n"
    FileWrite $0 "[admin]$\r$\nenabled = true$\r$\nlocal_listen = '127.0.0.1:7701'$\r$\ndaily_backup = true$\r$\nbackup_keep = 7$\r$\n"
    FileClose $0
  ${EndIf}
  ; Start with Windows (this user, no admin rights), and a Start menu entry that opens the panel.
  CreateShortcut "$SMSTARTUP\Decibel Server.lnk" "$INSTDIR\Decibel Server.exe" '--config "$INSTDIR\decibel.toml"' "$INSTDIR\icon.ico"
  CreateDirectory "$SMPROGRAMS\Decibel Server"
  CreateShortcut "$SMPROGRAMS\Decibel Server\Decibel Server.lnk" "$INSTDIR\Decibel Server.exe" 'open-panel --config "$INSTDIR\decibel.toml"' "$INSTDIR\icon.ico" 0 SW_SHOWNORMAL "" "Open the admin panel (starts the server if it isn't running)"
  CreateShortcut "$SMPROGRAMS\Decibel Server\Uninstall Decibel Server.lnk" "$INSTDIR\Uninstall.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DecibelServer" "DisplayName" "Decibel Server"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DecibelServer" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DecibelServer" "Publisher" "Decibel"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DecibelServer" "DisplayIcon" "$INSTDIR\icon.ico"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DecibelServer" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DecibelServer" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DecibelServer" "NoRepair" 1
  ; Start it now.
  Exec '"$INSTDIR\Decibel Server.exe" --config "$INSTDIR\decibel.toml"'
SectionEnd

Function OpenPanel
  Exec '"$INSTDIR\Decibel Server.exe" open-panel --config "$INSTDIR\decibel.toml"'
FunctionEnd

Section "Uninstall"
  nsExec::Exec 'taskkill /IM "Decibel Server.exe" /F'
  Sleep 800
  Delete "$SMSTARTUP\Decibel Server.lnk"
  RMDir /r "$SMPROGRAMS\Decibel Server"
  Delete "$INSTDIR\Decibel Server.exe"
  Delete "$INSTDIR\Decibel Server.exe.old"
  Delete "$INSTDIR\decibel.exe"
  Delete "$INSTDIR\icon.ico"
  Delete "$INSTDIR\HOST-NOTICE.txt"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\Uninstall.exe"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\DecibelServer"
  MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "Also delete the server's data (all messages, files, settings and backups)?$\r$\n$\r$\nChoose No to keep it, for example to install again later." IDNO keep
    RMDir /r "$INSTDIR\data"
    Delete "$INSTDIR\decibel.toml"
  keep:
  RMDir "$INSTDIR"
SectionEnd
