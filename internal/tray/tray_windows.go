// Package tray puts sitnag in the notification area: a chair, a tooltip and
// a menu line with how long you have been sitting, a way to start the warm-up
// early, a submenu to set the bedtime or turn it off, and a way to quit.
package tray

import (
	_ "embed"
	"sync"

	"github.com/getlantern/systray"
)

// The same chair the exe carries; icons/make.py draws it.
//
//go:embed icons/chair.ico
var chair []byte

// State is what the tool is doing, as far as the menu cares.
type State int

const (
	Work  State = iota // counting
	Ask                // time to get up
	Break              // warm-up running
)

// Options wires the tray to the rest of the tool.
type Options struct {
	// Quit is the caption of the menu item that exits.
	Quit string
	// BreakNow is the caption of the menu item that starts the warm-up
	// without waiting for the reminder.
	BreakNow string
	// OnBreakNow runs on the tray's goroutine when that item is clicked.
	OnBreakNow func()
	// Status is the first status line, until the tool sets its own.
	Status string
	// OnReady runs once the icon exists; Set is safe to call from then on.
	OnReady func()
	// OnQuit runs after the tray closes.
	OnQuit func()
	// Bedtime is the submenu under the warm-up item; nil leaves it out.
	Bedtime *Bedtime
}

// Bedtime is the bedtime submenu: an item that turns the reminder off, one
// per bedtime on offer, and a line on the wake-up at the bottom.
type Bedtime struct {
	// Off is the caption of the item that turns the reminder off.
	Off string
	// Times are the bedtimes on offer, as hh:mm.
	Times []string
	// OnPick runs on its own goroutine with a time from Times, or "" for off.
	OnPick func(string)
}

var (
	mu         sync.Mutex
	statusItem *systray.MenuItem
	breakItem  *systray.MenuItem
	bedMenu    *systray.MenuItem
	bedOff     *systray.MenuItem
	bedTimes   map[string]*systray.MenuItem
	bedWake    *systray.MenuItem
	lastState  = State(-1)
	lastStatus string
)

// Run shows the icon and blocks until the user quits. It must be called on the
// main goroutine: the tray owns a window message loop.
func Run(o Options) {
	followMenuTheme()
	systray.Run(func() { ready(o) }, o.OnQuit)
}

// Quit closes the tray as its Quit item does: Run returns after OnQuit. Safe
// from any goroutine once OnReady has run.
func Quit() {
	systray.Quit()
}

// Set tells the tray what the tool is doing and changes the status line. Safe
// from any goroutine; repeating the same values costs nothing.
func Set(state State, status string) {
	mu.Lock()
	defer mu.Unlock()
	if state != lastState {
		// A warm-up is already running: nothing to start.
		if breakItem != nil {
			if state == Break {
				breakItem.Disable()
			} else {
				breakItem.Enable()
			}
		}
		lastState = state
	}
	if status != lastStatus {
		systray.SetTooltip("Sitnag: " + status)
		if statusItem != nil {
			statusItem.SetTitle(status)
		}
		lastStatus = status
	}
}

// addBedtime builds the bedtime submenu. Its captions and ticks come from
// SetBedtime.
func addBedtime(b *Bedtime) {
	menu := systray.AddMenuItem("", "")
	pick := func(item *systray.MenuItem, value string) {
		go func() {
			for range item.ClickedCh {
				b.OnPick(value)
			}
		}()
	}
	off := menu.AddSubMenuItemCheckbox(b.Off, "", false)
	pick(off, "")
	times := make(map[string]*systray.MenuItem, len(b.Times))
	for _, tm := range b.Times {
		times[tm] = menu.AddSubMenuItemCheckbox(tm, "", false)
		pick(times[tm], tm)
	}
	wake := menu.AddSubMenuItem("", "")
	wake.Disable()

	mu.Lock()
	bedMenu, bedOff, bedTimes, bedWake = menu, off, times, wake
	mu.Unlock()
}

// SetBedtime shows the bedtime: title is the caption of the submenu, current
// the time to tick ("" ticks Off, a time not on offer ticks nothing), and wake
// the line at the bottom. Safe from any goroutine once OnReady has run.
func SetBedtime(title, current, wake string) {
	mu.Lock()
	defer mu.Unlock()
	if bedMenu == nil {
		return
	}
	bedMenu.SetTitle(title)
	bedWake.SetTitle(wake)
	check(bedOff, current == "")
	for tm, item := range bedTimes {
		check(item, tm == current)
	}
}

func check(item *systray.MenuItem, on bool) {
	if on {
		item.Check()
	} else {
		item.Uncheck()
	}
}

func ready(o Options) {
	systray.SetIcon(chair)
	systray.SetTitle("Sitnag")
	item := systray.AddMenuItem("", "")
	item.Disable()
	breakNow := systray.AddMenuItem(o.BreakNow, "")
	if b := o.Bedtime; b != nil {
		addBedtime(b)
	}
	systray.AddSeparator()
	quit := systray.AddMenuItem(o.Quit, "")

	mu.Lock()
	statusItem = item
	breakItem = breakNow
	mu.Unlock()
	Set(Work, o.Status)

	go func() {
		for {
			select {
			case <-breakNow.ClickedCh:
				if o.OnBreakNow != nil {
					o.OnBreakNow()
				}
			case <-quit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
	if o.OnReady != nil {
		o.OnReady()
	}
}
