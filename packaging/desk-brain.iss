; DeskBrain installer (Inno Setup 6). Build the exe first with
; packaging/build-windows.ps1, then compile this script with ISCC.
#define AppName "DeskBrain"
#define AppVersion "0.8.0"
#define AppExe "desk-brain.exe"

[Setup]
AppId={{8F3A2C41-6B7D-4E19-9A52-0DE5B7A10001}
AppName={#AppName}
AppVersion={#AppVersion}
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
OutputDir=..\build-artifacts\installer
OutputBaseFilename=DeskBrain-{#AppVersion}-setup
Compression=lzma2
SolidCompression=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0.19045
PrivilegesRequired=lowest
UninstallDisplayIcon={app}\{#AppExe}

[Tasks]
Name: "autostart"; Description: "开机自启"; Flags: unchecked
Name: "desktopicon"; Description: "创建桌面快捷方式"; Flags: unchecked

[Files]
; Ninja is single-config: the exe lands in the build root, no Release subdir.
Source: "..\build-artifacts\windows\{#AppExe}"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\resources\*"; DestDir: "{app}\resources"; Flags: recursesubdirs ignoreversion
Source: "..\ui\*"; DestDir: "{app}\ui"; Flags: recursesubdirs ignoreversion
Source: "..\widgets\*"; DestDir: "{app}\widgets"; Flags: recursesubdirs ignoreversion
Source: "..\store\*"; DestDir: "{app}\store"; Flags: recursesubdirs ignoreversion

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExe}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Tasks: desktopicon

[Registry]
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; \
  ValueType: string; ValueName: "DeskBrain"; ValueData: """{app}\{#AppExe}"""; \
  Tasks: autostart; Flags: uninsdeletevalue

[Run]
Filename: "{app}\{#AppExe}"; Description: "立即启动 DeskBrain"; Flags: nowait postinstall skipifsilent
