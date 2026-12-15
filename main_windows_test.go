package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/vusty/sitnag/internal/bed"
)

func TestRunArgs(t *testing.T) {
	for _, c := range []struct {
		name    string
		cmdline string
		want    []string
	}{
		{"as autostart on writes it",
			`"C:\Users\me\AppData\Local\Programs\sitnag\sitnag.exe" run -log C:\Users\me\AppData\Local\sitnag\sitnag.log -bed 00:30 -wake 08:00`,
			[]string{"run", "-log", `C:\Users\me\AppData\Local\sitnag\sitnag.log`, "-bed", "00:30", "-wake", "08:00"}},
		{"a quoted path with spaces, as the installer writes it",
			`"C:\Users\Jo Doe\AppData\Local\Programs\sitnag\sitnag.exe" run -log "C:\Users\Jo Doe\AppData\Local\sitnag\sitnag.log"`,
			[]string{"run", "-log", `C:\Users\Jo Doe\AppData\Local\sitnag\sitnag.log`}},
		{"run alone", `"C:\sitnag.exe" run`, []string{"run"}},
		{"not run", `"C:\sitnag.exe" autostart on`, nil},
		{"the exe alone", `"C:\sitnag.exe"`, nil},
		{"empty", ``, nil},
	} {
		got, ok := runArgs(c.cmdline)
		if ok != (c.want != nil) || !slices.Equal(got, c.want) {
			t.Errorf("%s: runArgs = %q, %v; want %q", c.name, got, ok, c.want)
		}
	}
}

func TestBedTimes(t *testing.T) {
	got := bedTimes()
	if len(got) != 13 || got[0] != "21:00" || got[6] != "00:00" || got[12] != "03:00" {
		t.Fatalf("bedTimes = %q", got)
	}
}

func TestReadBedtime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bedtime.json")
	if _, err := readBedtime(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no file: %v, want ErrNotExist", err)
	}
	for _, c := range []struct {
		name, file string
		want       bed.Schedule
		bad        bool
	}{
		// What the installer writes: one line, no spaces.
		{"installer", `{"on":true,"bed":"00:30","wake":"08:00"}`, bed.Schedule{On: true, Bed: 30, Wake: 480}, false},
		{"off keeps the times", `{"on":false,"bed":"23:00","wake":"07:30"}`, bed.Schedule{Bed: 23 * 60, Wake: 450}, false},
		{"off with no times", `{"on":false}`, bed.Schedule{Wake: 7 * 60}, false},
		{"on with no wake-up", `{"on":true,"bed":"01:00"}`, bed.Schedule{On: true, Bed: 60, Wake: 7 * 60}, false},
		{"bad time", `{"on":true,"bed":"25:00","wake":"08:00"}`, bed.Schedule{}, true},
		{"same times", `{"on":true,"bed":"08:00","wake":"08:00"}`, bed.Schedule{}, true},
		{"not json", `bed 00:30`, bed.Schedule{}, true},
	} {
		if err := os.WriteFile(path, []byte(c.file), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := readBedtime(path)
		if (err != nil) != c.bad || (!c.bad && got != c.want) {
			t.Errorf("%s: readBedtime = %+v, %v; want %+v, bad %v", c.name, got, err, c.want, c.bad)
		}
	}
}

func TestFlagSchedule(t *testing.T) {
	if s, err := flagSchedule("00:30", "08:00"); err != nil || s != (bed.Schedule{On: true, Bed: 30, Wake: 480}) {
		t.Errorf("-bed 00:30 -wake 08:00: %+v, %v", s, err)
	}
	if s, err := flagSchedule("", "07:00"); err != nil || s.On {
		t.Errorf("no -bed: %+v, %v", s, err)
	}
	if _, err := flagSchedule("9pm", "07:00"); err == nil {
		t.Error("-bed 9pm taken")
	}
}
