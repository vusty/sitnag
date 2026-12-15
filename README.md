# Sitnag

Short for sit-nag. A Windows tray tool that counts the time you spend at the
computer and, after an hour, asks for a five-minute warm-up. I know what the
warm-up is; what I kept doing was sitting for three hours straight.

![The reminder after an hour](docs/ask.png)

It is small, stays in the tray, and is hard to wave away: the window sits on
top of everything, has no close box, and a warm-up only counts if you actually
leave the keyboard.

## What it does

- **Counts real time at the computer.** The count grows while the keyboard or
  mouse is in use. Ten minutes without input, a locked screen or sleep count as
  a break and start it over; five minutes for coffee do not.
- **Asks after an hour.** A window in the middle of the screen offers to start
  the warm-up or to snooze for 5 or 30 minutes.
- **Stops bargaining at ninety minutes.** From there only the 5-minute snooze
  is left, a 30-minute one taken earlier ends at the ninety-minute mark, and
  every reminder turns red and carries a fact about what sitting does to the
  body, with the study it comes from. The whole list is in
  [facts.go](facts.go).
- **Shows what to do.** A mannequin goes through ten moves, half a minute
  each, from the neck down to marching in place, with a line on how to do
  each one.
- **Counts only a real warm-up.** The five-minute countdown runs only while
  the keyboard and mouse are left alone. Use them for three seconds and it
  stops, and the seconds it ran meanwhile are taken back, so pressing "start"
  and carrying on working earns nothing. A stray touch on the way out of the
  chair does not count.
- **Lets you put it off.** A warm-up started by a slip of the hand, or one
  that something urgent cuts short, has a snooze button of its own. Five
  minutes later the reminder is back, and the warm-up starts from the top.
- **Lets you go early.** "Start the warm-up now" in the tray menu opens the
  countdown at any moment: tired before the hour, or ready before a 30-minute
  snooze runs out. Once it is done the count starts over, as after any warm-up.
- **Sends you to bed, if you ask it to.** Give it a bedtime and a wake-up
  time in the installer. Half an hour before bedtime a reminder offers to go
  to bed (it locks the screen), to snooze for 5 minutes, or to snooze until
  bedtime, once an evening. From bedtime on it comes back every 5 minutes
  until the wake-up time, red, with only the 5-minute snooze, and shows how
  much sleep is left if you go now. Warm-up reminders keep quiet over the
  night. The Bedtime submenu in the tray moves the bedtime to any half hour
  from 21:00 to 03:00, or turns the reminder off, at any moment.

| Past ninety minutes | The warm-up | Paused while you use the computer |
|---|---|---|
| ![Urgent reminder](docs/urgent.png) | ![Warm-up](docs/warmup.png) | ![Paused warm-up](docs/paused.png) |

The interface is in English or Russian, picked from the first language in the
Windows language list (Settings > Time & language). `-lang en` or `-lang ru`
overrides it.

## Install

### With the installer

