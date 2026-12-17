package calendar

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/ui"
)

//go:embed holidays.html
var holidayHTML string

//go:embed holidays.js
var holidayJS []byte

var holidayPage = template.Must(template.New("holidays").Parse(holidayHTML))

func holidayScript(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "GET required", 405)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == "GET" {
		_, _ = w.Write(holidayJS)
	}
}

type leadOption struct {
	Minutes  int
	Label    string
	Selected bool
}

var presets = []leadOption{{1440, "24 h", false}, {360, "6 h", false}, {60, "1 h", false}, {30, "30 min", false}, {15, "15 min", false}, {0, "Start", false}}

type holidayRow struct {
	ID, Name, Local, Date, Starts, Other string
	Next                                 int64
	Enabled                              bool
	Options                              []leadOption
}
type holidayGroup struct {
	Domain, Name, Status string
	Ready                bool
	Rows                 []holidayRow
}
type holidayForm struct {
	Menu                       template.HTML
	CSRF, Channel, Quiet, Zone string
	Revision                   uint64
	Here, Saved                bool
	Now                        int64
	QuietStart, QuietEnd       int
	Groups                     []holidayGroup
	Count, Total               int
}

func (s *Service) holidayForm() holidayForm {
	s.mu.Lock()
	defer s.mu.Unlock()
	plan, delivery := s.holidayRules, s.delivery
	data := holidayForm{Revision: plan.Revision, Here: plan.Here, Now: s.now().Unix(), Zone: s.zone.String(),
		Channel: delivery.Channel, QuietStart: delivery.QuietStart, QuietEnd: delivery.QuietEnd, Count: len(plan.Minutes)}
	if a, b := delivery.QuietStart, delivery.QuietEnd; a != b {
		data.Quiet = fmt.Sprintf("%02d:%02d–%02d:%02d", a/60, a%60, b/60, b%60)
	}
	for _, d := range domains {
		v := s.clockView(d, data.Now)
		group := holidayGroup{Domain: d, Name: "Ishtar", Ready: usableClock(v), Status: StatusLabel(v.Status)}
		if d == "imperium" {
			group.Name = "Imperium"
		}
		next := map[string][]Event{}
		if group.Ready {
			for _, e := range s.allEvents(d, v.Phase, data.Now) {
				if e.Start < data.Now {
					// Active fixed dates recur next year. Never extrapolate the special forecast.
					if e.Name == forecastName {
						continue
					}
					e.Start += v.Cycle
				}
				id := eventID(d, e.Name)
				next[id] = append(next[id], e)
			}
		}
		for id, label := range s.holidayCatalog(d) {
			row := holidayRow{ID: id, Name: label, Enabled: len(plan.Minutes[id]) > 0, Options: append([]leadOption(nil), presets...)}
			var starts, other []string
			for _, e := range next[id] {
				if row.Next == 0 || e.Start < row.Next {
					row.Next = e.Start
					row.Date = e.Date
				}
				starts = append(starts, strconv.FormatInt(e.Start, 10))
			}
			if row.Next != 0 {
				row.Local = time.Unix(row.Next, 0).In(s.zone).Format("02.01 15:04")
				row.Starts = strings.Join(starts, " ")
			}
			for _, lead := range plan.Minutes[id] {
				matched := false
				for i, option := range row.Options {
					if lead == option.Minutes {
						row.Options[i].Selected = true
						matched = true
						break
					}
				}
				if !matched {
					other = append(other, strconv.Itoa(lead))
				}
			}
			row.Other = strings.Join(other, ", ")
			group.Rows = append(group.Rows, row)
		}
		sort.Slice(group.Rows, func(i, j int) bool {
			a, b := group.Rows[i], group.Rows[j]
			if a.Next == b.Next {
				return a.Name < b.Name
			}
			return b.Next == 0 || a.Next != 0 && a.Next < b.Next
		})
		data.Total += len(group.Rows)
		data.Groups = append(data.Groups, group)
	}
	return data
}

// One complete revision covers both domains, including rows hidden by filters.
// Reject a truncated or outdated form instead of silently clearing other rules.
func (s *Service) parseHolidayForm(form url.Values) (holidayRules, error) {
	var p holidayRules
	rev, err := strconv.ParseUint(form.Get("revision"), 10, 64)
	if err != nil || len(form["revision"]) != 1 || form.Get("action") != "holidays" || len(form["action"]) != 1 ||
		len(form["here"]) > 1 || (form.Has("here") && form.Get("here") != "on") {
		return p, fmt.Errorf("Nieprawidłowy formularz przypomnień.")
	}
	p.Revision = rev
	p.Here = form.Has("here")
	p.Minutes = map[string][]int{}
	allowed := map[string]bool{"action": true, "csrf": true, "revision": true, "here": true}
	for _, d := range domains {
		for id, label := range s.holidayCatalog(d) {
			lead, more := "lead."+id, "more."+id
			allowed[lead], allowed[more] = true, true
			if len(form[more]) != 1 {
				return p, fmt.Errorf("Niepełny formularz. Odśwież stronę.")
			}
			values := append([]string(nil), form[lead]...)
			if extra := strings.TrimSpace(form.Get(more)); extra != "" {
				values = append(values, strings.Split(extra, ",")...)
			}
			seen := map[int]bool{}
			for _, v := range values {
				v = strings.TrimSpace(v)
				n, err := strconv.Atoi(v)
				if err != nil || len(v) > 5 || strings.Trim(v, "0123456789") != "" || n < 0 || n > maxLead {
					return p, fmt.Errorf("%s — podaj minuty od 0 do %d, oddzielone przecinkami.", label, maxLead)
				}
				if !seen[n] {
					seen[n] = true
					p.Minutes[id] = append(p.Minutes[id], n)
				}
			}
			if len(seen) > maxLeads {
				return p, fmt.Errorf("%s — wybierz najwyżej %d terminów.", label, maxLeads)
			}
			sort.Ints(p.Minutes[id])
		}
	}
	for k := range form {
		if !allowed[k] {
			return p, fmt.Errorf("Nieznane święto lub pole formularza.")
		}
	}
	return p, nil
}

func (s *Service) saveHolidayRules(form url.Values) (holidayRules, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.parseHolidayForm(form)
	if err != nil {
		return p, 400, err
	}
	if p.Revision != s.holidayRules.Revision {
		return p, 409, fmt.Errorf("Ustawienia zmieniły się w innej sesji. Odśwież stronę przed zapisem.")
	}
	p.Revision++
	if err := accounts.AtomicJSON(s.path+".holidays.json", p); err != nil {
		log.Printf("calendar holiday settings: %v", err)
		return p, 500, fmt.Errorf("Nie udało się zapisać ustawień przypomnień.")
	}
	s.holidayRules = p
	return p, 200, nil
}

// Called by the admin-only calendar route after the session and CSRF checks.
func (s *Service) holidayAdmin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", ui.Policy)
	switch r.Method {
	case "GET":
		data := s.holidayForm()
		data.Menu = ui.Menu(r)
		data.CSRF = accounts.CSRF(r)
		data.Saved = r.URL.Query().Get("saved") == "1"
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := holidayPage.Execute(w, data); err != nil {
			log.Printf("calendar holiday page: %v", err)
		}
	case "POST":
		p, status, err := s.saveHolidayRules(r.PostForm)
		if err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		if r.Header.Get("X-Arkadia-Live") == "1" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(p)
			return
		}
		http.Redirect(w, r, "/admin/calendar?tab=holidays&saved=1", 303)
	default:
		http.Error(w, "GET lub POST", 405)
	}
}
