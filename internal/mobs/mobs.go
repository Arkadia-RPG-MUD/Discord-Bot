// Package mobs stores shared spawn locations and server-managed detection rules.
package mobs

import (
	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/ui"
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
			if !core.WriteDiagnostic(w, r, 400, "invalid_offset", "Nieprawidlowy offset katalogu.") {
				http.Error(w, "invalid offset", 400)
			}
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
			if !core.WriteDiagnostic(w, r, 400, "invalid_section", "Nieprawidlowa sekcja katalogu.") {
				http.Error(w, "invalid section", 400)
			}
			return
		}
		if offset > len(items) {
			if !core.WriteDiagnostic(w, r, 409, "refresh_configuration", "Katalog zmienil sie na serwerze. Wymagana ponowna synchronizacja.") {
				http.Error(w, "refresh configuration", 409)
			}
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
		if !core.WriteDiagnostic(w, r, 400, "invalid_observation", "Nieprawidlowy raport obserwacji (lokacja, opis lub format).") {
			http.Error(w, "invalid observation", 400)
		}
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.Revision != s.state.Revision {
		if !core.WriteDiagnostic(w, r, 409, "refresh_configuration", "Katalog zmienil sie na serwerze. Wymagana ponowna synchronizacja.") {
			http.Error(w, "refresh configuration", 409)
		}
		return
	}
	n := s.state
	n.Locations = append([]Location{}, n.Locations...)
	added := []Location{}
	for _, desc := range q.Descriptions {
		if !validText(desc, 300) {
			if !core.WriteDiagnostic(w, r, 400, "invalid_description", "Opis moba przekracza limit lub zawiera niedozwolone znaki.") {
				http.Error(w, "invalid description", 400)
			}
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
				if !core.WriteDiagnostic(w, r, 400, "location_limit", "Osiagnieto limit 50000 lokacji. Skontaktuj sie z administratorem.") {
					http.Error(w, "location limit", 400)
				}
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
		if raw := r.Form.Get("index"); raw != "" {
			i, err := strconv.Atoi(raw)
			if err != nil || i < 0 || i >= len(n.Rules) {
				return errors.New("Brak reguly")
			}
			for j, x := range n.Rules {
				if j != i && x.Mode == mode && x.Pattern == pattern {
					return errors.New("Regula juz istnieje")
				}
			}
			n.Rules[i] = Rule{mode, pattern, kind}
			break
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
	case "add", "edit":
		id, _ := strconv.Atoi(r.Form.Get("room"))
		kind := norm(r.Form.Get("kind"))
		desc := strings.TrimSpace(r.Form.Get("desc"))
		region := strings.TrimSpace(r.Form.Get("region"))
		if !validRoom(id) || kind == "" || !validText(kind, 80) || !validText(desc, 300) || !validText(region, 150) {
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
			if r.Form.Get("action") == "edit" {
				return errors.New("Lokacja nie istnieje")
			}
			if len(n.Locations) >= 50000 {
				return errors.New("Limit lokacji")
			}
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
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if !u.Can("mob") || r.URL.Path == "/admin/mobs" && !admin {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if r.Method == "POST" {
		if !admin {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if e := s.change(r); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		http.Redirect(w, r, "/admin/mobs?"+r.URL.Query().Encode(), 303)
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
		if filter == "" || strings.Contains(norm(l.Kind+" "+l.Description+" "+l.Region+" "+strconv.Itoa(l.RoomID)), filter) {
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
	w.Header().Set("Content-Security-Policy", ui.Policy)
	_ = template.Must(template.New("mob").Parse(page)).Execute(w, struct {
		Admin           bool
		Menu            template.HTML
		CSRF, Filter    string
		State           State
		Rows            []Location
	}{admin, ui.Menu(r), accounts.CSRF(r), filter, n, rows})
}

const page = `<!doctype html><html lang="pl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Arkadia · {{if .Admin}}Zarządzanie mobami{{else}}Mob Tracker{{end}}</title><link rel="stylesheet" href="/ui/ui.css"><link rel="stylesheet" href="/ui/menu.css"><script src="/ui/ui.js" defer></script></head><body><main>{{.Menu}}<header><div><p class="eyebrow">Arkadia / WKS</p><h1>{{if .Admin}}Zarządzanie mobami{{else}}Mob Tracker{{end}}</h1><p class="muted">Znane lokacje, nie gwarancja obecności. Ostatnie wizyty pozostają w Mudlecie.</p></div></header><p class="notice toast" data-notice role="status" aria-live="polite"></p>{{if .Admin}}<section><details data-key="rules"><summary>Reguły wykrywania <span class="pill">{{len .State.Rules}}</span></summary><details data-key="new-rule"><summary>+ Nowa reguła</summary><form method="post" data-live><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="revision" value="{{$.State.Revision}}"><input type="hidden" name="action" value="rule"><div class="fields"><label>Tryb<select name="mode"><option value="word">Całe słowo</option><option value="exact">Pełny opis</option></select></label><label>Wzorzec<input name="pattern" required maxlength="300"></label><label>Rodzaj moba<input name="kind" required maxlength="80"></label></div><div class="actions"><button class="primary">Zapisz zmiany</button><button type="button" data-cancel>Anuluj</button></div></form></details><div class="table-wrap"><table class="responsive"><thead><tr><th>Tryb</th><th>Wzorzec</th><th>Rodzaj</th><th>Akcje</th></tr></thead><tbody>{{range $i, $r := .State.Rules}}<tr class="data-row"><td><span class="pill">{{if eq .Mode "word"}}Całe słowo{{else}}Pełny opis{{end}}</span></td><td data-label="Wzorzec">{{.Pattern}}</td><td data-label="Rodzaj">{{.Kind}}</td><td class="action-cell"><div class="row-actions"><button type="button" data-open="rule-{{$i}}">Edytuj</button><form method="post" data-live data-confirm="Usunąć regułę wykrywania?"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="revision" value="{{$.State.Revision}}"><input type="hidden" name="action" value="rule_delete"><input type="hidden" name="index" value="{{$i}}"><button class="danger">Usuń</button></form></div></td></tr><tr class="editor-row"><td colspan="4"><details id="rule-{{$i}}"><summary>Edycja reguły</summary><form method="post" data-live><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="revision" value="{{$.State.Revision}}"><input type="hidden" name="action" value="rule"><input type="hidden" name="index" value="{{$i}}"><div class="fields"><label>Tryb<select name="mode"><option value="word" {{if eq .Mode "word"}}selected{{end}}>Całe słowo</option><option value="exact" {{if eq .Mode "exact"}}selected{{end}}>Pełny opis</option></select></label><label>Wzorzec<input name="pattern" required maxlength="300" value="{{.Pattern}}"></label><label>Rodzaj moba<input name="kind" required maxlength="80" value="{{.Kind}}"></label></div><div class="actions"><button class="primary">Zapisz zmiany</button><button type="button" data-cancel>Anuluj</button></div></form></details></td></tr>{{else}}<tr><td colspan="4">Brak reguł.</td></tr>{{end}}</tbody></table></div></details></section><section><details data-key="new-location"><summary>+ Dodaj lokację</summary><form method="post" data-live><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="revision" value="{{$.State.Revision}}"><input type="hidden" name="action" value="add"><div class="fields"><label>Rodzaj<input name="kind" required maxlength="80"></label><label>ID lokacji<input name="room" type="number" min="1" required></label><label>Region<input name="region" maxlength="150"></label><label class="wide">Opis<textarea name="desc" maxlength="300"></textarea></label></div><div class="actions"><button class="primary">Zapisz zmiany</button><button type="button" data-cancel>Anuluj</button></div></form></details></section>{{end}}<section><div class="heading"><h2>Lokacje <span class="pill" data-count="mob-list">{{len .Rows}}</span></h2></div><form method="get" class="toolbar"><label>Szukaj lokacji<input type="search" name="q" value="{{.Filter}}" placeholder="Rodzaj, opis, region, ID"></label><button>Szukaj</button>{{if .Filter}}<a class="button" href="{{if .Admin}}/admin/mobs{{else}}/mobs{{end}}">Wyczyść filtr</a>{{end}}</form><div class="table-wrap"><table id="mob-list" class="responsive"><thead><tr><th>Rodzaj</th><th>ID</th><th>Opis</th><th>Region</th>{{if .Admin}}<th>Akcje</th>{{end}}</tr></thead><tbody>{{range $i, $l := .Rows}}<tr class="data-row"><td><a class="item-name" href="https://delwing.github.io/arkadia-mapa/?loc={{.RoomID}}" target="_blank" rel="noopener noreferrer">{{.Kind}}</a></td><td data-label="ID">{{.RoomID}}</td><td data-label="Opis">{{.Description}}</td><td data-label="Region">{{.Region}}</td>{{if $.Admin}}<td class="action-cell"><div class="row-actions"><button type="button" data-open="mob-{{$i}}">Edytuj</button><form method="post" data-live data-confirm="Usunąć tę lokację ze wspólnego katalogu?"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="revision" value="{{$.State.Revision}}"><input type="hidden" name="action" value="delete"><input type="hidden" name="room" value="{{.RoomID}}"><input type="hidden" name="kind" value="{{.Kind}}"><button class="danger">Usuń</button></form></div></td>{{end}}</tr>{{if $.Admin}}<tr class="editor-row"><td colspan="5"><details id="mob-{{$i}}"><summary>Edycja lokacji</summary><form method="post" data-live><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="revision" value="{{$.State.Revision}}"><input type="hidden" name="action" value="edit"><div class="fields"><label>Rodzaj<input name="kind" value="{{.Kind}}" readonly></label><label>ID lokacji<input name="room" value="{{.RoomID}}" readonly></label><label>Region<input name="region" maxlength="150" value="{{.Region}}"></label><label class="wide">Opis<textarea name="desc" maxlength="300">{{.Description}}</textarea></label></div><div class="actions"><button class="primary">Zapisz zmiany</button><button type="button" data-cancel>Anuluj</button></div></form></details></td></tr>{{end}}{{else}}<tr><td colspan="{{if .Admin}}5{{else}}4{{end}}" class="empty">Brak lokacji.</td></tr>{{end}}</tbody></table></div></section>{{if .Admin}}<section><details><summary class="urgent">Operacje nieodwracalne</summary><p>Usunięcie wszystkich lokacji ze wspólnej bazy nie usuwa reguł wykrywania.</p><form method="post" data-live data-confirm="Na pewno wyczyścić wszystkie lokacje mobów?"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="revision" value="{{$.State.Revision}}"><input type="hidden" name="action" value="clear"><div class="fields"><label>Wpisz CLEAR<input name="confirm" required pattern="CLEAR" autocomplete="off"></label></div><div class="actions"><button class="danger">Wyczyść wszystkie lokacje</button></div></form></details></section>{{end}}</main></body></html>`
