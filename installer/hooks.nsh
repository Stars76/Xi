; What 汐 adds to the installer mygo build makes (windows.installerInclude in mygo.json).

!include "LogicLib.nsh"

; The event the running app waits for (internal/uiapp/handover_windows.go). It is there while the app
; runs, from any folder, so it also tells whether it does.
!define XI_QUIT_EVENT "Local\com.stars76.xi.quit"
!define XI_EVENT_ACCESS 0x00100002 ; SYNCHRONIZE | EVENT_MODIFY_STATE

; Has a running 汐 quit by itself, which saves everything, and waits up to 10 seconds for that. The app
; often runs in the tray without a window, where nothing else could close it but killing it.
!macro XiQuit UN
Function ${UN}XiQuit
  Push $0
  Push $1
  System::Call 'kernel32::OpenEventW(i ${XI_EVENT_ACCESS}, i 0, w "${XI_QUIT_EVENT}") p .r0'
  ${If} $0 P<> 0
    MessageBox MB_OKCANCEL|MB_ICONINFORMATION "汐正在运行，继续之前需要先退出它。数据会自动保存，正在进行的专注下次打开时可以接着来。" /SD IDOK IDOK +2
    Abort
    System::Call 'kernel32::SetEvent(p r0)'
    System::Call 'kernel32::CloseHandle(p r0)'
    StrCpy $1 0
    ${Do}
      Sleep 100
      System::Call 'kernel32::OpenEventW(i ${XI_EVENT_ACCESS}, i 0, w "${XI_QUIT_EVENT}") p .r0'
      ${If} $0 P= 0
        ${Break}
      ${EndIf}
      System::Call 'kernel32::CloseHandle(p r0)'
      IntOp $1 $1 + 1
    ${LoopUntil} $1 >= 100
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

; The tasks and records in %AppData%\Xi stay, for a later install. What starts the app with Windows goes.
!macro customUnInstall
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "Xi"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "Xi"
!macroend
