; Build with ISCC /DSourceDir=<absolute directory produced by package.ps1>
#ifndef SourceDir
  #error SourceDir is required
#endif
[Setup]
AppId=cc.amgr.apps.age-gui
AppName=age GUI
AppVersion=0.1.0
DefaultDirName={localappdata}\Programs\age GUI
DefaultGroupName=age GUI
PrivilegesRequired=lowest
CloseApplications=no
RestartApplications=no
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputBaseFilename=age-gui-setup
UninstallDisplayIcon={app}\age-gui.exe

[Files]
Source: "{#SourceDir}\age-upgrade-helper.exe"; Flags: dontcopy
Source: "{#SourceDir}\age-modern-menu.ps1"; Flags: dontcopy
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

[Code]
var
  PreviouslyRegistered: Boolean;
  InstallComplete: Boolean;

function InitializeSetup(): Boolean;
begin
  Result := not RegKeyExists(HKLM64, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\cc.amgr.apps.age-gui_is1')
    and not RegKeyExists(HKLM32, 'Software\Microsoft\Windows\CurrentVersion\Uninstall\cc.amgr.apps.age-gui_is1');
  if not Result then
    MsgBox('マシン全体にインストールされた旧版が見つかりました。各ユーザーの右クリックメニューを解除してから旧版をアンインストールし、再度インストールしてください。', mbError, MB_OK);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  ExitCode: Integer;
  Params: String;
begin
  Result := '';
  ExtractTemporaryFile('age-upgrade-helper.exe');
  ExtractTemporaryFile('age-modern-menu.ps1');
  Params := '"' + ExpandConstant('{tmp}\age-modern-menu.ps1') + '" "' + ExpandConstant('{app}') + '"';
  if not ExecAsOriginalUser(ExpandConstant('{tmp}\age-upgrade-helper.exe'), Params, '', SW_HIDE, ewWaitUntilTerminated, ExitCode) then
    Result := '既存の右クリックメニューを確認できませんでした。インストールを中止します。'
  else if (ExitCode <> 0) and (ExitCode <> 2) then
    Result := '既存の右クリックメニューを解除できませんでした。インストールを中止します。'
  else
    PreviouslyRegistered := ExitCode = 2;
end;

function RegisterMenu: Boolean;
var
  ExitCode: Integer;
begin
  Result := ExecAsOriginalUser(ExpandConstant('{app}\age-gui.exe'), '--register-menu', '', SW_HIDE, ewWaitUntilTerminated, ExitCode) and (ExitCode = 0);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then begin
    if (PreviouslyRegistered or WizardIsTaskSelected('contextmenu')) and not RegisterMenu then
      RaiseException('右クリックメニューを登録できませんでした。インストールを完了できません。');
  end else if CurStep = ssDone then
    InstallComplete := True;
end;

procedure DeinitializeSetup();
begin
  if PreviouslyRegistered and not InstallComplete then begin
    if not RegisterMenu then
      MsgBox('既存の右クリックメニューを復元できませんでした。アプリからメニューを再登録してください。', mbError, MB_OK);
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  ExitCode: Integer;
begin
  if CurUninstallStep = usUninstall then begin
    if not Exec(ExpandConstant('{app}\age-gui.exe'), '--unregister-menu', '', SW_HIDE, ewWaitUntilTerminated, ExitCode) then
      RaiseException('右クリックメニューの解除を開始できません。アンインストールを中止します。');
    if ExitCode <> 0 then
      RaiseException('右クリックメニューを解除できません。アンインストールを中止します。');
  end;
end;
