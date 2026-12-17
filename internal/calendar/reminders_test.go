package calendar

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func holidayAnchor(at time.Time, domain string, phase int64) Anchor {
	return Anchor{Phase: mod(phase, yearSeconds(domain)), At: at.Unix(), Checked: at.Unix(), DateChecked: at.Unix(),
		Source: "gmcp", EdgeAt: at.Unix(), EdgeKind: "dawn"}
}

func testRuleForm(s *Service) url.Values {
	form := url.Values{"action": {"holidays"}, "revision": {strconv.FormatUint(s.holidayRules.Revision, 10)}}
	for _, d := range domains {
		for id := range s.holidayCatalog(d) {
			form.Set("more."+id, "")
		}
	}
	return form
}

func TestHolidaySettingsAtomicValidationAndRestart(t *testing.T) {
	s, _ := testWorld(t)
	initial := s.holidayForm()
	if initial.Count != 0 || initial.Total != 31 || initial.Here || initial.Channel != "" || len(initial.Groups[0].Rows) != 10 || len(initial.Groups[1].Rows) != 21 {
		t.Fatal("unexpected catalog or defaults")
	}
	form := testRuleForm(s)
	form.Set("here", "on")
	form.Add("lead.ishtar.saovine", "0")
	form.Add("lead.ishtar.saovine", "60")
	form.Set("more.ishtar.saovine", "90, 60, 90,10080")
	form.Set("more.imperium.pelnia-mannslieb", "5")
	form.Set("more.imperium.geheimnisnacht", "1")
	rules, status, err := s.saveHolidayRules(form)
	if err != nil || status != 200 || rules.Revision != 1 || !rules.Here || len(rules.Minutes) != 3 || !slices.Equal(rules.Minutes["ishtar.saovine"], []int{0, 60, 90, 10080}) {
		t.Fatal(rules, status, err)
	}
	if _, status, _ := s.saveHolidayRules(form); status != 409 {
		t.Fatal("stale edit", status)
	}
	for _, bad := range []string{"-1", "12.5", "3,,5", "no", "10h", "2, 10081", "0,1,2,3,4,5,6,7,8,9,10,11,12"} {
		f := testRuleForm(s)
		f.Set("more.ishtar.saovine", bad)
		if _, status, _ := s.saveHolidayRules(f); status != 400 {
			t.Fatalf("invalid %v status %v", bad, status)
		}
	}
	for _, unknown := range []string{"lead.imperium.saovine", "more.ishtar.xxx", "channel", "lead.unknown"} {
		f := testRuleForm(s)
		f.Set(unknown, "5")
		if _, status, _ := s.saveHolidayRules(f); status != 400 {
			t.Fatalf("unsupported %s", unknown)
		}
	}
	truncated := testRuleForm(s)
	truncated.Del("more.ishtar.saovine")
	if _, status, _ := s.saveHolidayRules(truncated); status != 400 {
		t.Fatal("partial form")
	}
	if s.holidayRules.Revision != 1 {
		t.Fatal("invalid update published")
	}
	restored, err := Open(s.path, s.zone)
	if err != nil {
		t.Fatal(err)
	}
	if restored.holidayForm().Count != 3 || !restored.holidayRules.Here || restored.holidayRules.Revision != 1 {
		t.Fatal("missing saved rules")
	}
	restored.path = filepath.Join(s.path+".holidays.json", "bad")
	if _, status, _ := restored.saveHolidayRules(testRuleForm(restored)); status != 500 || restored.holidayRules.Revision != 1 {
		t.Fatal("write error should preserve settings")
	}
	if _, status, err := s.saveHolidayRules(testRuleForm(s)); err != nil || status != 200 || s.holidayForm().Count != 0 {
		t.Fatal("clear", status, err)
	}
	if _, err := Open(s.path, s.zone); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.path+".holidays.json", []byte(`{"minutes":{"ishtar.saovine":[-10]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(s.path, s.zone); err == nil {
		t.Fatal("corrupt rules should fail closed")
	}
}

func TestHolidayPlanningEveryAnnualOccurrence(t *testing.T) {
	s, at := testWorld(t)
	for _, domain := range domains {
		for _, o := range s.annualOccurrences(domain) {
			id := eventID(domain, o.name)
			phase := int64(o.day-1)*daySeconds + int64(o.hour)*hourSeconds
			s.clocks = map[string]Anchor{domain: holidayAnchor(*at, domain, phase)}
			s.holidayRules = holidayRules{Minutes: map[string][]int{id: {0, 15, 1440}}}
			// Anchor at the earliest check, including the previous IG year.
			early := at.Add(-24*time.Hour - time.Minute)
			s.clocks[domain] = holidayAnchor(early, domain, phase+early.Unix()-at.Unix())
			for _, lead := range []int{1440, 15, 0} {
				target := at.Add(-time.Duration(lead) * time.Minute)
				for _, sec := range []int{-1, 0, 9, 59, 60} {
					due := s.DueHolidays(target.Add(time.Duration(sec) * time.Second))
					want := sec >= 0 && sec < 60
					found := false
					for _, n := range due {
						if n.Start == at.Unix() && n.Minutes == lead {
							if found || n.ID != fmt.Sprintf("%s/%d/%d", id, o.day, lead) || n.Domain != domain || n.Here || n.Name != EventLabel(o.name) || n.At() != target.Unix() {
								t.Fatalf("bad alarm %+v", n)
							}
							found = true
						}
					}
					if found != want {
						t.Fatalf("%s day=%d lead=%d sec=%d got %+v", id, o.day, lead, sec, due)
					}
				}
			}
		}
	}
}

func TestHolidayBeyondAgendaAndChangedDusk(t *testing.T) {
	s, at := testWorld(t)
	// Seven days of lead time: the selected event lies outside the eight-row agenda.
	phase := 359*daySeconds + 18*hourSeconds - maxLead*60
	s.clocks["ishtar"] = holidayAnchor(*at, "ishtar", phase)
	for _, e := range s.Views()[0].Events {
		if e.Name == "Saovine" {
			t.Fatal("test needs an event beyond the agenda")
		}
	}
	form := testRuleForm(s)
	form.Set("more.ishtar.saovine", strconv.Itoa(maxLead))
	if _, _, err := s.saveHolidayRules(form); err != nil {
		t.Fatal(err)
	}
	got := s.DueHolidays(*at)
	if len(got) != 1 || got[0].Date != "45 Velen 18:00" || got[0].Minutes != maxLead {
		t.Fatal(got)
	}
	s.table["ishtar"][360] = record{Dark: boundary{Pin: 20}}
	if due := s.DueHolidays(*at); len(due) != 0 {
		t.Fatal("stale solar prediction", due)
	}
	changed := s.DueHolidays(at.Add(120 * time.Second))
	if len(changed) != 1 || changed[0].ID != got[0].ID || changed[0].Start != got[0].Start+120 || changed[0].Date != "45 Velen 19:00" {
		t.Fatal(changed)
	}
	if _, _, err := s.saveHolidayRules(testRuleForm(s)); err != nil {
		t.Fatal(err)
	}
	if len(s.DueHolidays(at.Add(120*time.Second))) != 0 {
		t.Fatal("calendar still enabled after save")
	}
}

func TestHolidayClockPolicyAndLunarCycles(t *testing.T) {
	s, at := testWorld(t)
	id := "ishtar.pelnia-ksiezyca"
	s.holidayRules = holidayRules{Minutes: map[string][]int{id: {0, 1152}}} // 24 IG days = 1152 min
	if len(s.DueHolidays(*at)) != 0 {
		t.Fatal("no anchor")
	}
	a := holidayAnchor(*at, "ishtar", 0)
	s.clocks["ishtar"] = a
	due := s.DueHolidays(*at)
	if len(due) != 2 || due[0].ID == due[1].ID || due[0].Minutes != 0 || due[1].Minutes != 1152 {
		t.Fatal("distinct full moons with simultaneous leads", due)
	}
	next := s.DueHolidays(at.Add(1152 * time.Minute))
	if len(next) != 2 || next[0].ID == due[0].ID || next[0].Approximate {
		t.Fatal("holdover", next)
	}
	a.Source = "czas"
	a.EdgeAt = 0
	a.EdgeKind = ""
	s.clocks["ishtar"] = a
	if approx := s.DueHolidays(*at); len(approx) != 2 || !approx[0].Approximate {
		t.Fatal("fresh approximate", approx)
	}
	if len(s.DueHolidays(at.Add(1152*time.Minute))) != 0 {
		t.Fatal("stale clock")
	}
	a.DateUncertain = true
	s.clocks["ishtar"] = a
	if len(s.DueHolidays(*at)) != 0 {
		t.Fatal("uncertain date")
	}
	a.DateUncertain = false
	a.ResetAt = at.Unix()
	s.clocks["ishtar"] = a
	if len(s.DueHolidays(*at)) != 0 {
		t.Fatal("desync")
	}
}

func TestHolidayForecastSharesCalendarWindow(t *testing.T) {
	s, at := testWorld(t)
	when := time.Date(2026, 12, 17, 21, 25, 0, 0, s.zone)
	*at = when
	day, _ := dayOf("imperium", "Nachgeheim", 1)
	_, dark := s.hours("imperium", day+1)
	s.clocks["imperium"] = holidayAnchor(*at, "imperium", int64(day)*daySeconds+int64(dark)*hourSeconds)
	s.holidayRules = holidayRules{Minutes: map[string][]int{"imperium.geheimnisnacht": {0}}}
	due := s.DueHolidays(at.Add(5 * time.Second))
	if len(due) != 1 || !strings.Contains(due[0].Name, "prognoza") || due[0].Start != at.Unix() {
		t.Fatal(due)
	}
}
