// Package bed decides when it is time to go to sleep. Like package sit it
// knows nothing about Windows: the caller feeds it the clock and whether
// anyone is at the screen, and acts on what comes back.
//
// The evening starts Warn before bedtime and ends at the wake-up time. In it
// the reminder comes whenever someone is at the screen and no snooze is
// running. Before bedtime the long snooze is on offer once an evening and
// never runs past bedtime; from bedtime on only the short one is left.
package bed

import (
	"errors"
	"fmt"
	"time"
)

// Clock is a time of day, in minutes after midnight.
type Clock int

const day = 24 * 60

// ParseClock reads "00:30" or "9:00".
func ParseClock(s string) (Clock, error) {
	var h, m int
	var rest string
	if n, _ := fmt.Sscanf(s, "%d:%d%s", &h, &m, &rest); n != 2 || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("time of day %q: want hh:mm", s)
	}
	return Clock(h*60 + m), nil
}

// String renders the clock as hh:mm.
func (c Clock) String() string { return fmt.Sprintf("%02d:%02d", int(c)/60, int(c)%60) }

// on returns the clock on the given calendar day. time.Date normalises a day
// out of range, so d+1 is the next day whatever the month.
func (c Clock) on(y int, m time.Month, d int, loc *time.Location) time.Time {
	return time.Date(y, m, d, int(c)/60, int(c)%60, 0, 0, loc)
}

// Schedule is when to go to sleep and when to get up. The tray menu can move
// the bedtime or turn it off at any moment, see State.SetSchedule.
type Schedule struct {
	On        bool
	Bed, Wake Clock
}

// Config is a schedule plus the durations the reminder runs on.
type Config struct {
	Schedule
	// Warn is how long before bedtime the evening starts.
	Warn time.Duration
	// LongSnooze is offered once an evening, before bedtime, and is cut short
	// so it ends at bedtime.
	LongSnooze time.Duration
	// ShortSnooze is the only snooze from bedtime on.
	ShortSnooze time.Duration
}

// DefaultConfig is the first reminder half an hour before bedtime, one snooze
// up to bedtime, then a reminder every five minutes until morning.
func DefaultConfig(s Schedule) Config {
	return Config{Schedule: s, Warn: 30 * time.Minute, LongSnooze: 30 * time.Minute, ShortSnooze: 5 * time.Minute}
}

// Validate checks that the evening fits in a day: bedtime and wake-up differ,
// and the day between waking and the next evening is not empty.
func (c Config) Validate() error {
	if c.Bed == c.Wake {
		return errors.New("bedtime and wake-up are the same")
	}
	night := time.Duration((int(c.Wake)-int(c.Bed)+day)%day) * time.Minute
	if c.Warn < 0 || c.Warn+night >= 24*time.Hour {
		return fmt.Errorf("an evening from %v before %v to %v leaves no day", c.Warn, c.Bed, c.Wake)
	}
	if c.LongSnooze <= 0 || c.ShortSnooze <= 0 {
		return errors.New("snoozes must be positive")
	}
	return nil
}

// Evening finds the evening now falls in: its bedtime and the wake-up after
// it. in is false during the day, and then the times mean nothing.
func (c Config) Evening(now time.Time) (bed, wake time.Time, in bool) {
	y, m, d := now.Date()
	loc := now.Location()
	for _, off := range []int{-1, 0, 1} {
		b := c.Bed.on(y, m, d+off, loc)
		w := c.Wake.on(y, m, d+off, loc)
		if !w.After(b) {
			w = c.Wake.on(y, m, d+off+1, loc)
		}
		if !now.Before(b.Add(-c.Warn)) && now.Before(w) {
			return b, w, true
		}
	}
	return time.Time{}, time.Time{}, false
}

// Event tells the caller what changed on a tick.
type Event int

const (
	// None means nothing to show or hide.
	None Event = iota
	// Ask means the reminder is due.
	Ask
	// Left means nobody is at the screen any more with the reminder up: the
	// screen was locked or went dark, or the machine slept.
	Left
	// Over means morning came with the reminder up.
	Over
)

// State is the reminder's memory between ticks. The zero value is not usable;
// call New.
type State struct {
	cfg      Config
	bed      time.Time // bedtime of the evening the rest is about
	longUsed bool      // the long snooze has been taken this evening
	snoozed  time.Time // no reminder before this
	asking   bool
}

// New starts with no evening behind it.
func New(cfg Config) *State {
	return &State{cfg: cfg}
}

// Config is the configuration in use.
func (s *State) Config() Config { return s.cfg }

// SetSchedule changes the schedule while the tool runs; the caller checks it
// with Validate first. A reminder up when the evening moves away or the
// bedtime goes off comes down on the next tick, as in the morning. A bedtime
// that moves makes a new evening, with the long snooze on offer again.
func (s *State) SetSchedule(sc Schedule) { s.cfg.Schedule = sc }

// Tick advances the clock. here says whether someone is at the screen: it is
// unlocked and lit. Watching a film touches neither the keyboard nor the
// mouse, so input is not the test.
func (s *State) Tick(now time.Time, here bool) Event {
	bed, _, in := s.cfg.Evening(now)
	if !s.cfg.On || !in {
		if s.asking {
			s.asking = false
			return Over
		}
		return None
	}
	if !bed.Equal(s.bed) {
		s.bed = bed
		s.longUsed = false
		s.snoozed = time.Time{}
	}
	if !here {
		if s.asking {
			s.asking = false
			return Left
		}
		return None
	}
	if !s.asking && !now.Before(s.snoozed) {
		s.asking = true
		return Ask
	}
	return None
}

// Snooze hides the reminder for the short or the long delay. The long one is
// honoured only while LongAllowed, and ends at bedtime at the latest.
func (s *State) Snooze(now time.Time, long bool) bool {
	if !s.asking {
		return false
	}
	until := now.Add(s.cfg.ShortSnooze)
	if long && s.LongAllowed(now) {
		until = now.Add(s.cfg.LongSnooze)
		if until.After(s.bed) {
			until = s.bed
		}
		s.longUsed = true
	}
	s.snoozed = until
	s.asking = false
	return true
}

// Sleep takes the reminder down because the user is going to bed. The caller
// locks the screen; the short snooze covers the moment before the lock lands.
func (s *State) Sleep(now time.Time) bool {
	if !s.asking {
		return false
	}
	s.snoozed = now.Add(s.cfg.ShortSnooze)
	s.asking = false
	return true
}

// Asking says whether the reminder is up.
func (s *State) Asking() bool { return s.asking }

// LongAllowed says whether the long snooze is still on offer: once an
// evening, and only before bedtime.
func (s *State) LongAllowed(now time.Time) bool {
	return !s.longUsed && now.Before(s.bed)
}

// SnoozedUntil is when a snoozed reminder comes back, zero if none is pending.
func (s *State) SnoozedUntil() time.Time { return s.snoozed }

// Saved is the part of the state that has to outlive a restart, or quitting
// and starting again would hand out a fresh long snooze.
type Saved struct {
	Bed      time.Time `json:"bed"`
	LongUsed bool      `json:"long_used"`
	Snoozed  time.Time `json:"snoozed"`
}

// Save returns what to keep.
func (s *State) Save() Saved {
	return Saved{Bed: s.bed, LongUsed: s.longUsed, Snoozed: s.snoozed}
}

// Restore takes back what was kept. An evening that is over by now is
// forgotten on the next tick.
func (s *State) Restore(v Saved) {
	s.bed = v.Bed
	s.longUsed = v.LongUsed
	s.snoozed = v.Snoozed
}
