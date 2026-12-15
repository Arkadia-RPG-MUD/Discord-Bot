// Package mobs stores shared spawn locations and server-managed detection rules.
package mobs

import (
	"arkadia-bot/internal/accounts"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

type Rule struct {
	Mode    string `json:"mode"`
	Pattern string `json:"pattern"`
	Kind    string `json:"kind"`
}
type Location struct {
	Kind        string `json:"kind"`
	RoomID      int    `json:"room_id"`
	Description string `json:"description"`
	Region      string `json:"region"`
}
type State struct {
	Revision  uint64     `json:"revision"`
	Rules     []Rule     `json:"rules"`
	Locations []Location `json:"locations"`
}
type Service struct {
	mu    sync.Mutex
	path  string
	state State
}

func norm(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func words(s string) []string {
	return strings.FieldsFunc(norm(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
func Match(rules []Rule, desc string) string {
	n := norm(desc)
	for _, r := range rules {
		if r.Mode == "exact" && r.Pattern == n {
			return r.Kind
		}
	}
	for _, w := range words(n) {
		for _, r := range rules {
			if r.Mode == "word" && r.Pattern == w {
				return r.Kind
			}
		}
	}
	return ""
}
func defaults() State {
	r := []Rule{}
	for _, w := range strings.Fields("wiwerna oszluzg mantikora kargulena widlogon endriaga skolopendromorf klabart gryf wipper monolit tarwik") {
		r = append(r, Rule{"word", w, w})
	}
	r = append(r, Rule{"exact", "zawadiacki nieogolony mezczyzna", "mezczyzna"})
	return State{1, r, []Location{}}
}
func Open(path string) (*Service, error) {
	s := &Service{path: path, state: defaults()}
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return s, accounts.AtomicJSON(path, s.state)
	}
	if e != nil {
		return nil, e
	}
	if e = json.Unmarshal(b, &s.state); e != nil {
		return nil, e
	}
	if s.state.Revision == 0 {
		return nil, errors.New("invalid mobs revision")
	}
	return s, nil
}
func (s *Service) snapshot() State { s.mu.Lock(); defer s.mu.Unlock(); return s.state }
func (s *Service) save(n State) error {
	if e := accounts.AtomicJSON(s.path, n); e != nil {
		return e
	}
	s.state = n
	return nil
}
func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("/api/v1/mob/state", s.api)
	m.HandleFunc("/api/v1/mob/observe", s.api)
	m.HandleFunc("/mobs", s.web)
	m.HandleFunc("/admin/mobs", s.web)
}
func out(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
func validText(v string, n int) bool {
	return len(v) <= n && strings.IndexFunc(v, unicode.IsControl) < 0
}
func validRoom(i int) bool { return i > 0 && i <= 2147483647 }
func (s *Service) api(w http.ResponseWriter, r *http.Request) {
	u, ok := accounts.Principal(r)
	if !ok || !u.Can("mob") {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == "/api/v1/mob/state" {
		if r.Method != "GET" {
			http.Error(w, "GET required", 405)
			return
		}
		state := s.snapshot()
		offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
		if r.URL.Query().Get("offset") == "" {
			offset = 0
			err = nil
		}
		if err != nil || offset < 0 {
			http.Error(w, "invalid offset", 400)
			return
		}
		section := r.URL.Query().Get("section")
		if section == "" {
			section = "rules"
		}
		var items []any
		switch section {
		case "rules":
			for _, x := range state.Rules {
				items = append(items, x)
			}
		case "locations":
			for _, x := range state.Locations {
				items = append(items, x)
			}
		default:
			http.Error(w, "invalid section", 400)
			return
		}
		if offset > len(items) {
			http.Error(w, "refresh configuration", 409)
			return
		}
		result := []any{}
		size := 0
		for i := offset; i < len(items) && len(result) < 50; i++ {
			b, _ := json.Marshal(items[i])
			if size+len(b) > 7000 && len(result) > 0 {
				break
			}
			size += len(b) + 1
			result = append(result, items[i])
		}
		next := offset + len(result)
		if next >= len(items) {
			next = -1
		}
		out(w, map[string]any{"revision": state.Revision, "items": result, "next": next})
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	var q struct {
		Revision     uint64   `json:"revision"`
		RoomID       int      `json:"room_id"`
		Region       string   `json:"region"`
		Descriptions []string `json:"descriptions"`
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF || !validRoom(q.RoomID) || !validText(q.Region, 150) || len(q.Descriptions) == 0 || len(q.Descriptions) > 50 {
		http.Error(w, "invalid observation", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.Revision != s.state.Revision {
		http.Error(w, "refresh configuration", 409)
		return
	}
	n := s.state
	n.Locations = append([]Location{}, n.Locations...)
	added := []Location{}
	for _, desc := range q.Descriptions {
		if !validText(desc, 300) {
			http.Error(w, "invalid description", 400)
			return
		}
		kind := Match(n.Rules, desc)
		if kind == "" {
			continue
		}
		found := false
		for _, l := range n.Locations {
			if l.Kind == kind && l.RoomID == q.RoomID {
				found = true
				break
			}
		}
		if !found {
			if len(n.Locations) >= 50000 {
				http.Error(w, "location limit", 400)
				return
			}
			l := Location{kind, q.RoomID, strings.TrimSpace(desc), strings.TrimSpace(q.Region)}
			n.Locations = append(n.Locations, l)
			added = append(added, l)
		}
	}
	if len(added) > 0 {
		if s.save(n) != nil {
			http.Error(w, "save failed", 500)
			return
		}
	}
	out(w, map[string]any{"added": len(added), "added_locations": added})
}
func (s *Service) change(r *http.Request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.state
	n.Rules = append([]Rule{}, n.Rules...)
	n.Locations = append([]Location{}, n.Locations...)
	rev, _ := strconv.ParseUint(r.Form.Get("revision"), 10, 64)
	if rev != n.Revision {
		return errors.New("Dane zmienione, odswiez formularz")
	}
	switch r.Form.Get("action") {
	case "rule":
		mode := r.Form.Get("mode")
		pattern := norm(r.Form.Get("pattern"))
		kind := norm(r.Form.Get("kind"))
		if pattern == "" || kind == "" || !validText(pattern, 300) || !validText(kind, 80) || (mode != "word" && mode != "exact") || (mode == "word" && (len(words(pattern)) != 1 || words(pattern)[0] != pattern)) {
			return errors.New("Nieprawidlowa regula")
		}
		found := false
		for i, x := range n.Rules {
			if x.Mode == mode && x.Pattern == pattern {
				n.Rules[i] = Rule{mode, pattern, kind}
				found = true
			}
		}
		if !found {
			if len(n.Rules) >= 500 {
				return errors.New("Limit regul")
			}
			n.Rules = append(n.Rules, Rule{mode, pattern, kind})
		}
	case "rule_delete":
		i, err := strconv.Atoi(r.Form.Get("index"))
		if err != nil || i < 0 || i >= len(n.Rules) {
			return errors.New("Brak reguly")
		}
		n.Rules = append(n.Rules[:i], n.Rules[i+1:]...)
	case "delete":
		id, _ := strconv.Atoi(r.Form.Get("room"))
		kind := r.Form.Get("kind")
		keep := []Location{}
		for _, l := range n.Locations {
			if l.RoomID != id || l.Kind != kind {
				keep = append(keep, l)
			}
		}
		n.Locations = keep
	case "clear":
		if r.Form.Get("confirm") != "CLEAR" {
			return errors.New("Wpisz CLEAR")
		}
		n.Locations = []Location{}
	case "add":
		id, _ := strconv.Atoi(r.Form.Get("room"))
		kind := norm(r.Form.Get("kind"))
		desc := strings.TrimSpace(r.Form.Get("desc"))
		region := strings.TrimSpace(r.Form.Get("region"))
		if !validRoom(id) || kind == "" || !validText(kind, 80) || !validText(desc, 300) || !validText(region, 150) || len(n.Locations) >= 50000 {
			return errors.New("Nieprawidlowe dane")
		}
		found := false
		for i, l := range n.Locations {
			if l.Kind == kind && l.RoomID == id {
				n.Locations[i] = Location{kind, id, desc, region}
				found = true
			}
		}
		if !found {
			n.Locations = append(n.Locations, Location{kind, id, desc, region})
		}
	default:
		return errors.New("Nieznana akcja")
	}
	n.Revision++
	return s.save(n)
}
func (s *Service) web(w http.ResponseWriter, r *http.Request) {
	u, ok := accounts.Principal(r)
	admin := ok && u.Admin && r.URL.Path == "/admin/mobs"
	if !ok || !u.Can("mob") || r.URL.Path == "/admin/mobs" && !admin {
		http.NotFound(w, r)
		return
	}
	if r.Method == "POST" {
		if !admin {
			http.NotFound(w, r)
			return
		}
		if e := s.change(r); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		http.Redirect(w, r, "/admin/mobs", 303)
		return
	}
	if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	n := s.snapshot()
	filter := norm(r.URL.Query().Get("q"))
	rows := []Location{}
	for _, l := range n.Locations {
		if filter == "" || strings.Contains(norm(l.Kind+" "+l.Description+" "+l.Region), filter) {
			rows = append(rows, l)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Kind != rows[j].Kind {
			return rows[i].Kind < rows[j].Kind
		}
		return rows[i].RoomID < rows[j].RoomID
	})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	_ = template.Must(template.New("mob").Parse(page)).Execute(w, struct {
		Admin, CanAdmin bool
		CSRF, Filter    string
		State           State
		Rows            []Location
	}{admin, u.Admin, accounts.CSRF(r), filter, n, rows})
}

const page = `<!doctype html><html lang="pl"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Mob Tracker</title><style>:root{color-scheme:dark}body{background:#11151c;color:#e9edf4;font:15px system-ui;margin:0}main{max-width:1200px;margin:auto;padding:24px}a{color:#e6b95d}section{background:#1b222d;padding:18px;border-radius:12px;margin:12px 0}input,button,select{background:#11151c;color:#fff;padding:8px;margin:3px;border:1px solid #435065;border-radius:5px}table{width:100%;border-collapse:collapse;text-align:left}td,th{padding:9px;border-bottom:1px solid #313c4b}</style><main><h1>Mob Tracker</h1><a href="/">Menu główne</a>{{if .CanAdmin}} · <a href="/admin/mobs">Zarządzaj</a>{{end}}<p>Znane lokacje, nie gwarancja obecności. Ostatnie wizyty pozostają w Mudlecie.</p>{{if .Admin}}<section><h2>Reguły wykrywania</h2><form method="post"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="revision" value="{{.State.Revision}}"><input type="hidden" name="action" value="rule"><select name="mode"><option value="word">Całe słowo</option><option value="exact">Pełny opis</option></select><input name="pattern" required placeholder="Wzorzec"><input name="kind" required placeholder="Rodzaj moba"><button>Zapisz regułę</button></form><table>{{range $i,$r:=.State.Rules}}<tr><td>{{$r.Mode}}</td><td>{{$r.Pattern}}</td><td>{{$r.Kind}}</td><td><form method="post"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="revision" value="{{$.State.Revision}}"><input type="hidden" name="action" value="rule_delete"><input type="hidden" name="index" value="{{$i}}"><button>Usuń regułę</button></form></td></tr>{{end}}</table></section><section><h2>Dodaj / popraw lokację</h2><form method="post"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="revision" value="{{.State.Revision}}"><input type="hidden" name="action" value="add"><input name="kind" required placeholder="Rodzaj"><input name="room" type="number" min="1" required placeholder="ID"><input name="desc" placeholder="Opis"><input name="region" placeholder="Region"><button>Zapisz</button></form><h2>Wyczyść wszystkie lokacje</h2><form method="post"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="revision" value="{{.State.Revision}}"><input type="hidden" name="action" value="clear"><input name="confirm" placeholder="Wpisz CLEAR" required><button>Wyczyść</button></form></section>{{end}}<section><h2>Lokacje ({{len .Rows}})</h2><form method="get"><input name="q" value="{{.Filter}}" placeholder="Szukaj"><button>Szukaj</button></form><table><tr><th>Rodzaj</th><th>ID</th><th>Opis</th><th>Region</th>{{if .Admin}}<th>Akcje</th>{{end}}</tr>{{range .Rows}}<tr><td><a href="https://delwing.github.io/arkadia-mapa/?loc={{.RoomID}}" target="_blank" rel="noopener noreferrer">{{.Kind}}</a></td><td>{{.RoomID}}</td><td>{{.Description}}</td><td>{{.Region}}</td>{{if $.Admin}}<td><form method="post"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="revision" value="{{$.State.Revision}}"><input type="hidden" name="action" value="delete"><input type="hidden" name="room" value="{{.RoomID}}"><input type="hidden" name="kind" value="{{.Kind}}"><button>Usuń</button></form></td>{{end}}</tr>{{end}}</table></section></main></html>`
