package calendar

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"arkadia-bot/internal/accounts"
)

func TestWorldAgeAndInitialEstimate(t *testing.T) {
	s, now := testWorld(t)
	p := exampleSystem()
	delete(p, "uptime")
	first := recordWorld(t, s, p)
	if first.Uptime() != "7 dni 04:38:32" || !first.Estimated || !strings.Contains(first.Note, "5%") {
		t.Fatal(first)
	}
	*now = now.Add(90 * time.Minute)
	next := s.Views()[0].World
	if next.Uptime() != "7 dni 06:08:32" || *next.Rate != *first.Rate || next.Targets[0] != first.Targets[0] || next.MeasuredAt != first.MeasuredAt {
		t.Fatal("age needs to advance independently of the reading", next)
	}
	if err := s.setInitialPercent(6); err != nil {
		t.Fatal(err)
	}
	v := s.Views()[0].World
	if !v.Estimated || v.Rate == nil || math.Abs(*v.Rate-50.*realDay/621512) > 1e-8 || v.Targets[0].At <= first.Targets[0].At {
		t.Fatal("setting did not affect estimate", v)
	}
	if len(s.world.Points) != 1 || len(s.world.History) != 0 {
		t.Fatal("configuration must not insert samples")
	}
	*now = now.Add(6 * time.Hour)
	stale := s.Views()[0].World
	if !stale.Stale || stale.Estimated || stale.Targets[0].At != 0 || stale.Uptime() != "7 dni 12:08:32" {
		t.Fatal("offline", stale)
	}
	p["local_time"] = "Cz, 17 XII 2026, 21:19:46"
	p["darkness"] = "58"
	actual := recordWorld(t, s, p)
	if actual.Estimated || actual.Rate == nil || math.Abs(*actual.Rate-6.4) > 1e-7 {
		t.Fatal("missing observed trend", actual)
	}
	if err := s.setInitialPercent(4.5); err != nil {
		t.Fatal(err)
	}
	v = s.Views()[0].World
	if v.Estimated || *v.Rate != *actual.Rate || v.Targets[0] != actual.Targets[0] {
		t.Fatal("starting level distorted the real statistics", v)
	}
	*now = now.Add(2 * time.Minute)
	p["born"] = "Cz, 17 XII 2026, 21:20:00"
	p["local_time"] = "Cz, 17 XII 2026, 21:21:46"
	p["darkness"] = "4"
	v = recordWorld(t, s, p)
	if v.UptimeSeconds != 106 || v.Rate != nil || v.Targets[0].At != 0 || s.world.initialPercent() != 4.5 {
		t.Fatal("cycle reset or invalid growth", v)
	}
	restarted, err := Open(s.path, s.zone)
	if err != nil {
		t.Fatal(err)
	}
	if restarted.world.initialPercent() != 4.5 || len(restarted.world.History) != 1 || *restarted.world.History[0].Rate != *actual.Rate {
		t.Fatal("lost configuration or history")
	}
}

