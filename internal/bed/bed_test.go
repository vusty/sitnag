package bed

import (
	"encoding/json"
	"testing"
	"time"
)

var loc = time.FixedZone("UTC+5", 5*60*60)

// at is a moment on 8-9 December 2026; hours past 24 run into the 9th.
func at(h, m int) time.Time {
	return time.Date(2026, 12, 8, h, m, 0, 0, loc)
}

func sched(bed, wake string) Schedule {
	b, err := ParseClock(bed)
	if err != nil {
		panic(err)
	}
	w, err := ParseClock(wake)
	if err != nil {
		panic(err)
	}
	return Schedule{On: true, Bed: b, Wake: w}
}

func TestParseClock(t *testing.T) {
	for in, want := range map[string]Clock{"00:30": 30, "9:00": 540, "23:59": 1439} {
		if got, err := ParseClock(in); err != nil || got != want {
			t.Errorf("ParseClock(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "24:00", "12:60", "9", "9:00pm", "-1:00"} {
		if _, err := ParseClock(in); err == nil {
			t.Errorf("ParseClock(%q) took it", in)
		}
	}
	if s := Clock(30).String(); s != "00:30" {
		t.Errorf("String = %q", s)
	}
}

func TestValidate(t *testing.T) {
	if err := DefaultConfig(sched("00:30", "09:00")).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := DefaultConfig(sched("23:00", "23:00")).Validate(); err == nil {
		t.Fatal("same times taken")
	}
	// Bed 09:00, wake 08:45: the evening would start before the morning ends.
	if err := DefaultConfig(sched("09:00", "08:45")).Validate(); err == nil {
		t.Fatal("an evening of a whole day taken")
	}
}

func TestEveningAfterMidnight(t *testing.T) {
	c := DefaultConfig(sched("00:30", "09:00"))
	for _, tc := range []struct {
		now  time.Time
		in   bool
		bedH int // bedtime, hours from the 8th 00:00
	}{
		{at(23, 59), false, 0},
		{at(24, 0), true, 24},
		{at(24, 29), true, 24},
		{at(27, 0), true, 24},
		{at(32, 59), true, 24},
		{at(33, 0), false, 0},
		{at(8, 0), true, 0}, // the morning of the 8th belongs to the night before
	} {
		bed, wake, in := c.Evening(tc.now)
		if in != tc.in {
			t.Errorf("%v: in %v, want %v", tc.now, in, tc.in)
			continue
		}
		if in && !bed.Equal(at(tc.bedH, 30)) {
			t.Errorf("%v: bed %v", tc.now, bed)
		}
		if in && !wake.Equal(at(tc.bedH+9, 0)) {
			t.Errorf("%v: wake %v", tc.now, wake)
		}
	}
}

func TestEveningBeforeMidnight(t *testing.T) {
	c := DefaultConfig(sched("23:00", "07:00"))
	bed, wake, in := c.Evening(at(22, 30))
	if !in || !bed.Equal(at(23, 0)) || !wake.Equal(at(31, 0)) {
		t.Fatalf("22:30: %v %v %v", bed, wake, in)
	}
	bed, _, in = c.Evening(at(26, 0))
	if !in || !bed.Equal(at(23, 0)) {
		t.Fatalf("02:00: %v %v", bed, in)
	}
	if _, _, in := c.Evening(at(22, 29)); in {
		t.Fatal("22:29 is still the day")
	}
}

// run ticks every 10 seconds from..to with someone at the screen, and returns
// the times of the Ask events.
func run(s *State, from, to time.Time) []time.Time {
	var asks []time.Time
	for now := from; now.Before(to); now = now.Add(10 * time.Second) {
		if s.Tick(now, true) == Ask {
			asks = append(asks, now)
		}
	}
	return asks
}

func TestFirstAskHalfAnHourBefore(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	asks := run(s, at(23, 0), at(24, 1))
	if len(asks) != 1 || !asks[0].Equal(at(24, 0)) {
		t.Fatalf("asks %v, want one at 00:00", asks)
	}
	if !s.LongAllowed(at(24, 0)) {
		t.Fatal("long snooze not offered before bedtime")
	}
}

func TestLongSnoozeOnceAndUpToBedtime(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	run(s, at(24, 0), at(24, 5))
	// A short one first, then the long one: it still ends at bedtime.
	if !s.Snooze(at(24, 5), false) {
		t.Fatal("short snooze refused")
	}
	asks := run(s, at(24, 5), at(24, 11))
	if len(asks) != 1 || !asks[0].Equal(at(24, 10)) {
		t.Fatalf("asks %v, want 00:10", asks)
	}
	if !s.Snooze(at(24, 10), true) || !s.SnoozedUntil().Equal(at(24, 30)) {
		t.Fatalf("long snooze until %v, want 00:30", s.SnoozedUntil())
	}
	asks = run(s, at(24, 10), at(24, 31))
	if len(asks) != 1 || !asks[0].Equal(at(24, 30)) {
		t.Fatalf("asks %v, want 00:30", asks)
	}
	if s.LongAllowed(at(24, 30)) {
		t.Fatal("long snooze offered twice")
	}
	// Asked for long, gets short.
	s.Snooze(at(24, 30), true)
	if !s.SnoozedUntil().Equal(at(24, 35)) {
		t.Fatalf("until %v, want 00:35", s.SnoozedUntil())
	}
}

func TestOnlyShortAfterBedtime(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	// Sat down at 01:00, long snooze never used.
	run(s, at(25, 0), at(25, 1))
	if s.LongAllowed(at(25, 0)) {
		t.Fatal("long snooze offered after bedtime")
	}
	s.Snooze(at(25, 0), true)
	if !s.SnoozedUntil().Equal(at(25, 5)) {
		t.Fatalf("until %v", s.SnoozedUntil())
	}
}

func TestEveryFiveMinutesUntilMorning(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	n := 0
	for now := at(24, 30); now.Before(at(34, 0)); now = now.Add(10 * time.Second) {
		if s.Tick(now, true) == Ask {
			n++
			s.Snooze(now, false)
		}
	}
	// 00:30 to 09:00 is 8.5 hours: 102 reminders, none after 09:00.
	if n != 102 {
		t.Fatalf("%d reminders, want 102", n)
	}
}

func TestLeftAndBack(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	run(s, at(24, 40), at(24, 41))
	if ev := s.Tick(at(24, 41), false); ev != Left {
		t.Fatalf("locked screen: %v, want Left", ev)
	}
	if ev := s.Tick(at(26, 0), false); ev != None {
		t.Fatalf("away: %v", ev)
	}
	if ev := s.Tick(at(26, 0), true); ev != Ask {
		t.Fatalf("back at 02:00: %v, want Ask", ev)
	}
}

func TestOverInTheMorning(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	run(s, at(32, 59), at(33, 0))
	if !s.Asking() {
		t.Fatal("not asking at 08:59")
	}
	if ev := s.Tick(at(33, 0), true); ev != Over {
		t.Fatalf("09:00: %v, want Over", ev)
	}
}

func TestOffNeverAsks(t *testing.T) {
	sc := sched("00:30", "09:00")
	sc.On = false
	s := New(DefaultConfig(sc))
	if asks := run(s, at(23, 0), at(26, 0)); len(asks) != 0 {
		t.Fatalf("asks %v while off", asks)
	}
}

func TestTurnedOffTakesTheReminderDown(t *testing.T) {
	sc := sched("00:30", "09:00")
	s := New(DefaultConfig(sc))
	run(s, at(24, 40), at(24, 41))
	if !s.Asking() {
		t.Fatal("not asking at 00:40")
	}
	sc.On = false
	s.SetSchedule(sc)
	if ev := s.Tick(at(24, 41), true); ev != Over {
		t.Fatalf("turned off: %v, want Over", ev)
	}
	if asks := run(s, at(24, 41), at(26, 0)); len(asks) != 0 {
		t.Fatalf("asks %v after turning off", asks)
	}
}

func TestMovedLaterIsANewEvening(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	run(s, at(24, 0), at(24, 1))
	s.Snooze(at(24, 1), true)
	s.SetSchedule(sched("02:00", "09:00"))
	// 00:31 is before the new evening starts at 01:30: the reminder is down.
	if ev := s.Tick(at(24, 31), true); ev != None || s.Asking() {
		t.Fatalf("00:31 after moving to 02:00: %v, asking %v", ev, s.Asking())
	}
	if asks := run(s, at(24, 31), at(25, 30)); len(asks) != 0 {
		t.Fatalf("asks %v before the new evening", asks)
	}
	run(s, at(25, 30), at(25, 31))
	if !s.Asking() || !s.LongAllowed(at(25, 30)) {
		t.Fatalf("01:30: asking %v, long snooze %v; want both", s.Asking(), s.LongAllowed(at(25, 30)))
	}
}

func TestNewEveningResets(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	run(s, at(24, 0), at(24, 1))
	s.Snooze(at(24, 0), true)
	next := at(48, 0)
	run(s, next, next.Add(time.Minute))
	if !s.LongAllowed(next) {
		t.Fatal("long snooze not back the next evening")
	}
}

func TestRestoreKeepsTheLongSnoozeUsed(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	run(s, at(24, 0), at(24, 1))
	s.Snooze(at(24, 0), true)
	b, err := json.Marshal(s.Save())
	if err != nil {
		t.Fatal(err)
	}

	// Quit and started again at 00:10.
	var v Saved
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	s2 := New(DefaultConfig(sched("00:30", "09:00")))
	s2.Restore(v)
	if asks := run(s2, at(24, 10), at(24, 31)); len(asks) != 1 || !asks[0].Equal(at(24, 30)) {
		t.Fatalf("asks %v after restart, want 00:30", asks)
	}
	if s2.LongAllowed(at(24, 30)) {
		t.Fatal("restart gave the long snooze back")
	}
}

func TestSleep(t *testing.T) {
	s := New(DefaultConfig(sched("00:30", "09:00")))
	run(s, at(24, 30), at(24, 31))
	if !s.Sleep(at(24, 31)) || s.Asking() {
		t.Fatal("Sleep left the reminder up")
	}
	if ev := s.Tick(at(24, 32), true); ev != None {
		t.Fatalf("right after Sleep: %v", ev)
	}
}
