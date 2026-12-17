package calendar

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// A week is shorter than either game year. Multiple occurrences of the same
// moon in that window are separate reminders, even at the same lead time.
const (
	maxLead        = 7 * 24 * 60
	maxLeads       = 12
	reminderWindow = 60 // real seconds, including instantaneous lunar events
)

var domains = []string{"ishtar", "imperium"}

var eventPolish = strings.NewReplacer(
	"Pelnia ksiezyca", "Pełnia księżyca", "Pelnia Mannslieb", "Pełnia Mannslieb",
	"Now Mannslieb", "Nów Mannslieb", "bezksiezycowa", "bezksiężycowa",
	"Blogoslawienstwo", "Błogosławieństwo", "Pierwszy Lyk", "Pierwszy Łyk",
	"Pierwszy dzien", "Pierwszy dzień",
)

// EventLabel is shared by the admin form, Discord agenda and notifications.
func EventLabel(name string) string { return eventPolish.Replace(name) }

func eventID(d, name string) string {
	// The calendar's canonical names are ASCII. Translations are presentation only.
	base, _, _ := strings.Cut(name, " (")
	return d + "." + strings.ReplaceAll(strings.ToLower(base), " ", "-")
}

func (s *Service) holidayCatalog(d string) map[string]string {
	names := make(map[string]string)
	for _, o := range s.annualOccurrences(d) {
		names[eventID(d, o.name)] = EventLabel(o.name)
	}
	if d == "imperium" {
		// Always configurable, including when there is no candidate in this year.
		names[eventID(d, forecastName)] = forecastName
	}
	return names
}

type holidayRules struct {
	Revision uint64           `json:"revision"`
	Here     bool             `json:"here"`
	Minutes  map[string][]int `json:"minutes"`
}

func (s *Service) loadHolidayRules() error {
	data, err := os.ReadFile(s.path + ".holidays.json")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var rules holidayRules
	if err = json.Unmarshal(data, &rules); err != nil {
		return fmt.Errorf("calendar holidays: %w", err)
	}
	if rules.Minutes == nil {
		return fmt.Errorf("missing calendar holiday settings")
	}
	for key, leads := range rules.Minutes {
		d, _, _ := strings.Cut(key, ".")
		if yearSeconds(d) == 0 || s.holidayCatalog(d)[key] == "" || len(leads) == 0 || len(leads) > maxLeads {
			return fmt.Errorf("invalid holiday rule %q", key)
		}
		seen := map[int]bool{}
		for _, n := range leads {
			if n < 0 || n > maxLead || seen[n] {
				return fmt.Errorf("invalid holiday lead %q", key)
			}
			seen[n] = true
		}
	}
	s.holidayRules = rules
	return nil
}

// Only non-secret runtime settings are visible in the admin panel.
type holidayDelivery struct {
	Channel              string
	QuietStart, QuietEnd int
}

func (s *Service) SetReminderDelivery(channel string, start, end int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.delivery = holidayDelivery{channel, start, end}
}

func usableClock(v View) bool {
	return !v.DateUncertain && (v.Status == "locked" || v.Status == "holdover" || v.Status == "approximate")
}

type HolidayReminder struct {
	ID, Domain, Name, Date string
	Start                  int64
	Minutes                int
	Approximate, Here      bool
}

func (h HolidayReminder) At() int64 { return h.Start - int64(h.Minutes)*60 }

func (h HolidayReminder) Deadline() int64 {
	if h.Minutes > 0 {
		return min(h.At()+reminderWindow, h.Start)
	}
	return h.Start + reminderWindow
}

// Positive leads are never replayed once the event has started. A short
// delivery window tolerates polling jitter and a failed Discord request.
func (h HolidayReminder) Due(now int64) bool {
	return now >= h.At() && now < h.Deadline()
}

// DueHolidays takes a fresh snapshot on each poll so edits and GMCP
// corrections take effect without recreating timers or restarting the bot.
func (s *Service) DueHolidays(t time.Time) []HolidayReminder {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.holidayRules.Minutes) == 0 {
		return nil
	}
	now := t.Unix()
	var due []HolidayReminder
	for _, d := range domains {
		v := s.clockView(d, now)
		if !usableClock(v) {
			continue
		}
		// At a zero-duration moon the next normal agenda poll already points to
		// next year. Project from one delivery window earlier to include its start.
		for _, event := range s.allEvents(d, mod(v.Phase-reminderWindow, v.Cycle), now-reminderWindow) {
			key := eventID(d, event.Name)
			for _, minutes := range s.holidayRules.Minutes[key] {
				h := HolidayReminder{Domain: d, Start: event.Start, Minutes: minutes, Here: s.holidayRules.Here, Approximate: v.Status == "approximate"}
				if !h.Due(now) {
					continue
				}
				// A solar-table edit or a clock correction can move the real timestamp.
				// Use the canonical in-game day for deduplication within this game year.
				day := mod(v.Phase+event.Start-now, v.Cycle)/daySeconds + 1
				h.ID = fmt.Sprintf("%s/%d/%d", key, day, minutes)
				h.Name, h.Date = EventLabel(event.Name), event.Date
				due = append(due, h)
			}
		}
	}
	sort.SliceStable(due, func(i, j int) bool { return due[i].Start < due[j].Start })
	return due
}
