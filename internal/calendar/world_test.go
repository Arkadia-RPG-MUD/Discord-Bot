package calendar

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"arkadia-bot/internal/core"
)

func testWorld(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Warsaw")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(filepath.Join(t.TempDir(), "calendar.json"), zone)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 17, 13, 49, 46, 0, zone)
	s.now = func() time.Time { return now }
	return s, &now
}

func exampleSystem() map[string]string {
	return map[string]string{"born": "Cz, 10 XII 2026, 09:11:14", "local_time": "Cz, 17 XII 2026, 13:49:46", "uptime": "7 dni 4 godziny 38 minut 32 sekundy", "darkness": "56"}
}

func recordWorld(t *testing.T, s *Service, p map[string]string) *WorldView {
	t.Helper()
	value, err := s.Execute(context.Background(), core.Request{Module: "calendar", Command: "system", Actor: "api/user", Params: p})
	if err != nil {
		t.Fatal(err)
	}
	return value.(*WorldView)
}

func TestSystemExampleAndWeb(t *testing.T) {
	s, now := testWorld(t)
	if v := s.Views()[0].World; v.BornAt != 0 || !v.Due {
		t.Fatal(v)
	}
	for _, command := range []string{"system", "system-claim"} {
		for _, actor := range []string{"", "api/", "discord/x"} {
			if _, err := s.Execute(context.Background(), core.Request{Command: command, Actor: actor, Params: exampleSystem()}); err == nil {
				t.Fatal("unauthorized", actor, command)
			}
		}
	}
	w := recordWorld(t, s, exampleSystem())
	born := time.Date(2026, 12, 10, 9, 11, 14, 0, s.zone)
	if w.BornAt != born.Unix() || w.MeasuredAt != now.Unix() || w.Percent != 56 || w.Peak != 56 || w.Count != 1 || !w.Estimated || w.Rate == nil || math.Abs(*w.Rate-51.*86400/621512) > 1e-8 || w.Due || w.TypicalFrom != born.Add(14*24*time.Hour).Unix() || w.TypicalTo != born.Add(15*24*time.Hour).Unix() {
		t.Fatal(w)
	}
	for i, target := range w.Targets {
		if target.At != []int64{1797974873, 1797987060, 1798047992}[i] {
			t.Fatal("incorrect estimate with 5% initial darkness", target)
		}
	}
	if len(s.clocks) != 0 {
		t.Fatal("system changed a game clock")
	}
	if w = recordWorld(t, s, exampleSystem()); w.Count != 1 {
		t.Fatal("duplicate observation", w)
	}
	s2, err := Open(s.path, s.zone)
	if err != nil {
		t.Fatal(err)
	}
	s2.now = s.now
	views := s2.Views()
	if len(views) != 2 || views[0].World.Percent != 56 || views[1].World != nil || views[0].World.Chart != nil {
		t.Fatal("missing or duplicate global state")
	}
	val, err := s2.Execute(context.Background(), core.Request{Command: "list", Params: map[string]string{"domain": "imperium"}})
	if err != nil || val.(View).World.Percent != 56 {
		t.Fatal("world unavailable in Imperium", err)
	}
	mux := http.NewServeMux()
	s2.Register(mux)
	for path, wants := range map[string][]string{
		"/calendar":        {"56%", "10.12.2026, 09:11:14", "17.12.2026, 13:49:46", "Prognoza Ciemności", "94%", "95%", "100%", "24.12.2026", "25.12.2026", "Statystyki synchronizacji", "</html>"},
		"/calendar/status": {`"world":`, `"percent":56`, `"chart":[`, `"target`},
	} {
		r := httptest.NewRecorder()
		mux.ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		body := r.Body.String()
		for _, want := range wants {
			if r.Code != 200 || !strings.Contains(body, want) {
				t.Fatalf("%s: missing %s, len=%d", path, want, len(body))
			}
		}
	}
}

func TestSystemValidationAndDST(t *testing.T) {
	s, now := testWorld(t)
	for _, x := range [][2]string{{"darkness", "101"}, {"darkness", "-1"}, {"darkness", "5.2"}, {"uptime", "7 dni"}, {"uptime", ""}, {"uptime", "7 dni 4 godziny 38 minut 32 sekundy 0 sekund"}, {"born", "Cz, 31 XI 2026, 09:11:14"}, {"born", "Cz, 10 IIX 2026, 09:11:14"}, {"local_time", "Cz, 17 XII 2026, 24:49:46"}} {
		p := exampleSystem()
		p[x[0]] = x[1]
		if _, err := s.observeSystem(p); err == nil {
			t.Fatal(x)
		}
	}
	*now = now.Add(6 * time.Minute)
	if _, err := s.observeSystem(exampleSystem()); err == nil {
		t.Fatal("accepted replay")
	}
	if s.Views()[0].World.BornAt != 0 {
		t.Fatal("invalid input modified state")
	}
	for raw, want := range map[string]int64{"1 dzień 1 godzina 1 minuta 1 sekunda": 90061, "2 dni 3 godziny 5 minut": 183900, "1 sekunda": 1, "0 sekund": 0} {
		if n, ok := systemUptime(raw); !ok || n != want {
			t.Fatal(raw, n, ok)
		}
	}
	if len(systemStamp("Nd, 29 III 2026, 02:15:00", s.zone)) != 0 {
		t.Fatal("spring gap")
	}
	// 02:30 CEST -> 02:30 CET is one real hour.
	stamp := "Nd, 25 X 2026, 02:30:00"
	at := time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC).Unix()
	born, _, err := parseSystem(map[string]string{"born": stamp, "local_time": stamp, "uptime": "1 godzina", "darkness": "0"}, at)
	if err != nil || born != at-3600 {
		t.Fatal(born, err)
	}
}

