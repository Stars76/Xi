; What 汐 adds to the installer mygo build makes (windows.installerInclude in mygo.json).

!include "LogicLib.nsh"

; The event the running app waits for (internal/uiapp/handover_windows.go). It is there while the app
; runs, from any folder, so it also tells whether it does.
!define XI_QUIT_EVENT "Local\com.stars76.xi.quit"
!define XI_EVENT_ACCESS 0x00100002 ; SYNCHRONIZE | EVENT_MODIFY_STATE

; Has a running 汐 quit by itself, which saves everything, and waits up to 10 seconds for that. The app
; often runs in the tray without a window, where nothing else could close it but killing it. One that has
; something to ask first is waited for, and never killed.
!macro XiQuit UN
Function ${UN}XiQuit
  Push $0
  Push $1
  System::Call 'kernel32::OpenEventW(i ${XI_EVENT_ACCESS}, i 0, w "${XI_QUIT_EVENT}") p .r0'
  ${If} $0 P<> 0
    MessageBox MB_OKCANCEL|MB_ICONINFORMATION "汐正在运行，继续之前需要先退出它。数据会自动保存，正在进行的专注下次打开时可以接着来。" /SD IDOK IDOK +2
    Abort
    ${Do}
      System::Call 'kernel32::SetEvent(p r0)'
      System::Call 'kernel32::CloseHandle(p r0)'
      StrCpy $1 0
      ${Do}
        Sleep 100
        System::Call 'kernel32::OpenEventW(i ${XI_EVENT_ACCESS}, i 0, w "${XI_QUIT_EVENT}") p .r0'
        ${If} $0 P= 0
          ${Break}
        ${EndIf}
        IntOp $1 $1 + 1
        ${If} $1 >= 100
          ${Break}
        ${EndIf}
        System::Call 'kernel32::CloseHandle(p r0)'
      ${Loop}
      ${If} $0 P= 0
        ${Break}
      ${EndIf}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "汐还没有退出，可能正等着你回答它的提示。处理好以后点“重试”。" /SD IDCANCEL IDRETRY +3
      SetErrorLevel 2
      Abort
    ${Loop}
  ${EndIf}
  Pop $1
  Pop $0
FunctionEnd
!macroend
!insertmacro XiQuit ""
!insertmacro XiQuit "un."

!macro customInit
  Call XiQuit
!macroend

Function un.onInit
  Call un.XiQuit
FunctionEnd

; The sea on the last page, in the size for the scale of the screen (TestWizardPictures paints them). The
; page is set up before this file is read, so it can't be told of them: it loads what lies in this place.
!define XI_DIR "${__FILEDIR__}"
!macro customInstall
  ${IfNot} ${Silent}
    System::Call 'user32::GetDC(p 0) p .r0'
    System::Call 'gdi32::GetDeviceCaps(p r0, i 88) i .r1' ; LOGPIXELSX
    System::Call 'user32::ReleaseDC(p 0, p r0)'
    ${If} $1 <= 96
      File "/oname=$PLUGINSDIR\modern-wizard.bmp" "${XI_DIR}\wizard-100.bmp"
    ${ElseIf} $1 <= 120
      File "/oname=$PLUGINSDIR\modern-wizard.bmp" "${XI_DIR}\wizard-125.bmp"
    ${ElseIf} $1 <= 144
      File "/oname=$PLUGINSDIR\modern-wizard.bmp" "${XI_DIR}\wizard-150.bmp"
    ${Else}
      File "/oname=$PLUGINSDIR\modern-wizard.bmp" "${XI_DIR}\wizard-200.bmp"
    ${EndIf}
  ${EndIf}
!macroend

; The tasks and records in %AppData%\Xi stay, for a later install. What starts the app with Windows goes.
;
; Of the app's folder only what the installer put there goes, which .mygo-files names. The framework
; deletes the whole folder after this, and with it everything else someone keeps there who chose a folder
; like D:\Tools; so it gets to see an empty place instead.
!macro customUnInstall
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "Xi"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "Xi"

  ClearErrors
  FileOpen $0 "$INSTDIR\.mygo-files" r
  ${IfNot} ${Errors}
    ${Do}
      FileRead $0 $1
      ${If} ${Errors}
        ${Break}
      ${EndIf}
      StrCpy $1 $1 -1 ; the end of the line
      ${If} $1 == ""
        ${Continue}
      ${EndIf}
      ${If} ${FileExists} "$INSTDIR\$1\*.*"
        RMDir /r "$INSTDIR\$1"
      ${Else}
        Delete "$INSTDIR\$1"
      ${EndIf}
    ${Loop}
    FileClose $0
  ${EndIf}
  Delete "$INSTDIR\.mygo-files"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  InitPluginsDir
  StrCpy $INSTDIR "$PLUGINSDIR\gone"
!macroend