Download `sitnag-setup-<version>.exe` from
[Releases](https://github.com/vusty/sitnag/releases/latest) and run it. It
installs for your user only, without admin rights, into
`%LOCALAPPDATA%\Programs\sitnag`, adds Sitnag to the Start menu, offers to
start it with Windows, asks whether to send you to bed and when, and starts
it when done. It speaks English or Russian.

The installer is not signed, so the first time Windows stops it with "Windows
protected your PC": choose "More info", then "Run anyway". `/VERYSILENT`
installs without a single question.

Run a newer installer over an older version, installed by the installer or by
hand as below, and it closes the running Sitnag, replaces it and starts it
again, with the settings stored for autostart kept.

To uninstall, go to Settings > Apps > Installed apps. The log, the history,
the bedtime and the state of the evening stay in `%LOCALAPPDATA%\sitnag`;
delete the folder to remove them too.

### By hand

Build it from source, or download `sitnag.exe` from
[Releases](https://github.com/vusty/sitnag/releases). The exe is not signed,
so building it yourself is the better option. Every step below is a command,
so a coding agent with shell access can do it too: "install Sitnag from
github.com/vusty/sitnag following its README".

#### Build from source

You need Windows 10 or 11 (x64), [Go](https://go.dev/dl/) 1.27 or newer, and
git. In PowerShell:

```powershell
# Go and git, if they are not installed yet; open a new terminal afterwards
winget install GoLang.Go Git.Git

git clone https://github.com/vusty/sitnag.git
cd sitnag
go build -ldflags "-H=windowsgui -s -w" -o sitnag.exe .

$dir = "$env:LOCALAPPDATA\Programs\sitnag"
New-Item -ItemType Directory -Force $dir | Out-Null
Copy-Item sitnag.exe $dir
```

From Linux, macOS or WSL the same binary cross-compiles, no cgo involved:

```sh
GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui -s -w" -o sitnag.exe .
```

#### Or download it

```powershell
$dir = "$env:LOCALAPPDATA\Programs\sitnag"
New-Item -ItemType Directory -Force $dir | Out-Null
Invoke-WebRequest https://github.com/vusty/sitnag/releases/latest/download/sitnag.exe -OutFile "$dir\sitnag.exe"
Unblock-File "$dir\sitnag.exe"
```

#### Start it with Windows

```powershell
$dir = "$env:LOCALAPPDATA\Programs\sitnag"
& "$dir\sitnag.exe" autostart on -log "$env:LOCALAPPDATA\sitnag\sitnag.log" | Out-Host
Start-Process "$dir\sitnag.exe"
```

A chair appears in the tray. Hover over it to see how long you have been
sitting. The log is the only way to see afterwards what it decided and when.

Started without arguments, by a double click or from the Start menu, Sitnag
runs with the flags stored for autostart, or with the log in
`%LOCALAPPDATA%\sitnag\sitnag.log` if none are stored.

#### Uninstall

```powershell
& "$env:LOCALAPPDATA\Programs\sitnag\sitnag.exe" autostart off | Out-Host
```

Then choose Quit in the tray menu and delete `%LOCALAPPDATA%\Programs\sitnag`
and `%LOCALAPPDATA%\sitnag`, the folder with the log, the history, the
bedtime and the state of the evening.

## Settings

All settings are flags of `run`. Anything after `autostart on` is stored and
passed to `run` at logon, so to change a setting run `autostart on` again with
the new flags, then choose Quit in the tray menu and start Sitnag again from
the Start menu or with a double click: it picks up the new flags.

| Flag | Default | What it sets |
|---|---|---|
| `-remind` | `60m` | time at the computer before the first reminder |
| `-limit` | `90m` | past this only the short snooze is left, and the reminder turns red |
| `-away` | `10m` | no input this long counts as having left, and the count starts over |
| `-break` | `5m` | length of the warm-up |
| `-grace` | `3s` | input that goes on this long pauses the warm-up |
| `-busy` | `5s` | a paused warm-up goes on after this long without input |
| `-short`, `-long` | `5m`, `30m` | the two snoozes; the short one also puts off a running warm-up |
| `-bed` | none | bedtime as `hh:mm`, such as `00:30`; without it there is no bedtime reminder. Only until the installer or the tray sets one, see below |
| `-wake` | `07:00` | wake-up as `hh:mm`: the bedtime reminder stops then. The same |
| `-lang` | `auto` | `auto`, `en` or `ru` |
| `-log` | none | append a log of decisions to this file |
| `-history` | `%LOCALAPPDATA%\sitnag\history.jsonl` | append the history of events to this file; `-history=` turns it off |

For example, a reminder every 45 minutes:

```powershell
& "$env:LOCALAPPDATA\Programs\sitnag\sitnag.exe" autostart on -remind 45m -limit 75m -log "$env:LOCALAPPDATA\sitnag\sitnag.log" | Out-Host
```

The bedtime the installer or the tray sets is kept in
`%LOCALAPPDATA%\sitnag\bedtime.json`, and once that file is there it wins over
`-bed` and `-wake`; the installer moves them from the autostart command into
it. By hand it looks like this:

```json
{"on": true, "bed": "00:30", "wake": "09:00"}
```

The snooze until bedtime, once taken, is kept in
`%LOCALAPPDATA%\sitnag\evening.json`, so quitting and starting again does not
hand it back. Moving the bedtime makes a new evening, with that snooze on
offer again.

Small values make a quick end-to-end check:
`sitnag.exe run -remind 15s -limit 45s -break 10s -short 10s -long 30s`.

## History

Every reminder, snooze and warm-up also goes into the history file, one JSON
object per line, so statistics can be built from it later. The log is for
reading and changes with the interface language; the history keeps durations
in seconds:

```json
{"t":"2026-11-18T12:12:33+05:00","ev":"snooze","sat":3604,"len":1800}
{"t":"2026-11-18T12:42:33+05:00","ev":"warmup_start","sat":5404,"from":"reminder"}
{"t":"2026-11-18T12:47:50+05:00","ev":"warmup_done"}
```

`sat` is how long you had been at the computer, `len` how long a snooze
hides the reminder, `left` what remained of the warm-up. The events are
`start`, `quit`, `remind`, `snooze`, `left` (walked away with the reminder
up), `away` (a break without one), and `warmup_start`, `warmup_pause`,
`warmup_resume`, `warmup_putoff`, `warmup_done`, and for the evening
`bed_remind`, `bed_snooze`, `bed_sleep` (went to bed, screen locked),
and `bed_left` (screen locked or dark with the reminder up); the comments in
[internal/history](internal/history/history.go) say which fields each one
carries. The file never leaves the computer.

## How it decides

The time comes from `GetLastInputInfo`, the moment of the last keyboard or
mouse input anywhere in the session. The tool checks it once a second.

- Ten minutes with no input, a locked screen, or a gap that means the machine
  slept: you left, and the count starts over. Walking away while the reminder
  is up counts as the break too, and the window goes.
- During the warm-up the clock runs unless the computer is in use. Use is
  input that goes on for three seconds; a run of input ends after three
  seconds without any. Then the window turns amber and says so, the clock
  goes back to where it was when that input began, and it starts again after
  five seconds without input. The click on the start button and a single
  touch after it do not count as use.
- A warm-up put off is still owed: the reminder comes back when the snooze
  ends, even if the hour is not up, and keeps coming back until the warm-up
  is done or you have been away for ten minutes.
- The move on screen follows the countdown: a new one every thirty seconds of
  warm-up actually done, so a pause holds the move it caught.
- The bedtime reminder does not go by input: a film plays without a key
  pressed. It comes while the session is unlocked and the display is lit,
  from `WTSRegisterSessionNotification` and the `GUID_CONSOLE_DISPLAY_STATE`
  power notification, so a room left empty quietens it once the power plan
  turns the display off.
- The window never takes the keyboard focus (`WS_EX_NOACTIVATE`), so a
  keystroke meant for the editor cannot press one of its buttons. It ignores
  Alt+F4: it goes away through its buttons, or through Quit in the tray.

## Limits

Idle is input only. An hour on a call spent listening without touching the
mouse reads as having left the computer, and reading a long page without
scrolling during the warm-up reads as being away.

## Development

    go test ./internal/...    the decision logic, bedtime, the history and the saved evening; run on any OS
    GOOS=windows go vet ./...

The installer is an [Inno Setup](https://jrsoftware.org/isinfo.php) 7 script,
`installer/sitnag.iss`, packed around the `sitnag.exe` in the repository root.
Docker builds it from Linux or WSL; on Windows with Inno Setup installed,
`iscc /DVersion=0.3.0 installer\sitnag.iss` does the same:

    GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o sitnag.exe .
    docker run --rm -v "$PWD:/work" amake/innosetup /DVersion=0.3.0 installer/sitnag.iss

The window paints itself on a gradient: GDI+ draws the shapes, GDI the text.
To look at every screen without waiting for it, build the render test and
run it on Windows; it writes the PNGs this README shows:

    GOOS=windows go test -c -o win.test.exe ./internal/win
    SITNAG_RENDER=C:\temp\sitnag win.test.exe -test.run Render

The chair in the tray and on the exe is one icon, drawn from
`internal/tray/icons/chair.svg`. The header of `internal/tray/icons/make.py`
has the two commands that redraw it.

[granag](https://github.com/vusty/granag) is its sibling: it reminds you to
start recording in Granola when you unmute the microphone.

## License

MIT, see [LICENSE](LICENSE). The chair is from Google's
[Noto Emoji](https://github.com/googlefonts/noto-emoji), under the Apache
License 2.0: see `internal/tray/icons/LICENSE-noto-emoji`.
