; Forma's Windows installer (Inno Setup 6). tools/release/build.ps1 compiles
; it from the files it stages for the zip:
;
;     ISCC.exe /DAppVersion=0.9.0 /DNumVersion=0.9.0.0 /DSrc=<staged folder> /DOut=<dist> forma.iss
;
; It installs for the current user, with no administrator rights, into
; %LOCALAPPDATA%\Programs\Forma: a folder Forma can write to, so it can
; update itself there (the updater swaps the files in place and keeps the
; uninstall entry's version in step, update/registry_windows.go). It adds
; Forma to the Start menu (and the desktop, if asked), opens .forma files
; with it, and is removed from Settings → Apps like any other program.

#ifndef AppVersion
  #define AppVersion "0.0.0-dev"
#endif
#ifndef NumVersion
  #define NumVersion "0.0.0.0"
#endif
#ifndef Src
  #error Pass /DSrc=<the staged release folder>
#endif
#ifndef Out
  #define Out "."
#endif

[Setup]
; the uninstall entry is Software\Microsoft\Windows\CurrentVersion\Uninstall\{AppId}_is1:
; never change the AppId (update/registry_windows.go has it too)
AppId={{294A4D09-EEF6-4D5D-B508-CD4335338BC6}
AppName=Forma
AppVersion={#AppVersion}
AppVerName=Forma {#AppVersion}
AppPublisher=Pietro Mezzadri
AppPublisherURL=https://forma.xyz.br/
AppSupportURL=https://github.com/pietromezzadri/Forma/issues
AppUpdatesURL=https://forma.xyz.br/download/
AppCopyright=Apache License 2.0
VersionInfoVersion={#NumVersion}
VersionInfoProductName=Forma
VersionInfoDescription=Forma setup
PrivilegesRequired=lowest
DefaultDirName={autopf}\Forma
DisableProgramGroupPage=yes
DisableReadyPage=yes
UsePreviousAppDir=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
ChangesAssociations=yes
CloseApplications=yes
RestartApplications=no
SetupIconFile=..\..\assets\forma.ico
UninstallDisplayIcon={app}\forma.exe
UninstallDisplayName=Forma
WizardStyle=modern
WizardSizePercent=110
Compression=lzma2/max
SolidCompression=yes
OutputDir={#Out}
OutputBaseFilename=forma-{#AppVersion}-windows-x64-setup

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"
Name: "ptbr"; MessagesFile: "compiler:Languages\BrazilianPortuguese.isl"
Name: "de"; MessagesFile: "compiler:Languages\German.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#Src}\forma.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Src}\assets\*"; DestDir: "{app}\assets"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#Src}\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Src}\README.md"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\Forma"; Filename: "{app}\forma.exe"; Comment: "Parametric 3D CAD"
Name: "{autodesktop}\Forma"; Filename: "{app}\forma.exe"; Comment: "Parametric 3D CAD"; Tasks: desktopicon

[Registry]
; .forma files open in Forma (HKA: the current user's classes, installed without admin)
Root: HKA; Subkey: "Software\Classes\.forma"; ValueType: string; ValueName: ""; ValueData: "Forma.Design"; Flags: uninsdeletevalue uninsdeletekeyifempty
Root: HKA; Subkey: "Software\Classes\.forma\OpenWithProgids"; ValueType: string; ValueName: "Forma.Design"; ValueData: ""; Flags: uninsdeletevalue uninsdeletekeyifempty
Root: HKA; Subkey: "Software\Classes\Forma.Design"; ValueType: string; ValueName: ""; ValueData: "Forma design"; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\Forma.Design\DefaultIcon"; ValueType: string; ValueName: ""; ValueData: "{app}\forma.exe,0"
Root: HKA; Subkey: "Software\Classes\Forma.Design\shell\open\command"; ValueType: string; ValueName: ""; ValueData: """{app}\forma.exe"" ""%1"""
Root: HKA; Subkey: "Software\Classes\Applications\forma.exe"; Flags: uninsdeletekey
Root: HKA; Subkey: "Software\Classes\Applications\forma.exe\SupportedTypes"; ValueType: string; ValueName: ".forma"; ValueData: ""

[Run]
Filename: "{app}\forma.exe"; Description: "{cm:LaunchProgram,Forma}"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
; What updates left: replaced files, a staging folder after a crash. Only
; those, by name, never the whole folder: it may be one with files of the
; user's own in it, or designs saved beside the program.
Type: files; Name: "{app}\*.forma-old"
Type: files; Name: "{app}\assets\*.forma-old"
Type: files; Name: "{app}\assets\fonts\*.forma-old"
Type: filesandordirs; Name: "{app}\.forma-update-*"
Type: dirifempty; Name: "{app}\assets\fonts"
Type: dirifempty; Name: "{app}\assets"
Type: dirifempty; Name: "{app}"
