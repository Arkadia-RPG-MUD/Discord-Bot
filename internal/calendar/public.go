package calendar

import (
	"time"

	"arkadia-bot/internal/ui"
)

// PublicStatus contains only the shared information displayed above the menu.
// Both domains and the age of the world use the same server instant.
func (s *Service) PublicStatus() ui.WorldStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	status := ui.WorldStatus{NowMS: now.UnixMilli()}
	for i, region := range []struct{ domain, name string }{{"ishtar", "Ishtar"}, {"imperium", "Imperium"}} {
		d := region.domain
		v := s.clockView(d, now.Unix())
		c := ui.RegionClock{Name: region.name}
		if v.Checked != 0 {
			c.Hour = v.Hour
			c.Date = v.Date
			c.DaySecond = v.Phase % daySeconds
			c.Tomorrow = dateLabel(d, int((v.Phase+daySeconds)%v.Cycle/daySeconds)+1)
			c.Approx = v.DateUncertain || (v.Status != "locked" && v.Status != "holdover")
		}
		status.Clocks[i] = c
	}
	w := s.world.view(now.Unix(), false)
	if w.BornAt == 0 {
		status.Window = "Brak pomiaru"
		return status
	}
	status.BornAt = w.BornAt
	status.Restart = worldDate(s.zone, w.BornAt)
	status.Darkness = w.Percent
	status.Reading = time.Unix(w.MeasuredAt, 0).In(s.zone).Format("02.01, 15:04")
	status.Stale = w.Stale
	status.Window, status.Basis = w.apocalypse(now.Unix(), s.zone)
	return status
}

func (w *WorldView) apocalypse(now int64, zone *time.Location) (string, string) {
	if w.Stale {
		return "Brak świeżego pomiaru", "Prognoza wstrzymana"
	}
	if w.Percent >= 94 {
		return "Próg osiągnięty", "Ciemność osiągnęła co najmniej 94%"
	}
	from, to := w.Targets[0], w.Targets[1]
	if from.At > 0 && to.At > 0 {
		start, end := time.Unix(from.At, 0).In(zone), time.Unix(to.At, 0).In(zone)
		layout := "02.01 15:04"
		if start.YearDay() == end.YearDay() && start.Year() == end.Year() {
			layout = "15:04"
		}
		basis := "94–95% · trend z pomiarów"
		if w.Estimated {
			basis = "94–95% · szacunek od odrodzenia"
		}
		return start.Format("02.01 15:04") + "–" + end.Format(layout), basis
	}
	if from.Expired || to.Expired {
		return "Potrzebny nowy pomiar", "Brak aktualnej prognozy"
	}
	if from.At > 0 {
		return "94% ok. " + time.Unix(from.At, 0).In(zone).Format("02.01 15:04"), "Szacunek dla pierwszego progu"
	}
	if now >= w.TypicalTo {
		return "Brak prognozy", "Minęło 15 dni od odrodzenia"
	}
	a, b := time.Unix(w.TypicalFrom, 0).In(zone), time.Unix(w.TypicalTo, 0).In(zone)
	return a.Format("02.01") + "–" + b.Format("02.01"), "Zwykle 14–15 dni od odrodzenia"
}
