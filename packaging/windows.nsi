; Build from the repository root with makensis -NOCD -DVERSION=... -DARCH=...
Unicode true
RequestExecutionLevel user
SetCompressor /SOLID lzma
ManifestDPIAware true

!include "MUI2.nsh"
!include "x64.nsh"
!include "WordFunc.nsh"
!include "FileFunc.nsh"

!define APPID "io.github.qiyuanhuakai.deziroslides"
!define UNINSTALL "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPID}"
!define URL "https://github.com/qiyuanhuakai/deziroslides"

Name "DeziroSlides"
OutFile "dist/DeziroSlides-${VERSION}-windows-${ARCH}-setup.exe"
InstallDir "$LOCALAPPDATA\Programs\DeziroSlides"
InstallDirRegKey HKCU "${UNINSTALL}" "InstallLocation"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "DeziroSlides"
VIAddVersionKey "CompanyName" "qiyuanhuakai"
VIAddVersionKey "FileDescription" "DeziroSlides Setup (${ARCH})"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright (c) 2026 qiyuanhuakai"
!define MUI_ICON "build/DeziroSlides.ico"
!define MUI_UNICON "build/DeziroSlides.ico"
!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "LICENSE"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\DeziroSlides.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"

LangString WrongArch ${LANG_ENGLISH} "This installer requires ${ARCH} Windows. Download the matching installer from ${URL}/releases/latest."
LangString WrongArch ${LANG_SIMPCHINESE} "此安装包适用于 ${ARCH} 版 Windows。请从 ${URL}/releases/latest 下载对应架构的安装包。"
LangString Busy ${LANG_ENGLISH} "Save your work and close DeziroSlides, then try again."
LangString Busy ${LANG_SIMPCHINESE} "请保存工作并关闭 DeziroSlides，然后重试。"
LangString WrongFolder ${LANG_ENGLISH} "Use an empty folder or the current DeziroSlides installation folder."
LangString WrongFolder ${LANG_SIMPCHINESE} "请选择空文件夹，或使用当前的 DeziroSlides 安装目录。"
LangString Newer ${LANG_ENGLISH} "A newer version of DeziroSlides is already installed."
LangString Newer ${LANG_SIMPCHINESE} "本机已安装更高版本的 DeziroSlides。"

LangString Presentation ${LANG_ENGLISH} "DeziroSlides presentation"
LangString Presentation ${LANG_SIMPCHINESE} "DeziroSlides 文稿"
LangString Template ${LANG_ENGLISH} "DeziroSlides template"
LangString Template ${LANG_SIMPCHINESE} "DeziroSlides 模板"
LangString Scene ${LANG_ENGLISH} "DeziroSlides scene"
LangString Scene ${LANG_SIMPCHINESE} "DeziroSlides 场景"
LangString AppDescription ${LANG_ENGLISH} "Create, edit and present step-by-step animations"
LangString AppDescription ${LANG_SIMPCHINESE} "创建、编辑和放映分步动画"

!define CLASSES "Software\Classes"
!define CAP "Software\DeziroSlides\Capabilities"
!define APPLICATION "${CLASSES}\Applications\DeziroSlides.exe"
!define THUMB "{852C1E8D-66B2-48D3-9499-F0FFF11395F8}"
!define PROVIDER "ShellEx\{E357FCCD-A995-4576-B01F-234630154E96}"
!define OPEN_CMD '"$INSTDIR\DeziroSlides.exe" "%1"'

; Offer an Open With choice. Leave the extension default and UserChoice alone.
!macro RegisterType ext kind icon
  !define PROG "DeziroSlides.${kind}.1"
  WriteRegStr HKCU "${CLASSES}\${PROG}" "" "$(${kind})"
  WriteRegStr HKCU "${CLASSES}\${PROG}\DefaultIcon" "" '"$INSTDIR\DeziroSlides.exe",-${icon}'
  WriteRegStr HKCU "${CLASSES}\${PROG}\shell\open\command" "" '${OPEN_CMD}'
  WriteRegStr HKCU "${CLASSES}\${PROG}\${PROVIDER}" "" "${THUMB}"
  WriteRegStr HKCU "${CLASSES}\.${ext}\OpenWithProgids" "${PROG}" ""
  WriteRegStr HKCU "${APPLICATION}\SupportedTypes" ".${ext}" ""
  WriteRegStr HKCU "${CAP}\FileAssociations" ".${ext}" "${PROG}"
  ReadRegStr $0 HKCR ".${ext}\${PROVIDER}" ""
  ${If} $0 == ""
    WriteRegStr HKCU "${CLASSES}\.${ext}\${PROVIDER}" "" "${THUMB}"
  ${EndIf}
  !undef PROG
