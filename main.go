//go:build windows

// sitnag counts the time spent at the computer and, after an hour, asks for a
// five-minute warm-up. With a bedtime set, it also sends you to bed. See
// README.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/vusty/sitnag/internal/bed"
	"github.com/vusty/sitnag/internal/figure"
	"github.com/vusty/sitnag/internal/history"
	"github.com/vusty/sitnag/internal/sit"
	"github.com/vusty/sitnag/internal/store"
	"github.com/vusty/sitnag/internal/tray"
	"github.com/vusty/sitnag/internal/win"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		// A double click or the Start menu shortcut: start the way logon
		// does, so the settings stored with autostart hold here too.
		args = startArgs()
	}
	var err error
	switch args[0] {
	case "run":
		err = run(args[1:])
	case "autostart":
		err = autostartCmd(args[1:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "sitnag:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: sitnag <run|autostart> [flags]")
	os.Exit(2)
}

func run(args []string) error {
	cfg := sit.DefaultConfig()
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	logPath := fs.String("log", "", "append the log to this file instead of stdout")
	// %LOCALAPPDATA%\sitnag: the history, the bedtime and the state of the
	// evening.
	dataDir, defaultHistory := "", ""
	if dir, err := os.UserCacheDir(); err == nil {
		dataDir = filepath.Join(dir, "sitnag")
		defaultHistory = filepath.Join(dataDir, "history.jsonl")
	}
	histPath := fs.String("history", defaultHistory, "append the event history to this file, for statistics; empty turns it off")
	langFlag := fs.String("lang", "auto", "auto, ru or en; auto follows the first language in the Windows language list")
	bedFlag := fs.String("bed", "", "bedtime as hh:mm, such as 00:30; empty leaves the bedtime reminder off. Only until the tray or the installer sets one")
	wakeFlag := fs.String("wake", "07:00", "wake-up as hh:mm: the bedtime reminder stops then. Only until the tray or the installer sets one")
	fs.DurationVar(&cfg.RemindAfter, "remind", cfg.RemindAfter, "time at the computer before the reminder")
	fs.DurationVar(&cfg.HardLimit, "limit", cfg.HardLimit, "past this only the short snooze is offered")
	fs.DurationVar(&cfg.Away, "away", cfg.Away, "no input this long counts as a break")
	fs.DurationVar(&cfg.Break, "break", cfg.Break, "length of the warm-up countdown")
	fs.DurationVar(&cfg.Grace, "grace", cfg.Grace, "input that goes on this long during the warm-up pauses it")
	fs.DurationVar(&cfg.Busy, "busy", cfg.Busy, "a paused warm-up goes on after this long without input")
	fs.DurationVar(&cfg.ShortSnooze, "short", cfg.ShortSnooze, "the short snooze")
	fs.DurationVar(&cfg.LongSnooze, "long", cfg.LongSnooze, "the long snooze")
	if err := fs.Parse(args); err != nil {
		return err
	}
	for name, d := range map[string]time.Duration{"remind": cfg.RemindAfter, "limit": cfg.HardLimit,
		"away": cfg.Away, "break": cfg.Break, "grace": cfg.Grace, "busy": cfg.Busy, "short": cfg.ShortSnooze, "long": cfg.LongSnooze} {
		if d <= 0 {
			return fmt.Errorf("-%s must be positive, got %v", name, d)
		}
	}

	sched, err := flagSchedule(*bedFlag, *wakeFlag)
	if err != nil {
		return err
	}

	lang, err := pickLanguage(*langFlag)
	if err != nil {
		return err
	}
	t = lang

	// Autostarted there is no console, so a log file is the only way to see
	// afterwards what the tool thought was happening.
	if *logPath != "" {
		if err := os.MkdirAll(filepath.Dir(*logPath), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(*logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		logOut = f
	}

	// One copy per session: a second one would mean two reminders at once.
	name, _ := windows.UTF16PtrFromString(`Local\sitnag`)
	if _, err := windows.CreateMutex(nil, false, name); errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		logf("already running, exiting")
		return nil
	}

	// The installer sets this event to have a running copy quit before it
	// replaces or removes the exe. Auto-reset: the wait it ends takes the
	// signal along, so the copy started after the install does not find it.
	quitName, _ := windows.UTF16PtrFromString(quitEvent)
	quitAsked, err := windows.CreateEvent(nil, 0, 0, quitName)
	if err != nil {
		logf("quit event: %v", err)
	}

	// Opened only past the check above, so a second copy cannot write to it.
	if *histPath != "" {
		h, err := history.Open(*histPath)
		if err != nil {
			logf("history off: %v", err)
		} else {
			defer h.Close()
			hist = h
		}
	}

	if dataDir != "" {
		eveningPath = filepath.Join(dataDir, "evening.json")
		bedtimePath = filepath.Join(dataDir, "bedtime.json")
	}
	bedFrom := "-bed and -wake"
	if bedtimePath != "" {
		switch s, err := readBedtime(bedtimePath); {
		case err == nil:
			sched, bedFrom = s, bedtimePath
		case !errors.Is(err, os.ErrNotExist):
			logf("bedtime: %v; going by -bed and -wake", err)
		}
	}
	evening := bed.New(bed.DefaultConfig(sched))
	if eveningPath != "" {
		var saved bed.Saved
		if err := store.Load(eveningPath, &saved); err == nil {
			evening.Restore(saved)
		} else if !errors.Is(err, os.ErrNotExist) {
			logf("evening state: %v", err)
		}
	}

	win.DPIAware()
	choices := make(chan win.Choice, 4)
	breakNow := make(chan struct{}, 1)
	bedPick := make(chan string, 1)
	w, err := win.Open(choices, win.Labels{
		Start:       t.start,
		Short:       fmt.Sprintf(t.snooze, human(cfg.ShortSnooze)),
		Long:        fmt.Sprintf(t.snooze, human(cfg.LongSnooze)),
		FactHeading: t.factHeading,
	})
	if err != nil {
		return fmt.Errorf("window: %w", err)
	}

	logf("start: remind after %v, limit %v, away %v, break %v (paused by %v of input, resumed %v after it), snooze %v/%v, language %s",
		cfg.RemindAfter, cfg.HardLimit, cfg.Away, cfg.Break, cfg.Grace, cfg.Busy, cfg.ShortSnooze, cfg.LongSnooze, t.lang)
	if hist != nil {
		logf("history: %s", *histPath)
	}
	logf("bedtime: %s, from %s", describe(sched), bedFrom)
	record(history.Event{Time: time.Now(), Kind: history.Start})
	tray.Run(tray.Options{
		Quit:     t.quit,
		BreakNow: t.breakNow,
		OnBreakNow: func() {
			// A click already waiting is enough; more of them change nothing.
			select {
			case breakNow <- struct{}{}:
			default:
			}
		},
		Status: t.trayStarting,
		Bedtime: &tray.Bedtime{
			Off:    t.menuBedOffItem,
			Times:  bedTimes(),
			OnPick: func(pick string) { bedPick <- pick },
		},
		OnReady: func() {
			trayBedtime(sched)
			go loop(sit.New(cfg), cfg, evening, w, choices, breakNow, bedPick)
			if quitAsked != 0 {
				go quitOn(quitAsked)
			}
		},
		OnQuit: func() {
			logf("quit")
			record(history.Event{Time: time.Now(), Kind: history.Quit})
		},
	})
	return nil
}

// quitEvent is the name of the event a running copy quits on, as on Quit in
// the tray menu. installer/sitnag.iss sets it.
const quitEvent = `Local\sitnag-quit`

func quitOn(ev windows.Handle) {
	if _, err := windows.WaitForSingleObject(ev, windows.INFINITE); err != nil {
		logf("quit event: %v", err)
		return
	}
	logf("asked to quit")
	tray.Quit()
}

// loop owns the state: every tick and every button press goes through here,
// so nothing needs a lock.
func loop(state *sit.State, cfg sit.Config, evening *bed.State, w *win.Window, choices <-chan win.Choice, breakNow <-chan struct{}, bedPick <-chan string) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()

	// Each reminder past the hard limit shows the next fact; the start is
	// random so a restart does not open on the same one.
	fact := int(time.Now().Unix()) % len(facts)
	var paused bool

	for {
		// Wall-clock time: see sit.State.Tick.
		now := time.Now().Round(0)
		// In the evening the bedtime reminder has the screen.
		if bc := evening.Config(); bc.On {
			if _, wake, in := bc.Evening(now); in {
				state.Quiet(wake)
			}
		}
		before := state.Sitting(now)
		switch state.Tick(now, win.Idle()) {
		case sit.Ask:
			fact = (fact + 1) % len(facts)
			logf("reminder: at the computer for %s", human(state.Sitting(now)))
			record(history.Event{Time: now, Kind: history.Remind, Sat: state.Sitting(now)})
			win.Beep(win.Attention)
		case sit.Left:
			logf("left with the reminder up after %s: counted as the break", human(before))
			record(history.Event{Time: now, Kind: history.Left, Sat: before})
		case sit.BreakDone:
			logf("warm-up done")
			record(history.Event{Time: now, Kind: history.WarmupDone})
			win.Beep(win.Done)
		default:
			if before > 0 && state.Sitting(now) == 0 {
				logf("away after %s at the computer: count restarted", human(before))
				record(history.Event{Time: now, Kind: history.Away, Sat: before})
			}
		}
		// A warm-up under way is time away from the screen, and the bedtime
		// reminder waits for it.
		switch evening.Tick(now, win.Present() && state.Mode() != sit.Breaking) {
		case bed.Ask:
			logf("bedtime reminder")
			record(history.Event{Time: now, Kind: history.BedRemind})
			win.Beep(win.Attention)
		case bed.Left:
			logf("left with the bedtime reminder up")
			record(history.Event{Time: now, Kind: history.BedLeft})
		case bed.Over:
			logf("bedtime reminder down: morning, or the bedtime moved")
		}
		if p := state.BreakPaused(); p != paused {
			if p {
				logf("warm-up paused at %s left: the computer is in use", clock(state.BreakLeft()))
				record(history.Event{Time: now, Kind: history.WarmupPause, Left: state.BreakLeft()})
			} else if state.Mode() == sit.Breaking {
				logf("warm-up resumed")
				record(history.Event{Time: now, Kind: history.WarmupResume, Left: state.BreakLeft()})
			}
			paused = p
		}
		render(state, cfg, evening, w, now, facts[fact])

		// A press goes straight back round the loop, so the window reacts at
		// once instead of on the next tick.
		select {
		case <-tick.C:
		case <-breakNow:
			now := time.Now().Round(0)
			if state.BreakNow(now) {
				logf("warm-up started from the tray after %s at the computer", human(state.Sitting(now)))
				record(history.Event{Time: now, Kind: history.WarmupStart, Sat: state.Sitting(now), From: history.FromTray})
			}
		case pick := <-bedPick:
			setBedtime(evening, pick)
		case c := <-choices:
			now := time.Now().Round(0)
			if evening.Asking() {
				bedChoice(evening, c, now)
				break
			}
			satD := state.Sitting(now)
			sat := human(satD)
			switch c {
			case win.Start:
				if state.StartBreak(now) {
					logf("warm-up started after %s at the computer", sat)
					record(history.Event{Time: now, Kind: history.WarmupStart, Sat: satD, From: history.FromReminder})
				}
			case win.Short, win.Long:
				// The short snooze is also the button on the warm-up itself.
				leftD := state.BreakLeft()
				switch {
				case state.Snooze(now, c == win.Long):
					logf("snoozed until %s after %s at the computer", state.SnoozedUntil().Format("15:04:05"), sat)
					record(history.Event{Time: now, Kind: history.Snooze, Sat: satD, Len: state.SnoozedUntil().Sub(now)})
				case c == win.Short && state.PutOff(now):
					logf("warm-up put off at %s left: the reminder comes back at %s", clock(leftD), state.SnoozedUntil().Format("15:04:05"))
					record(history.Event{Time: now, Kind: history.WarmupPutOff, Left: leftD, Len: state.SnoozedUntil().Sub(now)})
				}
			}
		}
	}
}

// bedChoice acts on a button of the bedtime reminder.
func bedChoice(evening *bed.State, c win.Choice, now time.Time) {
	switch c {
	case win.Start:
		if !evening.Sleep(now) {
			return
		}
		logf("going to bed: locking the screen")
		record(history.Event{Time: now, Kind: history.BedSleep})
		if err := win.Lock(); err != nil {
			logf("lock: %v", err)
		}
	case win.Short, win.Long:
		if !evening.Snooze(now, c == win.Long) {
			return
		}
		until := evening.SnoozedUntil()
		logf("bedtime reminder snoozed until %s", until.Format("15:04:05"))
		record(history.Event{Time: now, Kind: history.BedSnooze, Len: until.Sub(now)})
	default:
		return
	}
	// A restart must not hand the long snooze back.
	if eveningPath != "" {
		if err := store.Save(eveningPath, evening.Save()); err != nil {
			logf("evening state: %v", err)
		}
	}
}

// render makes the window and the tray match the state. fact is the one to
// show if the reminder comes past the hard limit.
func render(state *sit.State, cfg sit.Config, evening *bed.State, w *win.Window, now time.Time, fact fact) {
	if state.Mode() != sit.Breaking {
		if bc := evening.Config(); bc.On {
			if bedAt, wakeAt, in := bc.Evening(now); in {
				renderEvening(evening, w, now, bedAt, wakeAt)
				return
			}
		}
	}
	sat := state.Sitting(now)
	switch state.Mode() {
	case sit.Asking:
		if state.LongAllowed(now) {
			w.Ask(win.Ask{
				Title:   t.askTitle,
				Hero:    human(sat),
				Caption: fmt.Sprintf(t.askCaption, human(cfg.Break)),
				Long:    true,
			})
		} else {
			w.Ask(win.Ask{
				Title:   t.urgentTitle,
				Caption: fmt.Sprintf(t.urgentCaption, human(sat), human(cfg.ShortSnooze)),
				Fact:    fact.text(),
				Source:  fact.source,
			})
		}
		tray.Set(tray.Ask, fmt.Sprintf(t.trayAsk, human(sat)))
	case sit.Breaking:
		leftD := state.BreakLeft()
		left := clock(leftD)
		// The moves follow the countdown, not the wall clock: a paused warm-up
		// stays on the move it was paused at.
		move := int((cfg.Break-leftD)/moveEvery) % figure.Count
		cd := win.Countdown{
			Title:    t.breakTitle,
			Clock:    left,
			Move:     move,
			Name:     t.moves[move].name,
			Cue:      t.moves[move].cue,
			Note:     t.breakNote,
			Progress: 1 - float64(leftD)/float64(cfg.Break),
		}
		status := fmt.Sprintf(t.trayBreak, left)
		if state.BreakPaused() {
			// The mannequin stays, frozen; why it froze takes the place of
			// what to do.
			cd.Title = t.pausedTitle
			cd.Name, cd.Cue, cd.Note = "", t.pausedNote, ""
			cd.Paused = true
			status = fmt.Sprintf(t.trayPaused, left)
		}
		w.Countdown(cd)
		tray.Set(tray.Break, status)
	default:
		w.Hide()
		if sat == 0 {
			tray.Set(tray.Work, t.trayIdle)
			return
		}
		status := fmt.Sprintf(t.traySitting, human(sat))
		if until := state.SnoozedUntil(); until.After(now) {
			status += fmt.Sprintf(t.trayReturns, until.Format("15:04"))
		}
		tray.Set(tray.Work, status)
	}
}

// renderEvening is render from half an hour before bedtime until morning.
func renderEvening(evening *bed.State, w *win.Window, now, bedAt, wakeAt time.Time) {
	bc := evening.Config()
	late := !now.Before(bedAt)
	status := fmt.Sprintf(t.trayBed, bc.Bed)
	if late {
		status = fmt.Sprintf(t.trayLate, bc.Bed, human(ceilMinute(wakeAt.Sub(now))))
	}
	if !evening.Asking() {
		w.Hide()
		if until := evening.SnoozedUntil(); until.After(now) {
			status += fmt.Sprintf(t.trayReturns, until.Format("15:04"))
		}
		tray.Set(tray.Work, status)
		return
	}
	a := win.Ask{
		Title:   t.bedTitle,
		Hero:    human(ceilMinute(bedAt.Sub(now))),
		Caption: fmt.Sprintf(t.bedCaption, bc.Bed, bc.Wake),
		Look:    win.Evening,
		Long:    evening.LongAllowed(now),
		Buttons: win.Labels{
			Start: t.goToBed,
			Short: fmt.Sprintf(t.snooze, human(bc.ShortSnooze)),
			Long:  fmt.Sprintf(t.snoozeUntil, bc.Bed),
		},
	}
	if late {
		// What is left of the night speaks louder than the clock.
		a.Title = t.lateTitle
		a.Hero = human(ceilMinute(wakeAt.Sub(now)))
		a.Caption = fmt.Sprintf(t.lateCaption, bc.Wake, bc.Bed, human(bc.ShortSnooze))
		a.Look = win.Urgent
	}
	w.Ask(a)
	tray.Set(tray.Ask, status)
}

// ceilMinute rounds up to the minute: half a minute left is "1 min", not "0".
func ceilMinute(d time.Duration) time.Duration {
	return (d + time.Minute - 1).Truncate(time.Minute)
}

// bedtimePath is where the bedtime set in the tray or the installer is kept;
// empty keeps it in memory only.
var bedtimePath string

// bedtimeFile is how bedtime.json keeps the schedule. installer/sitnag.iss
// reads and writes it too: keep the two in step.
type bedtimeFile struct {
	On   bool   `json:"on"`
	Bed  string `json:"bed"`
	Wake string `json:"wake"`
}

// defaultWake is the wake-up when nothing sets one.
const defaultWake = "07:00"

// flagSchedule reads -bed and -wake, the way the bedtime was set before the
// tray could set it.
func flagSchedule(bedFlag, wakeFlag string) (bed.Schedule, error) {
	f := bedtimeFile{On: bedFlag != "", Bed: bedFlag, Wake: wakeFlag}
	if !f.On {
		f.Bed = "00:00"
	}
	s, err := f.schedule()
	if err != nil {
		return bed.Schedule{}, fmt.Errorf("-bed %s -wake %s: %w", bedFlag, wakeFlag, err)
	}
	return s, nil
}

// readBedtime reads bedtime.json.
func readBedtime(path string) (bed.Schedule, error) {
	var f bedtimeFile
	if err := store.Load(path, &f); err != nil {
		return bed.Schedule{}, err
	}
	s, err := f.schedule()
	if err != nil {
		return bed.Schedule{}, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func (f bedtimeFile) schedule() (bed.Schedule, error) {
	if f.Wake == "" {
		f.Wake = defaultWake
	}
	if f.Bed == "" && !f.On {
		f.Bed = "00:00"
	}
	var s bed.Schedule
	var err error
	if s.Bed, err = bed.ParseClock(f.Bed); err != nil {
		return s, err
	}
	if s.Wake, err = bed.ParseClock(f.Wake); err != nil {
		return s, err
	}
	s.On = f.On
	if s.On {
		if err := bed.DefaultConfig(s).Validate(); err != nil {
			return s, err
		}
	}
	return s, nil
}

// bedTimes are the bedtimes the tray offers: every half hour from 21:00 to
// 03:00.
func bedTimes() []string {
	var times []string
	for m := 21 * 60; m <= 27*60; m += 30 {
		times = append(times, bed.Clock(m%(24*60)).String())
	}
	return times
}

// setBedtime acts on a pick in the tray: a time, or "" for off.
func setBedtime(evening *bed.State, pick string) {
	s := evening.Config().Schedule
	if pick == "" {
		s.On = false
	} else {
		c, err := bed.ParseClock(pick)
		if err != nil {
			logf("bedtime %q: %v", pick, err)
			return
		}
		s.On, s.Bed = true, c
		if err := bed.DefaultConfig(s).Validate(); err != nil {
			logf("bedtime %s: %v", pick, err)
			return
		}
	}
	evening.SetSchedule(s)
	logf("bedtime set in the tray: %s", describe(s))
	if bedtimePath != "" {
		f := bedtimeFile{On: s.On, Bed: s.Bed.String(), Wake: s.Wake.String()}
		if err := store.Save(bedtimePath, f); err != nil {
			logf("bedtime: %v", err)
		}
	}
	trayBedtime(s)
}

// trayBedtime shows the schedule in the tray's bedtime submenu.
func trayBedtime(s bed.Schedule) {
	title, current := t.menuBedOff, ""
	if s.On {
		title, current = fmt.Sprintf(t.menuBed, s.Bed), s.Bed.String()
	}
	tray.SetBedtime(title, current, fmt.Sprintf(t.menuWake, s.Wake))
}

// eveningPath is where the state of the evening is kept, so quitting and
// starting again does not hand back the snooze until bedtime; empty keeps it
// in memory only.
var eveningPath string

// describe renders a schedule for the log and the history.
func describe(s bed.Schedule) string {
	if !s.On {
		return "off"
	}
	return fmt.Sprintf("on %v-%v", s.Bed, s.Wake)
}

// moveEvery is how long the warm-up stays on one move. Ten moves of half a
// minute fill the default five minutes exactly; a longer warm-up goes round
// again.
const moveEvery = 30 * time.Second

// human renders a duration the way the window speaks: "42 min", "1 h 05 min".
// Seconds only show up with test-sized flags.
func human(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf(t.sec, int(d/time.Second))
	}
	m := int(d / time.Minute)
	switch {
	case m < 60:
		return fmt.Sprintf(t.min, m)
	case m%60 == 0:
		return fmt.Sprintf(t.hour, m/60)
	default:
		return fmt.Sprintf(t.hourMin, m/60, m%60)
	}
}

// clock renders the countdown as m:ss, rounding up so it never shows 0:00
// while time is left.
func clock(d time.Duration) string {
	s := int((d + time.Second - 1) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

const autostartKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// runValue is the name of the entry under autostartKey.
const runValue = "Sitnag"

// autostartCmd turns logon startup on and off through the Run key, the same
// way granag does it.
func autostartCmd(args []string) error {
	action := "status"
	if len(args) > 0 {
		action = args[0]
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, autostartKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	switch action {
	case "on":
		self, err := os.Executable()
		if err != nil {
			return err
		}
		// Anything after "on" is passed to run at logon, which is how the log
		// file gets set.
		value := `"` + self + `" run`
		for _, arg := range args[1:] {
			if strings.ContainsAny(arg, ` "`) {
				value += ` "` + arg + `"`
				continue
			}
			value += " " + arg
		}
		// Value names ignore case, and overwriting one keeps the case it was
		// created with, so a value left by an older build has to go first.
		if err := k.DeleteValue(runValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		if err := k.SetStringValue(runValue, value); err != nil {
			return err
		}
		fmt.Println("autostart on:", value)
	case "off":
		if err := k.DeleteValue(runValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		fmt.Println("autostart off")
	case "status":
		v, err := storedRun()
		if errors.Is(err, registry.ErrNotExist) {
			fmt.Println("autostart off")
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Println("autostart on:", v)
	default:
		return fmt.Errorf("autostart: want on, off or status, got %q", action)
	}
	return nil
}

// storedRun returns the command autostart on stored for logon.
func storedRun() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, autostartKey, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runValue)
	return v, err
}

// startArgs is what a start without arguments runs: the command stored for
// logon if there is one, or else run with the log where the README puts it.
func startArgs() []string {
	if v, err := storedRun(); err == nil {
		if args, ok := runArgs(v); ok {
			return args
		}
	}
	args := []string{"run"}
	if dir, err := os.UserCacheDir(); err == nil {
		args = append(args, "-log", filepath.Join(dir, "sitnag", "sitnag.log"))
	}
	return args
}

// runArgs takes the arguments after the exe out of a stored command line,
// provided they start with run.
func runArgs(cmdline string) ([]string, bool) {
	parts, err := windows.DecomposeCommandLine(cmdline)
	if err != nil || len(parts) < 2 || parts[1] != "run" {
		return nil, false
	}
	return parts[1:], true
}

// logOut is where logf writes; -log points it at a file.
var logOut io.Writer = os.Stdout

func logf(format string, args ...any) {
	fmt.Fprintf(logOut, "%s  %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
}

// hist is where record writes; nil when -history is empty or the file could
// not be opened.
var hist *history.Writer

// record adds an event to the history. A failure only goes to the log: the
// reminder matters more than its statistics.
func record(e history.Event) {
	if hist == nil {
		return
	}
	if err := hist.Add(e); err != nil {
		logf("history: %v", err)
	}
}
