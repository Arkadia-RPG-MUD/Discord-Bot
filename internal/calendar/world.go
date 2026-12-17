package calendar

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/ui"
)

const (
	realDay        = 86400
	sampleBucket   = 15 * 60
	sampleInterval = 30 * 60
	minTrendSpan   = 6 * 3600
	trendWindow    = 3 * realDay
	maxWorldPoints = 60 * realDay / sampleBucket
	maxWorldCycles = 24
)

type worldPoint struct {
	At      int64 `json:"at"`
	Percent int   `json:"percent"`
}

type WorldCycle struct {
	BornAt int64    `json:"born_at"`
	EndAt  int64    `json:"end_at"`
	LastAt int64    `json:"last_at"`
	Peak   int      `json:"peak"`
	Count  int      `json:"count"`
	Rate   *float64 `json:"rate,omitempty"`
}

type worldState struct {
	Initial *float64     `json:"initial_percent,omitempty"`
	BornAt  int64        `json:"born_at"`
	Peak    int          `json:"peak"`
	Points  []worldPoint `json:"points"`
	History []WorldCycle `json:"history,omitempty"`
}

func (w worldState) initialPercent() float64 {
	if w.Initial == nil {
		return 5
	}
	return *w.Initial
}

func (s *Service) setInitialPercent(percent float64) error {
	if math.IsNaN(percent) || percent < 0 || percent > 100 {
		return fmt.Errorf("invalid initial darkness")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.world
	next.Initial = &percent
	if err := accounts.AtomicJSON(s.path+".world.json", next); err != nil {
		return err
	}
	s.world = next
	return nil
}

type WorldTarget struct {
	Expired bool   `json:"-"`
	Percent int    `json:"percent"`
	At      int64  `json:"at,omitempty"`
	Label   string `json:"label"`
}

type WorldView struct {
	// Derived at read time. The observation file only stores the restart and samples.
	UptimeSeconds int64         `json:"-"`
	Estimated     bool          `json:"estimated,omitempty"`
	BornAt        int64         `json:"born_at"`
	MeasuredAt    int64         `json:"measured_at"`
	Percent       int           `json:"percent"`
	Peak          int           `json:"peak"`
	Count         int           `json:"count"`
	TrendCount    int           `json:"trend_count"`
	Span          int64         `json:"span"`
	Rate          *float64      `json:"rate,omitempty"`
	Note          string        `json:"note"`
	Stale         bool          `json:"stale"`
	TypicalFrom   int64         `json:"typical_from"`
	TypicalTo     int64         `json:"typical_to"`
	Targets       []WorldTarget `json:"targets"`
	Due           bool          `json:"due"`
	// Only the browser needs the detailed series.
	Chart   []worldPoint `json:"chart,omitempty"`
	History []WorldCycle `json:"history,omitempty"`
}

func (s *Service) loadWorld() error {
	b, err := os.ReadFile(s.path + ".world.json")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var w worldState
	if err = json.Unmarshal(b, &w); err != nil {
		return fmt.Errorf("calendar world: %w", err)
	}
	if w.initialPercent() < 0 || w.initialPercent() > 100 {
		return fmt.Errorf("invalid initial darkness")
	}
	if w.Initial != nil && w.BornAt == 0 && len(w.Points) == 0 && len(w.History) == 0 && w.Peak == 0 {
		s.world = w // Settings saved before the very first reading.
		return nil
	}
	if w.BornAt <= 0 || len(w.Points) == 0 || len(w.Points) > maxWorldPoints || w.Peak > 100 || len(w.History) > maxWorldCycles {
		return fmt.Errorf("invalid calendar world state")
	}
	prev := w.BornAt - 1
	for _, p := range w.Points {
		if p.At <= prev || p.Percent < 0 || p.Percent > w.Peak {
			return fmt.Errorf("invalid calendar world sample")
		}
		prev = p.At
	}
	s.world = w
	return nil
}

func (w worldState) due(now int64) bool {
	return len(w.Points) == 0 || now-w.Points[len(w.Points)-1].At >= sampleInterval
}

// A lease prevents a logged-in group from sending 'system' simultaneously.
// A disconnected claimant cannot prevent the next poll from trying again.
func (s *Service) claimSystem() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().Unix()
	ok := now >= s.worldClaimUntil && s.world.due(now)
	if ok {
		s.worldClaimUntil = now + 60
	}
	return map[string]bool{"granted": ok}
}