!macroend

!macro RemoveType ext kind
  !define PROG "DeziroSlides.${kind}.1"
  ReadRegStr $0 HKCU "${CLASSES}\${PROG}\shell\open\command" ""
  ${If} $0 == '${OPEN_CMD}'
    DeleteRegKey HKCU "${CLASSES}\${PROG}"
    DeleteRegValue HKCU "${CLASSES}\.${ext}\OpenWithProgids" "${PROG}"
    DeleteRegKey /ifempty HKCU "${CLASSES}\.${ext}\OpenWithProgids"
  ${EndIf}
  ReadRegStr $0 HKCU "${CLASSES}\.${ext}\${PROVIDER}" ""
  ${If} $0 == "${THUMB}"
    DeleteRegValue HKCU "${CLASSES}\.${ext}\${PROVIDER}" ""
    DeleteRegKey /ifempty HKCU "${CLASSES}\.${ext}\${PROVIDER}"
    DeleteRegKey /ifempty HKCU "${CLASSES}\.${ext}\ShellEx"
  ${EndIf}
  DeleteRegKey /ifempty HKCU "${CLASSES}\.${ext}"
  !undef PROG
!macroend

Function .onInit
  SetRegView 64
  !if "${ARCH}" == "arm64"
    ${IfNot} ${IsNativeARM64}
  !else
    ${IfNot} ${IsNativeAMD64}
  !endif
    MessageBox MB_OK|MB_ICONSTOP "$(WrongArch)" /SD IDOK
    Abort
  ${EndIf}
  ReadRegStr $0 HKCU "${UNINSTALL}" "DisplayVersion"
  ${VersionCompare} "$0" "${VERSION}" $1
  ${If} $1 == 1
    MessageBox MB_OK|MB_ICONSTOP "$(Newer)" /SD IDOK
    Abort
  ${EndIf}
FunctionEnd

; Never terminate an editor that may have unsaved work.
!macro RequireClosed
  IfFileExists "$INSTDIR\DeziroSlides.exe" 0 done
  retry:
    ClearErrors
    FileOpen $0 "$INSTDIR\DeziroSlides.exe" a
    ${If} ${Errors}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(Busy)" /SD IDCANCEL IDRETRY retry
      Abort
    ${EndIf}
    FileClose $0
  done:
!macroend