func TestWorldRegressionAndProjection(t *testing.T) {
	const base = int64(1800000000)
	w := worldState{BornAt: base - 8*realDay, Points: []worldPoint{
		{At: base - 4*realDay, Percent: 0}, // outside the trend window
		{At: base - 12*3600, Percent: 52}, {At: base - 6*3600, Percent: 54}, {At: base, Percent: 56},
	}}
	v := w.view(base, false)
	if v.Rate == nil || math.Abs(*v.Rate-8) > 1e-8 || v.TrendCount != 3 || v.Span != 12*3600 {
		t.Fatal(v)
	}
	for i, target := range []int{94, 95, 100} {
		expected := base + int64(target-56)*realDay/8
		if got := v.Targets[i]; got.Percent != target || got.At != expected || w.view(base+300, false).Targets[i].At != expected {
			t.Fatal(got, expected)
		}
	}
	if old := w.view(base+6*3600+1, false); !old.Stale || old.Targets[0].At != 0 || old.Percent != 56 {
		t.Fatal("stale", old)
	}
	for _, test := range []struct {
		prev, latest int
		hours        int
	}{{60, 56, 6}, {56, 56, 6}} {
		w.Points = []worldPoint{{At: base - int64(test.hours*3600), Percent: test.prev}, {At: base, Percent: test.latest}}
		if got := w.view(base, false); got.Note == "" || got.Targets[0].At != 0 {
			t.Fatal(got)
		}
	}
	w.Points = []worldPoint{{At: base - 6*3600, Percent: 91}, {At: base, Percent: 94}}
	v = w.view(base+3*3600, false)
	if v.Targets[0].Label != "Osiągnięto w pomiarze" || v.Targets[1].Label != "Potrzebny nowy pomiar" || v.Targets[2].At == 0 {
		t.Fatal(v.Targets)
	}
}

func TestSystemNewCycleAndRollback(t *testing.T) {
	s, now := testWorld(t)
	first := recordWorld(t, s, exampleSystem())
	*now = now.Add(6 * time.Hour)
	p := exampleSystem()
	p["local_time"] = "Cz, 17 XII 2026, 19:49:46"
	p["uptime"] = "7 dni 10 godzin 38 minut 32 sekundy"
	p["darkness"] = "58"
	second := recordWorld(t, s, p)
	if second.Count != 2 || second.Rate == nil || *second.Rate != 8 {
		t.Fatal(second)
	}
	*now = now.Add(10 * time.Second)
	restart := map[string]string{"born": "Cz, 17 XII 2026, 19:49:52", "local_time": "Cz, 17 XII 2026, 19:49:56", "uptime": "4 sekundy", "darkness": "9"}
	w := recordWorld(t, s, restart)
	if w.Count != 1 || !w.Estimated || w.Peak != 9 || w.BornAt != now.Unix()-4 || w.UptimeSeconds != 4 {
		t.Fatal(w)
	}
	if late := recordWorld(t, s, p); late.BornAt != w.BornAt {
		t.Fatal("rolled back restart", late)
	}
	s2, err := Open(s.path, s.zone)
	if err != nil {
		t.Fatal(err)
	}
	s2.now = s.now
	cycles := s2.views(true, "ishtar")[0].World.History
	if len(cycles) != 1 || cycles[0].Peak != 58 || cycles[0].BornAt != first.BornAt || cycles[0].EndAt != w.BornAt || *cycles[0].Rate != 8 {
		t.Fatal(cycles)
	}
	*now = now.Add(time.Second)
	restart["local_time"] = "Cz, 17 XII 2026, 19:49:57"
	restart["uptime"] = "5 sekund"
	restart["darkness"] = "10"
	if got := recordWorld(t, s2, restart); got.Count != 1 || got.Percent != 10 {
		t.Fatal("quarter-hour deduplication", got)
	}
	// Fail the next write, including the same-bucket replacement.
	s2.path = filepath.Join(t.TempDir(), "file", "calendar")
	if err := os.WriteFile(filepath.Dir(s2.path), nil, 0600); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Second)
	restart["local_time"] = "Cz, 17 XII 2026, 19:49:58"
	restart["uptime"] = "6 sekund"
	restart["darkness"] = "11"
	if _, err := s2.observeSystem(restart); err == nil || s2.Views()[0].World.Percent != 10 {
		t.Fatal("state changed despite write failure", err)
	}
}

func TestSystemClaimShared(t *testing.T) {
	s, now := testWorld(t)
	var n atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			v, err := s.Execute(context.Background(), core.Request{Actor: fmt.Sprintf("api/%d", i), Command: "system-claim"})
			if err != nil {
				t.Error(err)
				return
			}
			if v.(map[string]bool)["granted"] {
				n.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatal(n.Load())
	}
	*now = now.Add(time.Minute)
	if !s.claimSystem()["granted"] {
		t.Fatal("abandoned lease never released")
	}
	recordWorld(t, s, exampleSystem())
	*now = now.Add(28 * time.Minute)
	if s.claimSystem()["granted"] {
		t.Fatal("too soon")
	}
	*now = now.Add(time.Minute)
	if !s.claimSystem()["granted"] {
		t.Fatal("missing next measurement")
	}
}