func TestInitialValueLegacyAndLimits(t *testing.T) {
	s, now := testWorld(t)
	if err := os.WriteFile(s.path+".world.json", []byte(`{"born_at":1796890274,"peak":56,"points":[{"at":1797511786,"percent":56}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(s.path, s.zone)
	if err != nil || s.world.initialPercent() != 5 || len(s.world.Points) != 1 {
		t.Fatal("v0.10.12 fallback", err)
	}
	for _, x := range []float64{-1, 101, math.NaN(), math.Inf(1)} {
		if s.setInitialPercent(x) == nil {
			t.Fatal(x)
		}
	}
	if err = s.setInitialPercent(0); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(s.path, s.zone)
	if err != nil || restored.world.initialPercent() != 0 {
		t.Fatal("zero must differ from missing setting", err)
	}
	w := restored.world
	w.Points = []worldPoint{{At: w.BornAt, Percent: 5}}
	if v := w.view(w.BornAt, false); v.Rate != nil || v.UptimeSeconds != 0 || v.Targets[0].At != 0 {
		t.Fatal("division by zero", v)
	}
	w.Points = []worldPoint{{At: now.Unix() - 5*3600, Percent: 54}, {At: now.Unix(), Percent: 56}}
	if v := w.view(now.Unix(), false); !v.Estimated || v.Rate == nil || v.Targets[0].At == 0 || v.Count != 2 {
		t.Fatal("short window should use initial estimate", v)
	}
	// Do not publish a changed value if the atomic write fails.
	s.path = filepath.Join(s.path+".world.json", "invalid")
	if err = s.setInitialPercent(6); err == nil || s.world.initialPercent() != 0 {
		t.Fatal("write rollback")
	}
}

func TestPublicHeaderAndAdminSettings(t *testing.T) {
	s, now := testWorld(t)
	for d, phase := range map[string]int64{"ishtar": yearSeconds("ishtar") - 1, "imperium": 7*120 + 16} {
		s.clocks[d] = Anchor{At: now.Unix(), Phase: phase, Checked: now.Unix(), DateChecked: now.Unix(), Source: "PRIVATE_SOURCE", Diagnostic: "PRIVATE_NOTE"}
	}
	s.stats["ishtar"] = SyncStats{Observations: 777}
	store, err := accounts.Open(filepath.Join(t.TempDir(), "users.json"), "admin", "admin-password-1234", map[string]bool{"calendar": true}, true)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Register(mux)
	store.World = s.PublicStatus
	handler := store.Wrap(mux)
	call := func(method, path string, c *http.Cookie, form url.Values, live bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(form.Encode()))
		if c != nil {
			req.AddCookie(c)
		}
		if live {
			req.Header.Set("X-Arkadia-Live", "1")
		}
		if method == "POST" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", "https://example.test")
		}
		r := httptest.NewRecorder()
		handler.ServeHTTP(r, req)
		return r
	}
	// No authorization is required for the narrow public view. Session routes
	// for the full calendar and administration must remain locked.
	for _, route := range []string{"/calendar", "/calendar/status", "/admin/calendar", "/calendar/calendar.js"} {
		if r := call("GET", route, nil, nil, false); r.Code != 303 || r.Header().Get("Location") != "/login" {
			t.Fatal(route, r.Code)
		}
	}
	login := call("GET", "/login", nil, nil, false)
	if login.Code != 200 {
		t.Fatal(login.Code)
	}
	text := login.Body.String()
	for _, want := range []string{"data-world-strip", "/ui/world.js", "Ishtar", "23:59", "Imperium", "07:08", "Brak pomiaru", "Logowanie", "Zaloguj"} {
		if !strings.Contains(text, want) {
			t.Fatal("missing from login", want)
		}
	}
	if strings.Index(text, "data-world-strip") > strings.Index(text, "<h1>") || strings.Contains(text, "app-menu") || strings.Contains(text, "/calendar") || strings.Contains(text, "PRIVATE_") {
		t.Fatal("public header leaked navigation or private details")
	}
	if r := call("POST", "/ui/world.json", nil, nil, false); r.Code != 405 {
		t.Fatal(r.Code)
	}
	if r := call("HEAD", "/ui/world.json", nil, nil, false); r.Code != 200 || r.Body.Len() != 0 {
		t.Fatal(r.Code)
	}
	if r := call("GET", "/ui/world.js", nil, nil, false); r.Code != 200 || !strings.Contains(r.Body.String(), "/ui/world.json") {
		t.Fatal(r.Code)
	}
	auth := call("POST", "/login", nil, url.Values{"username": {"admin"}, "password": {"admin-password-1234"}}, false)
	if auth.Code != 303 {
		t.Fatal(auth.Code)
	}
	cookie := auth.Result().Cookies()[0]
	var csrf string
	for _, path := range []string{"/", "/account", "/admin", "/calendar", "/admin/calendar?domain=imperium"} {
		page := call("GET", path, cookie, nil, false)
		html := page.Body.String()
		if page.Code != 200 || strings.Count(html, "data-world-strip=") != 1 || strings.Index(html, "data-world-strip") > strings.Index(html, "app-menu") {
			t.Fatal(path, page.Code)
		}
		if strings.HasPrefix(path, "/admin/calendar") {
			if !strings.Contains(html, `name="initial_percent" value="5"`) || !strings.Contains(html, "Pory dnia") {
				t.Fatal("missing settings")
			}
			m := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(html)
			if len(m) != 2 {
				t.Fatal("missing CSRF")
			}
			csrf = m[1]
		}
	}
	form := url.Values{"action": {"initial"}, "initial_percent": {"4,5"}}
	if r := call("POST", "/admin/calendar", cookie, form, true); r.Code != 403 {
		t.Fatal("CSRF", r.Code)
	}
	form.Set("csrf", csrf)
	if r := call("POST", "/admin/calendar", cookie, form, true); r.Code != 200 || !strings.Contains(r.Body.String(), `"initial_percent":4.5`) {
		t.Fatal(r.Code, r.Body.String())
	}
	reopened, err := Open(s.path, s.zone)
	if err != nil || reopened.world.initialPercent() != 4.5 || len(reopened.world.Points) != 0 {
		t.Fatal("settings before first reading", err)
	}
	for _, bad := range []string{"", "NaN", "-1", "100.2", "4.55", "5%"} {
		form.Set("initial_percent", bad)
		if r := call("POST", "/admin/calendar", cookie, form, true); r.Code != 400 || s.world.initialPercent() != 4.5 {
			t.Fatal(bad, r.Code)
		}
	}
	form.Set("initial_percent", "5")
	if r := call("POST", "/admin/calendar?domain=imperium", cookie, form, false); r.Code != 303 || !strings.Contains(r.Header().Get("Location"), "domain=imperium") {
		t.Fatal("non-JS save", r.Code)
	}
	recordWorld(t, s, exampleSystem())
	jsonResp := call("GET", "/ui/world.json", nil, nil, false)
	if jsonResp.Code != 200 || jsonResp.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(jsonResp.Code)
	}
	var data map[string]any
	if err = json.Unmarshal(jsonResp.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"PRIVATE_", "stats", "observations", "history", "csrf", "events", "source", "schedule", "initial_percent", "/calendar", "/admin", "actor"} {
		if strings.Contains(jsonResp.Body.String(), forbidden) {
			t.Fatal("unexpected public data", forbidden)
		}
	}
	if data["darkness"] != float64(56) || data["window"] != "22.12 22:27–23.12 01:51" {
		t.Fatal(data)
	}
	actual := s.PublicStatus()
	if actual.Clocks[0].Tomorrow != "1 Saovine" || actual.Uptime() != "7 dni 04:38:32" {
		t.Fatal(actual)
	}
	*now = now.Add(2 * time.Second)
	if s.PublicStatus().Clocks[0].Hour != "00:00" {
		t.Fatal("midnight rollover")
	}
	html := call("GET", "/login", nil, nil, false).Body.String()
	for _, want := range []string{"56% świata", "7 dni 04:38:34", "10.12.2026, 09:11:14", "Ciemność opanowała", "22.12 22:27–23.12 01:51"} {
		if !strings.Contains(html, want) {
			t.Fatal("login missing", want)
		}
	}
}
