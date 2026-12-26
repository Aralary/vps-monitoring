#ifndef BuildVersion
  #define BuildVersion "local"
#endif

[Setup]
AppId=VpsMonitor.Windows
AppName=VPS Monitoring
AppVersion={#BuildVersion}
DefaultDirName={localappdata}\Programs\VpsMonitor
SetupIconFile=Assets\VpsMonitor.ico
UninstallDisplayIcon={app}\VpsMonitor.exe
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
DisableProgramGroupPage=yes
WizardStyle=modern
OutputDir=..\..\bin\installer
OutputBaseFilename=VpsMonitor-Setup
Compression=lzma2
SolidCompression=yes

[Languages]
Name: "russian"; MessagesFile: "compiler:Languages\Russian.isl"

[Files]
Source: "..\..\bin\windows\VpsMonitor.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{userprograms}\VPS Monitoring"; Filename: "{app}\VpsMonitor.exe"
