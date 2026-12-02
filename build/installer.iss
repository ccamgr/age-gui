; Build with ISCC /DSourceDir=<absolute directory produced by package.ps1>
#ifndef SourceDir
  #error SourceDir is required
#endif
[Setup]
AppId=cc.amgr.apps.age-gui
AppName=age GUI
AppVersion=0.1.0
DefaultDirName={autopf}\age GUI
DefaultGroupName=age GUI
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
CloseApplications=no
RestartApplications=no
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputBaseFilename=age-gui-setup
UninstallDisplayIcon={app}\age-gui.exe

[Files]
Source: "{#SourceDir}\age-gui.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\age.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\age-shell-*.dll"; DestDir: "{app}"; Flags: onlyifdoesntexist uninsrestartdelete
Source: "{#SourceDir}\age-modern-*.dll"; DestDir: "{app}"; Flags: onlyifdoesntexist uninsrestartdelete
Source: "{#SourceDir}\age-gui-identity.msix"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\amgr-development.cer"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\age-modern-menu.ps1"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\Assets\*"; DestDir: "{app}\Assets"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#SourceDir}\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\licenses\*"; DestDir: "{app}\licenses"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{autoprograms}\age GUI"; Filename: "{app}\age-gui.exe"

[Tasks]
Name: contextmenu; Description: "現在のユーザーに右クリックメニューを登録する"; Flags: unchecked

[Run]
Filename: "{app}\age-gui.exe"; Parameters: "--register-menu"; Tasks: contextmenu; Flags: runasoriginaluser waituntilterminated

[UninstallRun]
Filename: "{app}\age-gui.exe"; Parameters: "--unregister-menu"; Flags: waituntilterminated
