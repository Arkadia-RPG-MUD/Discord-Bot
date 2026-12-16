package calendar

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNamedIshtarFeastsAcrossMidnight(t *testing.T) {
	for _, feast := range holidays("ishtar") {
		next := feast.Day%360 + 1
		for _, tc := range []struct {
			clock, kind string
			day, hour   int
		}{
			{"osma wieczorem", "noc", feast.Day, 20},
			{"jedenasta wieczorem", "noc", feast.Day, 23},
			{"polnoc", "noc", next, 0},
			{"piata nad ranem, przed wschodem slonca", "noc", next, 5},
			{"szosta nad ranem, przed wschodem slonca", "noc", next, 6},
			{"osma rano", "dzien", next, 8},
		} {
			line := fmt.Sprintf("Jest w przyblizeniu %s, %s %s wedlug rachuby czasu Starszego Ludu.", tc.clock, tc.kind, feast.Name)
			day, h, err := parseDate("ishtar", line)
			if err != nil || day != tc.day || h != tc.hour {
				t.Fatalf("%s: %d %d %v; want %d %d", line, day, h, err, tc.day, tc.hour)
			}
		}
	}
}

func TestSaovineRegressionPreservesMeasuredLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clock.json")
	s, e := Open(path, time.UTC)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Unix(1800000000, 0)
	s.now = func() time.Time { return now }
	a := Anchor{Phase: 5*hourSeconds + 12, At: now.Unix(), Radius: 2, Checked: now.Unix(), DateChecked: now.Unix(), EdgeAt: now.Unix() - 100, EdgeKind: "dusk", Source: "gmcp", LockSince: now.Unix() - 200}
	if e = s.write("ishtar", a); e != nil {
		t.Fatal(e)
	}
	line := "Jest w przyblizeniu piata nad ranem, przed wschodem slonca, noc Saovine wedlug rachuby czasu Starszego Ludu."
	observe := func(line string) Result {
		t.Helper()
		v, e := s.observe("ishtar", "api/test", map[string]string{"kind": "date", "line": line, "observed_at": fmt.Sprint(now.Unix())})
		if e != nil {
			t.Fatal(e)
		}
		return v.(Result)
	}
	r := observe(line)
	if r.View.Status != "locked" || r.View.Date != "1 Saovine" || r.View.Hour != "05:06" || r.View.Stats.Recalibrations != 0 || r.View.LockUptime != 200 {
		t.Fatal(r)
	}
	if b := s.clocks["ishtar"]; b.Phase != a.Phase || b.At != a.At || b.EdgeAt != a.EdgeAt || b.LockSince != a.LockSince {
		t.Fatal("LOCK moved", b)
	}
	now = now.Add(8 * time.Second)
	r = observe(line)
	if r.View.Hour != "05:10" || r.View.LockUptime != 208 {
		t.Fatal(r)
	}
	// The old release may have persisted the previous day. Repair it only
	// using a new observation, and do not pretend minutes are still measured.
	old := s.clocks["ishtar"]
	old.Phase = yearSeconds("ishtar") - daySeconds + old.Phase
	if e = s.write("ishtar", old); e != nil {
		t.Fatal(e)
	}
	now = now.Add(2 * time.Second)
	r = observe(line)
	if r.View.Status != "desync" || r.View.Date != "1 Saovine" || r.View.Stats.DateMismatch != 1 || r.View.Stats.HourMismatch != 0 || r.View.LockUptime != 0 {
		t.Fatal(r)
	}
	now = now.Add(2 * time.Second)
	r = observe(strings.Replace(line, "piata", "szosta", 1))
	if r.View.Stats.HourMismatch != 1 || r.View.Stats.DateMismatch != 1 || r.View.Status != "desync" {
		t.Fatal(r)
	}
}

func TestAmbiguousHolidayHourAndPendingLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clock.json")
	s, e := Open(path, time.UTC)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Unix(1800000000, 0)
	s.now = func() time.Time { return now }
	call := func(kind, line string) Result {
		t.Helper()
		v, e := s.observe("imperium", "api/test", map[string]string{"kind": kind, "line": line, "observed_at": fmt.Sprint(now.Unix())})
		if e != nil {
			t.Fatal(e)
		}
		now = now.Add(2 * time.Second)
		return v.(Result)
	}
	line := "Jest w przyblizeniu osma wieczorem, noc Geheimnisnacht wedlug Kalendarza Imperialnego."
	r := call("date", line)
	if r.Accepted || r.View.Status != "waiting" || r.View.Stats.HolidayAmbiguity != 1 {
		t.Fatal(r)
	}
	a := Anchor{Phase: 20*hourSeconds + 20, At: now.Unix(), Radius: 2, Checked: now.Unix(), DateChecked: now.Unix(), EdgeAt: now.Unix() - 200, EdgeKind: "dusk", Source: "gmcp"}
	if e = s.write("imperium", a); e != nil {
		t.Fatal(e)
	}
	r = call("date", line)
	if !r.Accepted || r.View.Status != "locked" || r.View.Stats.HolidayAmbiguity != 2 || r.View.DateChecked != a.DateChecked {
		t.Fatal(r)
	}
	r = call("date", strings.Replace(line, "osma", "dziewiata", 1))
	if r.View.Status != "desync" || !r.View.DateUncertain || r.View.Hour != "21:00" || r.View.Stats.HourMismatch != 1 {
		t.Fatal(r)
	}
	// Persist the uncertainty over restart; an edge alone cannot learn a date.
	s, e = Open(path, time.UTC)
	if e != nil {
		t.Fatal(e)
	}
	s.now = func() time.Time { return now }
	now = now.Add(10 * time.Second)
	r = call("dawn", "")
	if r.Accepted || !r.View.DateUncertain || r.View.Status != "desync" || r.View.Stats.DawnLocks != 0 {
		t.Fatal(r)
	}
	// A definite date can complete the new edge, including correcting a provisional day.
	r = call("date", "Jest w przyblizeniu dziewiata wieczorem, trzeci dzien miesiaca Nachhexen wedlug Kalendarza Imperialnego.")
	if r.View.Status != "locked" || r.View.DateUncertain || r.View.Date != "3 Nachexen" || r.View.Stats.DawnLocks != 1 {
		t.Fatal(r)
	}
}

func TestSaovineMidnightAndHoldover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clock.json")
	s, e := Open(path, time.UTC)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Unix(1800000000, 0)
	s.now = func() time.Time { return now }
	cycle := yearSeconds("ishtar")
	a := Anchor{Phase: cycle - 6, At: now.Unix(), Radius: 2, Checked: now.Unix(), DateChecked: now.Unix(), EdgeAt: now.Unix() - 600, EdgeKind: "dusk", Source: "gmcp", LockSince: now.Unix() - 3600}
	if e = s.write("ishtar", a); e != nil {
		t.Fatal(e)
	}
	call := func(kind, line string) Result {
		t.Helper()
		v, e := s.observe("ishtar", "api/test", map[string]string{"kind": kind, "line": line, "observed_at": fmt.Sprint(now.Unix())})
		if e != nil {
			t.Fatal(e)
		}
		return v.(Result)
	}
	if r := call("date", "Jest w przyblizeniu jedenasta wieczorem, noc Saovine wedlug rachuby czasu Starszego Ludu."); r.View.Date != "45 Velen" || r.View.Status != "locked" {
		t.Fatal(r)
	}
	now = now.Add(6 * time.Second)
	if r := call("date", "Jest w przyblizeniu polnoc, noc Saovine wedlug rachuby czasu Starszego Ludu."); r.View.Date != "1 Saovine" || r.View.Status != "locked" {
		t.Fatal(r)
	}
	now = now.Add(5 * time.Duration(hourSeconds) * time.Second)
	if r := call("date", "Jest w przyblizeniu piata nad ranem, przed wschodem slonca, noc Saovine wedlug rachuby czasu Starszego Ludu."); r.View.Date != "1 Saovine" || r.View.Status != "locked" {
		t.Fatal(r)
	}
	now = now.Add(time.Duration(2*hourSeconds) * time.Second)
	if r := call("dawn", ""); r.View.Status != "locked" || r.View.LockUptime != now.Unix()-a.LockSince || r.View.Stats.Recalibrations != 0 {
		t.Fatal(r)
	}
	now = now.Add(8 * time.Hour)
	s, e = Open(path, time.UTC)
	if e != nil {
		t.Fatal(e)
	}
	s.now = func() time.Time { return now }
	v := s.Views()[0]
	if v.Status != "holdover" || v.LockUptime != now.Unix()-a.LockSince {
		t.Fatal(v)
	}
}