func (s *Service) observeSystem(params map[string]string) (*WorldView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().Unix()
	born, point, err := parseSystem(params, now)
	if err != nil {
		return nil, err
	}
	next := s.world
	if len(next.Points) > 0 {
		last := next.Points[len(next.Points)-1]
		if born < next.BornAt || point.At <= last.At || born != next.BornAt && born < last.At {
			return next.view(now, false), nil // duplicate, out-of-order or overlapping cycle
		}
		if born > next.BornAt {
			cycle := WorldCycle{BornAt: next.BornAt, EndAt: born, LastAt: last.At, Count: len(next.Points), Peak: next.Peak, Rate: worldRate(next.Points)}
			history := append([]WorldCycle{cycle}, next.History...)
			next = worldState{Initial: next.Initial, History: history[:min(len(history), maxWorldCycles)]}
		}
	}
	next.BornAt = born
	next.Peak = max(next.Peak, point.Percent)
	// Retain the latest sample per quarter hour, regardless of player count.
	// Use a private slice until the atomic file replacement succeeds.
	points := next.Points
	if n := len(points); n > 0 && points[n-1].At/sampleBucket == point.At/sampleBucket {
		points = points[:n-1]
	}
	if len(points) >= maxWorldPoints {
		points = points[1:]
	}
	next.Points = make([]worldPoint, len(points)+1)
	copy(next.Points, points)
	next.Points[len(points)] = point
	if err := accounts.AtomicJSON(s.path+".world.json", next); err != nil {
		return nil, fmt.Errorf("Nie mozna zapisac pomiaru Ciemnosci.")
	}
	s.world = next
	return next.view(now, false), nil
}

// Least squares in percentage points per real day. The initial memory use
// at boot is unknown, so there is no artificial (boot, 0%) observation.
func worldRate(points []worldPoint) *float64 {
	if len(points) < 2 || points[len(points)-1].At-points[0].At < minTrendSpan {
		return nil
	}
	var sx, sy, sxx, sxy float64
	for _, p := range points {
		x, y := float64(p.At-points[0].At)/realDay, float64(p.Percent)
		sx += x
		sy += y
		sxx += x * x
		sxy += x * y
	}
	n := float64(len(points))
	rate := (n*sxy - sx*sy) / (n*sxx - sx*sx)
	if math.Abs(rate) < 0.005 {
		rate = 0
	}
	return &rate
}

func (w worldState) view(now int64, details bool) *WorldView {
	v := &WorldView{Due: w.due(now), Note: "Brak pomiarów. Wpisz system w Mudlecie."}
	if len(w.Points) == 0 {
		v.Targets = []WorldTarget{{Percent: 94}, {Percent: 95}, {Percent: 100}}
		return v
	}
	last := w.Points[len(w.Points)-1]
	v.BornAt, v.MeasuredAt, v.Percent = w.BornAt, last.At, last.Percent
	v.UptimeSeconds = max(0, now-w.BornAt)
	v.TypicalFrom, v.TypicalTo = w.BornAt+14*realDay, w.BornAt+15*realDay
	v.Count, v.Peak = len(w.Points), w.Peak
	recent := w.Points
	for recent[0].At < last.At-trendWindow {
		recent = recent[1:]
	}
	v.Span, v.TrendCount = last.At-recent[0].At, len(recent)
	v.Rate = worldRate(recent)
	v.Stale = now-last.At > 6*3600
	// The percentage describes the instant of the reading, not the current
	// page view. Keep this estimate out of the samples and archived statistics.
	growth := float64(last.Percent) - w.initialPercent()
	if age := last.At - w.BornAt; v.Rate == nil && age > 0 && growth > 0 && !v.Stale {
		rate := growth * realDay / float64(age)
		v.Rate, v.Estimated = &rate, true
	}
	project := false
	switch {
	case v.Stale:
		v.Note = "Pomiar starszy niż 6 h. Wpisz system w Mudlecie."
	case last.Percent == 100:
		v.Note = "Ciemność opanowała cały świat."
	case v.Rate == nil:
		v.Note = "Brak danych do obliczenia tempa wzrostu Ciemności."
	case v.Estimated:
		initial := strings.Replace(fmt.Sprint(w.initialPercent()), ".", ",", 1)
		v.Note = "Wstępny szacunek od odrodzenia. Przyjęto " + initial + "% Ciemności na początku cyklu."
		project = true
	case *v.Rate <= 0 || last.Percent <= recent[0].Percent:
		v.Note = "Brak wyraźnego wzrostu. Prognoza wstrzymana."
	default:
		v.Note = ""
		project = true
	}
	for _, percent := range []int{94, 95, 100} {
		t := WorldTarget{Percent: percent, Label: "Brak prognozy"}
		switch {
		case percent <= last.Percent:
			t.Label = "Osiągnięto w pomiarze"
		case project:
			// Anchor to the actual reading, never to the time the page was viewed.
			eta := last.At + int64(math.Round(float64(percent-last.Percent)*realDay / *v.Rate))
			switch {
			case eta <= now:
				t.Expired = true
				t.Label = "Potrzebny nowy pomiar"
			case eta-last.At > 60*realDay:
				t.Label = "Ponad 60 dni"
			default:
				t.At = eta
				t.Label = ""
			}
		}
		v.Targets = append(v.Targets, t)
	}
	if details {
		v.History = w.History
		// Bound the poll response while preserving first and last observations.
		step := max(1, (len(w.Points)+119)/120)
		for i := 0; i < len(w.Points)-1; i += step {
			v.Chart = append(v.Chart, w.Points[i])
		}
		v.Chart = append(v.Chart, last)
	}
	return v
}

func (v WorldView) RateLabel() string {
	if v.Rate == nil {
		return "—"
	}
	return strings.Replace(fmt.Sprintf("%+.2f pkt proc./dobę", *v.Rate), ".", ",", 1)
}

func (v WorldView) Uptime() string {
	if v.BornAt == 0 {
		return "—"
	}
	return ui.Elapsed(v.UptimeSeconds)
}