Section "DeziroSlides"
  SetShellVarContext current
  ReadRegStr $0 HKCU "${UNINSTALL}" "InstallLocation"
  ${If} $0 != "$INSTDIR"
    StrCpy $1 1
    ${If} ${FileExists} "$INSTDIR\*.*"
      System::Call 'shlwapi::PathIsDirectoryEmptyW(w "$INSTDIR") i.r1'
    ${EndIf}
    ${If} $0 != ""
    ${OrIf} $1 == 0
      MessageBox MB_OK|MB_ICONSTOP "$(WrongFolder)" /SD IDOK
      Abort
    ${EndIf}
  ${EndIf}
  !insertmacro RequireClosed
  SetOutPath "$INSTDIR"
  SetOverwrite on
  File "build/windows-${ARCH}/DeziroSlides.exe"
  SetOverwrite ifdiff
  File "build/windows-${ARCH}/DeziroSlides-Thumbnail.dll"
  SetOverwrite on
  File "/oname=DeziroSlides-LICENSE.txt" "LICENSE"
  File "/oname=DeziroSlides-NOTICES.txt" "THIRD_PARTY_NOTICES.txt"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\DeziroSlides.lnk" "$INSTDIR\DeziroSlides.exe"

  WriteRegStr HKCU "${CLASSES}\CLSID\${THUMB}" "" "DeziroSlides Thumbnail Provider"
  WriteRegStr HKCU "${CLASSES}\CLSID\${THUMB}\InprocServer32" "" "$INSTDIR\DeziroSlides-Thumbnail.dll"
  WriteRegStr HKCU "${CLASSES}\CLSID\${THUMB}\InprocServer32" "ThreadingModel" "Apartment"
  WriteRegStr HKCU "${APPLICATION}" "FriendlyAppName" "DeziroSlides"
  WriteRegStr HKCU "${APPLICATION}\shell\open\command" "" '${OPEN_CMD}'
  WriteRegStr HKCU "${CAP}" "ApplicationName" "DeziroSlides"
  WriteRegStr HKCU "${CAP}" "ApplicationDescription" "$(AppDescription)"
  WriteRegStr HKCU "${CAP}" "ApplicationIcon" '"$INSTDIR\DeziroSlides.exe",0'
  !insertmacro RegisterType dzs Presentation 2
  !insertmacro RegisterType dzst Template 3
  !insertmacro RegisterType dzss Scene 4
  WriteRegStr HKCU "Software\RegisteredApplications" "DeziroSlides" "${CAP}"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'

  ; The updater uses this identifier and InstallLocation to refresh DisplayVersion.
  WriteRegStr HKCU "${UNINSTALL}" "DisplayName" "DeziroSlides"
  WriteRegStr HKCU "${UNINSTALL}" "Publisher" "qiyuanhuakai"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL}" "DisplayIcon" "$INSTDIR\DeziroSlides.exe"
  WriteRegStr HKCU "${UNINSTALL}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL}" "URLInfoAbout" "${URL}"
  WriteRegStr HKCU "${UNINSTALL}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTALL}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K /G=0" $0 $1 $2
  WriteRegDWORD HKCU "${UNINSTALL}" "EstimatedSize" $0
SectionEnd

!macro RemoveAppFiles dir
  Delete "${dir}\DeziroSlides.exe"
  Delete "${dir}\DeziroSlides-LICENSE.txt"
  Delete "${dir}\DeziroSlides-NOTICES.txt"
  Delete "${dir}\.mygo-files"
!macroend

Section "Uninstall"
  SetRegView 64
  SetShellVarContext current
  ReadRegStr $0 HKCU "${UNINSTALL}" "InstallLocation"
  ${If} $0 != "$INSTDIR"
    Abort
  ${EndIf}
  !insertmacro RequireClosed
  !insertmacro RemoveType dzs Presentation
  !insertmacro RemoveType dzst Template
  !insertmacro RemoveType dzss Scene
  ReadRegStr $0 HKCU "${CLASSES}\CLSID\${THUMB}\InprocServer32" ""
  ${If} $0 == "$INSTDIR\DeziroSlides-Thumbnail.dll"
    DeleteRegKey HKCU "${CLASSES}\CLSID\${THUMB}"
  ${EndIf}
  ReadRegStr $0 HKCU "${APPLICATION}\shell\open\command" ""
  ${If} $0 == '${OPEN_CMD}'
    DeleteRegKey HKCU "${APPLICATION}"
    DeleteRegKey HKCU "${CAP}"
    DeleteRegKey /ifempty HKCU "Software\DeziroSlides"
    ReadRegStr $0 HKCU "Software\RegisteredApplications" "DeziroSlides"
    ${If} $0 == "${CAP}"
      DeleteRegValue HKCU "Software\RegisteredApplications" "DeziroSlides"
    ${EndIf}
  ${EndIf}
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
  Delete "$INSTDIR\DeziroSlides-Thumbnail.dll"
  Delete "$SMPROGRAMS\DeziroSlides.lnk"
  DeleteRegKey HKCU "${UNINSTALL}"
  !insertmacro RemoveAppFiles "$INSTDIR"
  !insertmacro RemoveAppFiles "$INSTDIR\.mygo-previous"
  Delete "$INSTDIR\.mygo-previous\update"
  RMDir "$INSTDIR\.mygo-previous"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
SectionEnd
