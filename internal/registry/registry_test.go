package registry

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/webui"
)

func fresh(t *testing.T) *Service {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "registry.json"), time.UTC, true, true)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func person(name string) Profile {
	return Profile{Identity{name, "dziki roznooki elf"}, "Strażnik", "LE"}
}
func sample(room int) Scan {
	return Scan{Source: Source{Room: room, Area: "Brokilon"}, Entries: []Observation{{Description: "Dziki roznooki elf", Reward: Reward{Gold: 4, Copper: 2}, Hints: []string{"Mira", "Ola"}}}}
}
func assign(room int, rev int, choice string) url.Values {
	return url.Values{"action": {"assign"}, "revision": {strconv.Itoa(rev)}, "room": {strconv.Itoa(room)}, "description": {"Dziki roznooki elf"}, "choice": {choice}}
}

func TestScanAssignmentAndPersistence(t *testing.T) {
	s := fresh(t)
	if added, invalid, err := s.importPeople([]Profile{person("Mira"), person("Nora"), person("MIRA"), person("<red>")}); added != 2 || invalid != 1 || err != nil {
		t.Fatal(added, invalid, err)
	}
	rev := s.read().LG
	if _, err := s.scan(sample(12), rev, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.scan(sample(13), rev, false); err != nil {
		t.Fatal("different room", err)
	}
	if _, err := s.scan(sample(12), rev, false); !errors.Is(err, errStale) {
		t.Fatal("stale scan")
	}
	w := s.read().wanted[0]
	if w.Name != "" || strings.Join(w.Suggestions, ",") != "Mira,Nora,Ola" {
		t.Fatal(w)
	}
	form := assign(12, s.read().LG, "Nora")
	if err := s.change(true, form); err != nil {
		t.Fatal(err)
	}
	if err := s.change(true, form); !errors.Is(err, errStale) {
		t.Fatal("stale form")
	}
	next := sample(12)
	next.Entries[0].Reward.Gold = 8
	if _, err := s.scan(next, s.read().LG, false); err != nil {
		t.Fatal(err)
	}
	again, err := Open(s.path, time.UTC, true, true)
	if err != nil {
		t.Fatal(err)
	}
	v := again.read()
	if len(v.wanted) != 2 || v.wanted[0].Name != "Nora" || v.wanted[0].Guild != "LE" || v.wanted[0].Reward.String() != "8 zl 2 mdz" || v.wanted[1].Name != "" {
		t.Fatal(v.wanted)
	}
	if n, err := s.scan(sample(12), s.read().LG, true); err != nil || n != v.LG {
		t.Fatal("legacy import replaced current room")
	}
	for _, bad := range []Scan{{Source: Source{Room: 12}}, {Source: Source{Room: 12}, Entries: []Observation{{Description: "Dziki roznooki elf"}}}, sample(-1)} {
		if _, err := s.scan(bad, v.LG, false); err == nil {
			t.Fatal("accepted invalid report")
		}
	}
	edit := url.Values{"action": {"save"}, "revision": {"2"}, "id": {"2"}, "name": {"Nera"}, "short": {"Dziki roznooki elf"}, "guild": {"WKS"}, "title": {"Nowy tytuł"}}
	if err := again.change(false, edit); err != nil {
		t.Fatal(err)
	}
	if again.read().wanted[0].Name != "Nera" || again.read().wanted[0].Guild != "WKS" || v.wanted[0].Name != "Nora" {
		t.Fatal("confirmation not linked to stable ID")
	}
	if n, _, _ := again.importPeople([]Profile{person("Nora"), person("Nera")}); n != 0 {
		t.Fatal("stale import")
	}
	if again.read().search("bp", "nowy tytul", 1, 10, false).Count != 1 {
		t.Fatal("search")
	}
	edit.Set("short", "Siwy niski elf")
	edit.Set("revision", "3")
	if err := again.change(false, edit); err != nil || again.read().wanted[0].Name != "" {
		t.Fatal("description edit kept stale association", err)
	}
	f := assign(12, again.read().LG, "")
	f.Set("custom", "Lora")
	f.Set("add_bp", "on")
	if err := again.change(true, f); err != nil || len(again.read().People) != 3 || again.read().wanted[0].Name != "Lora" {
		t.Fatal("combined edit", err)
	}
	if err := again.change(true, assign(12, again.read().LG, "")); err != nil || again.read().wanted[0].Name != "" {
		t.Fatal("unassign", err)
	}
	if err := again.change(false, url.Values{"action": {"archive"}, "revision": {"5"}, "id": {"3"}}); err != nil || again.read().search("bp", "Lora", 1, 25, false).Count != 0 {
		t.Fatal("archive", err)
	}
	oldRev := again.read().LG
	if err := again.change(true, url.Values{"revision": {strconv.Itoa(oldRev)}, "room": {"12"}, "confirm": {"yes"}, "action": {"remove"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := again.scan(sample(12), oldRev, false); !errors.Is(err, errStale) {
		t.Fatal("late scan recreated deleted room")
	}
	if len(again.read().wanted) != 1 {
		t.Fatal("delete scope")
	}
}
func TestPagesAndConcurrentReports(t *testing.T) {
	s := fresh(t)
	var rows []Profile
	for i := 0; i < 200; i++ {
		rows = append(rows, person("Ela"+string('a'+rune(i/20))+string('a'+rune(i%20))))
	}
	if count, _, err := s.importPeople(rows); err != nil || count != 200 {
		t.Fatal(count, err)
	}
	bp := module{s, "bp"}
	state := func(p map[string]string) (Page[Person], error) {
		v, err := bp.Execute(context.Background(), core.Request{Command: "state", Params: p})
		if err != nil {
			return Page[Person]{}, err
		}
		return v.(Page[Person]), nil
	}
	first, err := state(nil)
	b, _ := json.Marshal(first)
	if err != nil || first.Next <= 0 || len(b) > 7000 {
		t.Fatal(err, first.Next, len(b))
	}
	if _, _, err = s.importPeople([]Profile{person("Nora")}); err != nil {
		t.Fatal(err)
	}
	if _, err := state(map[string]string{"offset": strconv.Itoa(first.Next), "revision": "2"}); !errors.Is(err, errStale) {
		t.Fatal("mixed revisions")
	}
	if diff, err := state(map[string]string{"since": "2"}); err != nil || len(diff.Items) != 1 || diff.Items[0].Name != "Nora" {
		t.Fatal("delta", diff, err)
	}
	if diff, err := state(map[string]string{"since": "3"}); err != nil || !diff.Unchanged {
		t.Fatal("poll", diff, err)
	}
	rev := s.read().LG
	var wg sync.WaitGroup
	for i := 1; i <= 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_, err := s.scan(sample(n), rev, false)
			if err != nil {
				t.Error(err)
			}
			s.read().search("lg", "elf", 1, 5, false)
		}(i)
	}
	wg.Wait()
	if len(s.read().wanted) != 8 {
		t.Fatal("lost report")
	}
	old := s.read()
	s.path = filepath.Join(s.path, "bad")
	if _, err := s.scan(sample(9), old.LG, false); err == nil || s.read() != old {
		t.Fatal("disk failure published")
	}
}
func TestWWWAPIAndPermissions(t *testing.T) {
	s := fresh(t)
	a, err := accounts.Open(filepath.Join(t.TempDir(), "accounts.json"), "admin", "admin-password-1234", map[string]bool{"bp": true, "lg": true}, true)
	if err != nil {
		t.Fatal(err)
	}
	m, r := http.NewServeMux(), core.New()
	s.Register(m, r)
	webui.Handler{Router: r, Accounts: a}.Register(m)
	h := a.Wrap(m)
	var cookie *http.Cookie
	var csrf, token string
	request := func(method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		if strings.HasPrefix(path, "/api/") {
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			req.Header.Set("Content-Type", "application/json")
		} else {
			req.Header.Set("Origin", "https://example.test")
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if cookie != nil {
				req.AddCookie(cookie)
			}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s got %d want %d: %.300s", path, w.Code, want, w.Body.String())
		}
		if path == "/login" {
			cookie = w.Result().Cookies()[0]
		}
		return w.Body.String()
	}
	login := func(user string) {
		t.Helper()
		request("POST", "/login", "username="+user+"&password=admin-password-1234", 303)
		csrf = regexp.MustCompile(`name="csrf" value="([a-f0-9]+)"`).FindStringSubmatch(request("GET", "/account", "", 200))[1]
		token = regexp.MustCompile(`<code>([a-f0-9]{64})</code>`).FindStringSubmatch(request("POST", "/account", "action=token&csrf="+csrf, 200))[1]
	}
	api := func(module, cmd string, p map[string]string, code int) string {
		t.Helper()
		body, _ := json.Marshal(core.Request{Module: module, Command: cmd, Params: p})
		return request("POST", "/api/v1/command", string(body), code)
	}
	request("GET", "/lg", "", 303)
	api("bp", "state", nil, 401)
	login("admin")
	if !strings.Contains(api("info", "modules", nil, 200), `["lg","bp"]`) {
		t.Fatal("discovery")
	}
	for _, mod := range []string{"bp", "lg"} {
		if !strings.Contains(request("GET", "/admin", "", 200), `name="`+mod+`"`) {
			t.Fatal("admin permissions")
		}
		if !strings.Contains(api("info", "help", map[string]string{"module": mod}, 200), "/"+mod+" sync") {
			t.Fatal("help")
		}
	}
	request("POST", "/bp", "action=save&revision=1&name=Ela&short=siwy+niski+elf", 403)
	request("POST", "/bp", "csrf="+csrf+"&action=save&revision=1&name=Mira&short=dziki+roznooki+elf&guild=LE", 303)
	request("POST", "/bp", "csrf="+csrf+"&action=save&revision=1&name=Ela&short=siwy+niski+elf", 409)
	if !strings.Contains(request("GET", "/bp", "", 200), "Mira") {
		t.Fatal("missing web edit")
	}
	p := map[string]string{"data": `[{"name":"Nora","short":"dziki roznooki elf","guild":"WKS"}]`}
	api("bp", "import", p, 200)
	api("bp", "import", map[string]string{"data": `[{"name":"Ela","note":"private"}]`}, 400)
	report, _ := json.Marshal(sample(14))
	api("lg", "scan", map[string]string{"revision": "3", "data": string(report)}, 200)
	api("lg", "scan", map[string]string{"revision": "4", "data": strings.Replace(string(report), `"description":`, `"manual":"Forged","description":`, 1)}, 400)
	doc := request("GET", "/lg", "", 200)
	for _, want := range []string{`<option value="Mira"`, `<option value="Nora"`, `<option value="Ola"`, "4 zl 2 mdz", "Brokilon"} {
		if !strings.Contains(doc, want) {
			t.Fatal("missing " + want)
		}
	}
	request("POST", "/admin", "action=create&name=player&lg=on&password=admin-password-1234&csrf="+csrf, 200)
	adminToken := token
	login("player")
	request("GET", "/bp", "", 403)
	api("bp", "state", nil, 404)
	api("lg", "import", map[string]string{"revision": "4", "data": string(report)}, 400)
	doc = request("GET", "/lg", "", 200)
	if strings.Contains(doc, `href="/bp"`) || strings.Contains(doc, `name="add_bp"`) {
		t.Fatal("exposed BP controls")
	}
	f := assign(14, 4, "Nora")
	f.Set("csrf", csrf)
	f.Set("add_bp", "on")
	request("POST", "/lg", f.Encode(), 403)
	f.Del("add_bp")
	request("POST", "/lg", f.Encode(), 303)
	token = adminToken
	if data := api("lg", "state", nil, 200); !strings.Contains(data, `"name":"Nora"`) || !strings.Contains(data, `"guild":"WKS"`) {
		t.Fatal(data)
	}
	if data, _ := os.ReadFile(s.path); strings.Contains(string(data), "private") {
		t.Fatal("private fields persisted")
	}
}

func TestLegacyTimeAndReplacement(t *testing.T) {
	s := fresh(t)
	report := sample(17)
	report.LegacyTime = "2026-03-22 15:14:00"
	report.Entries = append(report.Entries, Observation{Description: "Siwy niski elf", Reward: Reward{Silver: 3}})
	if _, err := s.scan(report, 1, true); err != nil {
		t.Fatal(err)
	}
	if got := s.read().wanted; len(got) != 2 || got[0].ScannedAt.Format(time.DateTime) != report.LegacyTime {
		t.Fatal(got)
	}
	if _, err := s.scan(sample(17), 2, false); err != nil {
		t.Fatal(err)
	}
	if len(s.read().wanted) != 1 {
		t.Fatal("obsolete entries survived scan")
	}
}
