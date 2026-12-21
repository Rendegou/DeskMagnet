; DeskMagnet NSIS Uninstaller Hook
; Guarantees the user's real Windows Desktop files and exact icon (X, Y) positions
; remain 100% untouched on uninstall, and immediately restores native desktop icons
; if DeskMagnet hid them.

!macro customUnInstallBefore
  ReadRegDWORD $0 HKCU "Software\DeskMagnet" "DidHideDesktopIcons"
  ${If} $0 == 1
    ; 1. Restore Explorer's persistent HideIcons flag
    WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced" "HideIcons" 0
    DeleteRegKey HKCU "Software\DeskMagnet"

    ; 2. Locate SHELLDLL_DefView -> SysListView32 and toggle Show Desktop Icons back ON
    ;    immediately (without restarting Explorer and preserving exact icon coordinates)
    System::Call 'user32::FindWindowW(w "Progman", i 0) p .r1'
    System::Call 'user32::FindWindowExW(p r1, i 0, w "SHELLDLL_DefView", i 0) p .r2'
    ${If} $2 == 0
      StrCpy $3 0
      ${Do}
        System::Call 'user32::FindWindowExW(i 0, p r3, w "WorkerW", i 0) p .r3'
        ${If} $3 == 0
          ${ExitDo}
        ${EndIf}
        System::Call 'user32::FindWindowExW(p r3, i 0, w "SHELLDLL_DefView", i 0) p .r2'
        ${If} $2 != 0
          ${ExitDo}
        ${EndIf}
      ${Loop}
    ${EndIf}
    ${If} $2 != 0
      System::Call 'user32::FindWindowExW(p r2, i 0, w "SysListView32", i 0) p .r4'
      ${If} $4 != 0
        System::Call 'user32::IsWindowVisible(p r4) i .r5'
        ${If} $5 == 0
          System::Call 'user32::SendMessageW(p r2, i 0x0111, i 0x7402, i 0)'
        ${EndIf}
      ${EndIf}
    ${EndIf}
    System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
  ${EndIf}
!macroend
