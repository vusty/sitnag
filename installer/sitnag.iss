; The Sitnag installer: sitnag-setup-<version>.exe, built with Inno Setup 7
; from sitnag.exe in the repository root. The commands are in the README,
; under Development.
;
; It installs for the current user only, so it never asks for admin rights,
; into %LOCALAPPDATA%\Programs\sitnag, the folder the README's PowerShell
; install uses: installing over such a copy replaces it in place.

#ifndef Version
  #error Pass the version: iscc /DVersion=0.3.0 installer\sitnag.iss
#endif

[Setup]
; Never change the AppId: Windows tells an upgrade from a second copy by it.
AppId={{F794C0CF-718E-46FA-9F90-06899B55A36D}
AppName=Sitnag
AppVersion={#Version}
AppPublisher=vusty
AppPublisherURL=https://github.com/vusty/sitnag
AppSupportURL=https://github.com/vusty/sitnag/issues
AppUpdatesURL=https://github.com/vusty/sitnag/releases
VersionInfoVersion={#Version}
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
DefaultDirName={autopf}\sitnag
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
WizardStyle=modern dynamic
SetupIconFile=..\internal\tray\icons\chair.ico
UninstallDisplayIcon={app}\sitnag.exe
OutputDir=..
OutputBaseFilename=sitnag-setup-{#Version}
Compression=lzma2/max
SolidCompression=yes

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"
Name: "ru"; MessagesFile: "compiler:Languages\Russian.isl"

[CustomMessages]
en.BedPageTitle=Bedtime
ru.BedPageTitle=Отбой
en.BedPageDesc=Sitnag can also send you to bed.
ru.BedPageDesc=Sitnag может ещё и отправлять спать.
en.BedOn=&Remind me when it is time to go to bed
ru.BedOn=&Напоминать, когда пора спать
en.BedAtLabel=&Bedtime:
ru.BedAtLabel=&Отбой:
en.WakeAtLabel=&Wake-up:
ru.WakeAtLabel=&Подъём:
en.BedNote=Half an hour before bedtime Sitnag offers to go to bed, and from bedtime on it comes back every 5 minutes until the wake-up. The bedtime can be changed or turned off later in the tray menu.
ru.BedNote=За полчаса до отбоя Sitnag предложит лечь спать, а после отбоя будет напоминать каждые 5 минут до подъёма. Время отбоя потом можно поменять или выключить в меню в трее.
en.BadTime=Enter the times as hh:mm, such as 00:30.
ru.BadTime=Время нужно в виде чч:мм, например 00:30.
en.BadPair=The wake-up is the bedtime itself, or less than half an hour before it.
ru.BadPair=Подъём совпадает с отбоем или идёт меньше чем за полчаса до него.

[Tasks]
Name: "autostart"; Description: "{cm:AutoStartProgram,Sitnag}"; GroupDescription: "{cm:AutoStartProgramGroupDescription}"

[Files]
Source: "..\sitnag.exe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
; No arguments: the exe then starts with whatever autostart stores, so the
; shortcut keeps the flags set with autostart on, such as -remind.
Name: "{autoprograms}\Sitnag"; Filename: "{app}\sitnag.exe"

[Registry]
; The same value autostart on writes. One that is already there is left
; alone: it may carry flags, such as -remind, that an upgrade must keep.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "Sitnag"; ValueData: """{app}\sitnag.exe"" run -log ""{localappdata}\sitnag\sitnag.log"""; Flags: createvalueifdoesntexist; Tasks: autostart

[Run]
; Not skipped in a silent install: an upgrade has just closed the running copy.
Filename: "{app}\sitnag.exe"; Description: "{cm:LaunchProgram,Sitnag}"; Flags: nowait postinstall

[Code]
const
  RunKey = 'Software\Microsoft\Windows\CurrentVersion\Run';
  RunValue = 'Sitnag';
  // A running copy holds the mutex until it exits and quits when the event
  // is set: see run in main.go.
  RunningMutex = 'Local\sitnag';
  QuitEvent = 'Local\sitnag-quit';
  EVENT_MODIFY_STATE = $0002;
  // What the page offers when nothing is set yet; 07:00 is also the default
  // of -wake in main.go.
  DefaultBed = '23:00';
  DefaultWake = '07:00';

var
  BedPage: TWizardPage;
  BedOn: TNewCheckBox;
  BedAt, WakeAt: TNewComboBox;

function OpenEvent(DesiredAccess: DWORD; InheritHandle: BOOL; Name: String): THandle;
  external 'OpenEventW@kernel32.dll stdcall';
function SetEvent(Event: THandle): BOOL;
  external 'SetEvent@kernel32.dll stdcall';
function CloseHandle(Handle: THandle): BOOL;
  external 'CloseHandle@kernel32.dll stdcall';

// WaitGone waits up to Ms milliseconds for the running copy to exit, and
// says whether it has.
function WaitGone(Ms: Integer): Boolean;
var
  Waited: Integer;
begin
  Waited := 0;
  while CheckForMutexes(RunningMutex) and (Waited < Ms) do
  begin
    Sleep(100);
    Waited := Waited + 100;
  end;
  Result := not CheckForMutexes(RunningMutex);
end;

// CloseSitnag quits a running copy so its exe can be replaced or removed.
// The event makes it quit as from its tray menu, writing "quit" to the
// history. A copy older than 0.3.0 has no event, and one still there five
// seconds later is stuck: taskkill /F for both. taskkill without /F is no
// use, it sends WM_CLOSE to the reminder window, which ignores it.
procedure CloseSitnag;
var
  Event: THandle;
  Code: Integer;
begin
  if not CheckForMutexes(RunningMutex) then
    Exit;
  Event := OpenEvent(EVENT_MODIFY_STATE, False, QuitEvent);
  if Event <> 0 then
  begin
    SetEvent(Event);
    CloseHandle(Event);
    if WaitGone(5000) then
      Exit;
  end;
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM sitnag.exe', '', SW_HIDE, ewWaitUntilTerminated, Code);
  WaitGone(2000);
end;

// bedtime.json: the bedtime the tray and this page set, see bedtimeFile in
// main.go. Go writes it indented, this script on one line.
function BedtimeFile: String;
begin
  Result := ExpandConstant('{localappdata}\sitnag\bedtime.json');
end;

// ParseTime reads hh:mm or h:mm into minutes after midnight.
function ParseTime(S: String; var Minutes: Integer): Boolean;
var
  I, H, M: Integer;
begin
  Result := False;
  S := Trim(S);
  I := Pos(':', S);
  if (I < 2) or (I > 3) or (Length(S) <> I + 2) then
    Exit;
  H := StrToIntDef(Copy(S, 1, I - 1), -1);
  M := StrToIntDef(Copy(S, I + 1, 2), -1);
  if (H < 0) or (H > 23) or (M < 0) or (M > 59) then
    Exit;
  Minutes := H * 60 + M;
  Result := True;
end;

function TimeStr(Minutes: Integer): String;
begin
  Result := Format('%.2d:%.2d', [Minutes div 60, Minutes mod 60]);
end;

// ValidPair is Config.Validate in internal/bed: the night is not empty, and
// it leaves more than the half hour of warning before the next bedtime.
function ValidPair(Bed, Wake: Integer): Boolean;
var
  Night: Integer;
begin
  Night := (Wake - Bed + 1440) mod 1440;
  Result := (Night > 0) and (Night + 30 < 1440);
end;

// JsonValue returns the value of Key in the flat JSON object S, stripped of
// whitespace: a string without its quotes, or true and false as they are.
function JsonValue(S, Key: String): String;
var
  I: Integer;
begin
  Result := '';
  I := Pos('"' + Key + '":', S);
  if I = 0 then
    Exit;
  S := Copy(S, I + Length(Key) + 3, MaxInt);
  if Copy(S, 1, 1) = '"' then
  begin
    S := Copy(S, 2, MaxInt);
    Result := Copy(S, 1, Pos('"', S) - 1);
    Exit;
  end;
  I := Pos(',', S);
  if (I = 0) or (Pos('}', S) < I) then
    I := Pos('}', S);
  Result := Copy(S, 1, I - 1);
end;

// FlagValue returns the word after Flag in the command line Cmd, or ''.
function FlagValue(Cmd, Flag: String): String;
var
  I: Integer;
begin
  Result := '';
  I := Pos(' ' + Flag + ' ', Cmd);
  if I = 0 then
    Exit;
  Result := Copy(Cmd, I + Length(Flag) + 2, MaxInt);
  I := Pos(' ', Result);
  if I > 0 then
    Result := Copy(Result, 1, I - 1);
end;

// DropFlag removes Flag and the word after it from the command line Cmd.
function DropFlag(Cmd, Flag: String): String;
var
  I, J: Integer;
  Rest: String;
begin
  Result := Cmd;
  I := Pos(' ' + Flag + ' ', Cmd);
  if I = 0 then
    Exit;
  Rest := Copy(Cmd, I + Length(Flag) + 2, MaxInt);
  J := Pos(' ', Rest);
  if J = 0 then
    Result := Copy(Cmd, 1, I - 1)
  else
    Result := Copy(Cmd, 1, I - 1) + Copy(Rest, J, MaxInt);
end;

// LoadBedtime finds what the page starts from: bedtime.json, or else -bed
// and -wake on the autostart command, where the bedtime lived before 0.3.0.
procedure LoadBedtime(var On: Boolean; var Bed, Wake: String);
var
  Json: AnsiString;
  S, Cmd: String;
begin
  On := False;
  Bed := DefaultBed;
  Wake := DefaultWake;
  if LoadStringFromFile(BedtimeFile, Json) then
  begin
    S := String(Json);
    StringChangeEx(S, ' ', '', True);
    StringChangeEx(S, #9, '', True);
    StringChangeEx(S, #13, '', True);
    StringChangeEx(S, #10, '', True);
    On := JsonValue(S, 'on') = 'true';
    if JsonValue(S, 'bed') <> '' then
      Bed := JsonValue(S, 'bed');
    if JsonValue(S, 'wake') <> '' then
      Wake := JsonValue(S, 'wake');
  end
  else if RegQueryStringValue(HKCU, RunKey, RunValue, Cmd) then
  begin
    S := FlagValue(Cmd, '-bed');
    if S <> '' then
    begin
      On := True;
      Bed := S;
      S := FlagValue(Cmd, '-wake');
      if S <> '' then
        Wake := S;
    end;
  end;
end;

// AddTimes offers Count times half an hour apart, from First minutes after
// midnight on.
procedure AddTimes(Combo: TNewComboBox; First, Count: Integer);
var
  I: Integer;
begin
  for I := 0 to Count - 1 do
    Combo.Items.Add(TimeStr((First + I * 30) mod 1440));
end;

// SelectTime picks Value in the list, or types it in when the list lacks it.
procedure SelectTime(Combo: TNewComboBox; Value: String);
var
  M: Integer;
begin
  if ParseTime(Value, M) then
    Value := TimeStr(M);
  Combo.ItemIndex := Combo.Items.IndexOf(Value);
  if Combo.ItemIndex < 0 then
    Combo.Text := Value;
end;

procedure BedOnClick(Sender: TObject);
begin
  BedAt.Enabled := BedOn.Checked;
  WakeAt.Enabled := BedOn.Checked;
end;

// NewLabel puts a caption at Left, Top on the page.
function NewLabel(Caption: String; Left, Top: Integer): TNewStaticText;
begin
  Result := TNewStaticText.Create(BedPage);
  Result.Parent := BedPage.Surface;
  Result.Caption := Caption;
  Result.Left := Left;
  Result.Top := Top;
end;

// NewTimeBox is an editable list of times under a label, so any hh:mm can
// be typed in besides the half hours on offer.
function NewTimeBox(Lbl: TNewStaticText; First: Integer; Value: String): TNewComboBox;
begin
  Result := TNewComboBox.Create(BedPage);
  Result.Parent := BedPage.Surface;
  Result.Style := csDropDown;
  Result.Left := Lbl.Left;
  Result.Top := Lbl.Top + Lbl.Height + ScaleY(4);
  Result.Width := ScaleX(100);
  AddTimes(Result, First, 13);
  SelectTime(Result, Value);
  Lbl.FocusControl := Result;
end;

procedure InitializeWizard;
var
  On: Boolean;
  Bed, Wake: String;
  Top: Integer;
  Note: TNewStaticText;
begin
  LoadBedtime(On, Bed, Wake);
  BedPage := CreateCustomPage(wpSelectTasks, CustomMessage('BedPageTitle'), CustomMessage('BedPageDesc'));

  BedOn := TNewCheckBox.Create(BedPage);
  BedOn.Parent := BedPage.Surface;
  BedOn.Caption := CustomMessage('BedOn');
  BedOn.Width := BedPage.SurfaceWidth;
  BedOn.Height := ScaleY(17);
  BedOn.Checked := On;
  BedOn.OnClick := @BedOnClick;

  Top := BedOn.Top + BedOn.Height + ScaleY(16);
  BedAt := NewTimeBox(NewLabel(CustomMessage('BedAtLabel'), 0, Top), 21 * 60, Bed);
  WakeAt := NewTimeBox(NewLabel(CustomMessage('WakeAtLabel'), ScaleX(140), Top), 5 * 60, Wake);

  Note := NewLabel('', 0, BedAt.Top + BedAt.Height + ScaleY(20));
  Note.AutoSize := False;
  Note.WordWrap := True;
  Note.Caption := CustomMessage('BedNote');
  Note.Width := BedPage.SurfaceWidth;
  Note.AdjustHeight;

  BedOnClick(nil);
end;

function NextButtonClick(CurPageID: Integer): Boolean;
var
  Bed, Wake: Integer;
begin
  Result := True;
  if CurPageID <> BedPage.ID then
    Exit;
  if not ParseTime(BedAt.Text, Bed) or not ParseTime(WakeAt.Text, Wake) then
  begin
    MsgBox(CustomMessage('BadTime'), mbError, MB_OK);
    Result := False;
  end
  else if BedOn.Checked and not ValidPair(Bed, Wake) then
  begin
    MsgBox(CustomMessage('BadPair'), mbError, MB_OK);
    Result := False;
  end;
end;

// SaveBedtime writes the page to bedtime.json, which from now on is the
// bedtime, and takes -bed and -wake off the autostart command, where they
// would only mislead whoever reads it.
procedure SaveBedtime;
var
  Bed, Wake: Integer;
  OnStr, Cmd, Stripped: String;
begin
  if not ParseTime(BedAt.Text, Bed) then
    ParseTime(DefaultBed, Bed);
  if not ParseTime(WakeAt.Text, Wake) then
    ParseTime(DefaultWake, Wake);
  // Only a silent install can get here with a pair the page would refuse:
  // the file stays as it was.
  if BedOn.Checked and not ValidPair(Bed, Wake) then
    Exit;
  OnStr := 'false';
  if BedOn.Checked then
    OnStr := 'true';
  ForceDirectories(ExtractFileDir(BedtimeFile));
  SaveStringToFile(BedtimeFile, Format('{"on":%s,"bed":"%s","wake":"%s"}', [OnStr, TimeStr(Bed), TimeStr(Wake)]) + #13#10, False);

  if RegQueryStringValue(HKCU, RunKey, RunValue, Cmd) then
  begin
    Stripped := DropFlag(DropFlag(Cmd, '-bed'), '-wake');
    if Stripped <> Cmd then
      RegWriteStringValue(HKCU, RunKey, RunValue, Stripped);
  end;
end;

// The bedtime page is the last one before the install, and with no Ready
// page its Next installs: it says so, as the built-in pages would.
procedure CurPageChanged(CurPageID: Integer);
begin
  if CurPageID = BedPage.ID then
    WizardForm.NextButton.Caption := SetupMessage(msgButtonInstall);
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
    SaveBedtime;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  CloseSitnag;
  Result := '';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    CloseSitnag;
    // Whether the installer or autostart on wrote it, it points at the exe
    // that is about to go.
    RegDeleteValue(HKCU, RunKey, RunValue);
  end;
end;
