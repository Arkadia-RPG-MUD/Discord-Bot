package discord

import (
	"context"
	"encoding/json"
	"fmt"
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
	"arkadia-bot/internal/calendar"
	"arkadia-bot/internal/timer"
)

type holidayPost struct {
	Content, Nonce string
	Enforce        bool `json:"enforce_nonce"`
	Allowed        struct {
		Parse []string `json:"parse"`
	} `json:"allowed_mentions"`
}

func TestAdminHolidayRemindersEndToEnd(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calendar.json")
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	start := now.Add(time.Hour)
	writeClocks := func(correction int64) {
		t.Helper()
		anchor := func(phase int64) calendar.Anchor {
			at := start.Unix() - 2*3600
			return calendar.Anchor{At: at, Checked: at, DateChecked: at, Phase: phase - 2*3600 - correction, Source: "gmcp", EdgeAt: at, EdgeKind: "dusk"}
		}
		// 45 Velen at dusk and 25 Nachexen at 21:00.
		if err := accounts.AtomicJSON(path, map[string]calendar.Anchor{"ishtar": anchor(359*2880 + 18*120), "imperium": anchor(25*2880 + 21*120)}); err != nil {
			t.Fatal(err)
		}
	}
	writeClocks(0)
	items, err := timer.Open(filepath.Join(dir, "timers.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := items.Create(timer.Item{ID: "key1", Kind: "key", Name: "złoty klucz", TakenAt: start.Add(-120 * time.Hour), Hours: 120}); err != nil {
		t.Fatal(err)
	}
	const channel = "1307064927529467976"
	const token = "TEST_ONLY"
	userStore, err := accounts.Open(filepath.Join(dir, "users.json"), "admin", "a-sample-password", map[string]bool{"calendar": true}, true)
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan holidayPost, 20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/channels/"+channel+"/messages" || r.Method != "POST" || r.Header.Get("Authorization") != "Bot "+token {
			t.Errorf("bad destination %s", r.URL.Path)
		}
		var p holidayPost
		if e := json.NewDecoder(r.Body).Decode(&p); e != nil {
			t.Error(e)
		}
		if !p.Enforce || len(p.Nonce) != 24 {
			t.Errorf("nonce %+v", p)
		}
		calls <- p
		w.WriteHeader(200)
	}))
	defer srv.Close()
	state := filepath.Join(dir, "sent.json")
	var worker *ReminderWorker
	var handler http.Handler
	boot := func() {
		t.Helper()
		cs, err := calendar.Open(path, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		worker = NewReminderWorker(items, ReminderConfig{Calendar: cs, Channel: channel, Path: state, Token: token, Zone: time.UTC, Hours: []int{1}, Kinds: map[string]bool{"key": true}, QuietStart: 23 * 60, QuietEnd: 360})
		worker.base = srv.URL
		worker.now = func() time.Time { return now }
		mux := http.NewServeMux()
		cs.Register(mux)
		handler = userStore.Wrap(mux)
	}
	boot()
	ctx := context.Background()
	sync := func(n int) []holidayPost {
		t.Helper()
		if err := worker.Sync(ctx); err != nil {
			t.Fatal(err)
		}
		if len(calls) != n {
			t.Fatalf("%v: got %d calls want %d", now, len(calls), n)
		}
		batch := make([]holidayPost, n)
		for i := range batch {
			batch[i] = <-calls
		}
		return batch
	}
	// No rules on upgrade. The existing timer reminder runs and its journal survives.
	if p := sync(1)[0]; !strings.Contains(p.Content, "złoty klucz") {
		t.Fatal(p)
	}
	boot()
	var cookie *http.Cookie
	call := func(method, path string, form url.Values, live bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://app.test"+path, strings.NewReader(form.Encode()))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if live {
			req.Header.Set("X-Arkadia-Live", "1")
		}
		if method == "POST" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", "https://app.test")
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	const route = "/admin/calendar?tab=holidays"
	if call("GET", route, nil, false).Code != 303 {
		t.Fatal("login required")
	}
	login := call("POST", "/login", url.Values{"username": {"admin"}, "password": {"a-sample-password"}}, false)
	if login.Code != 303 {
		t.Fatal("login", login.Code)
	}
	cookie = login.Result().Cookies()[0]
	if !strings.Contains(call("GET", "/admin/calendar", nil, false).Body.String(), route) {
		t.Fatal("missing calendar tab")
	}
	if got := call("GET", "/admin/calendar/holidays.js", nil, false); got.Code != 200 || !strings.Contains(got.Body.String(), "nextNotice") {
		t.Fatal("missing script")
	}
	html := call("GET", route, nil, false)
	if html.Code != 200 || html.Header().Get("Cache-Control") != "no-store" || strings.Contains(html.Body.String(), token) {
		t.Fatal("bad settings response")
	}
	for _, want := range []string{"Saovine", "Pełnia Mannslieb", "Pełnia księżyca", "23:00–06:00", channel, "Geheimnisnacht", "Zapisz zmiany"} {
		if !strings.Contains(html.Body.String(), want) {
			t.Fatalf("missing %s", want)
		}
	}
	fields := url.Values{"action": {"holidays"}, "revision": {"0"}}
	for _, match := range regexp.MustCompile(`name="(more\.[^"]+)"`).FindAllStringSubmatch(html.Body.String(), -1) {
		fields.Set(match[1], "")
	}
	if len(fields) != 33 {
		t.Fatal("missing inputs", len(fields))
	}
	fields.Add("lead.ishtar.saovine", "0")
	fields.Add("lead.ishtar.saovine", "60")
	fields.Set("more.ishtar.saovine", "5,60")
	fields.Add("lead.imperium.pelnia-mannslieb", "60")
	fields.Add("lead.imperium.pelnia-mannslieb", "0")
	if res := call("POST", route, fields, true); res.Code != 403 {
		t.Fatalf("CSRF %d", res.Code)
	}
	csrf := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(html.Body.String())
	if len(csrf) != 2 {
		t.Fatal("missing CSRF input")
	}
	fields.Set("csrf", csrf[1])
	if res := call("POST", route, fields, true); res.Code != 200 || !strings.Contains(res.Body.String(), `"ishtar.saovine":[0,5,60]`) {
		t.Fatal(res.Code, res.Body)
	}
	if res := call("POST", route, fields, true); res.Code != 409 {
		t.Fatal("lost update protection", res.Code)
	}
	posts := sync(2)
	if !strings.Contains(posts[0].Content, "Ishtar · Saovine") || !strings.Contains(posts[1].Content, "Imperium · Pełnia Mannslieb") || posts[0].Nonce == posts[1].Nonce {
		t.Fatal(posts)
	}
	for _, p := range posts {
		if len(p.Allowed.Parse) != 0 || strings.Contains(p.Content, "@here") || !strings.Contains(p.Content, fmt.Sprintf("<t:%d:R>", start.Unix())) || !strings.Contains(p.Content, " IG") {
			t.Fatal("unwanted ping or wrong time", p)
		}
	}
	sync(0)
	boot()
	sync(0)
	writeClocks(15)
	boot()
	now = now.Add(16 * time.Second)
	sync(0) // changed timestamp after GMCP, same slot
	fields.Set("revision", "1")
	fields.Set("here", "on")
	fields.Del("lead.imperium.pelnia-mannslieb")
	if res := call("POST", route, fields, false); res.Code != 303 || res.Header().Get("Location") != route+"&saved=1" {
		t.Fatal(res.Code, res.Body)
	}
	now = start.Add(-5*time.Minute + 15*time.Second)
	p := sync(1)[0]
	if !strings.HasPrefix(p.Content, "@here\n") || len(p.Allowed.Parse) != 1 || p.Allowed.Parse[0] != "everyone" || p.Nonce == posts[0].Nonce {
		t.Fatal(p)
	}
	now = start.Add(20 * time.Second)
	if p := sync(1)[0]; !strings.Contains(p.Content, "Właśnie się zaczyna") {
		t.Fatal(p)
	}
	boot()
	sync(0)
	now = now.Add(12 * 24 * time.Hour)
	if p := sync(1)[0]; p.Nonce == posts[0].Nonce {
		t.Fatal("new year", p)
	}
}

func TestHolidayReminderQuietRetryAndInstantMoon(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cal")
	now := time.Date(2026, 12, 17, 5, 59, 15, 0, time.UTC)
	stamp := now.Unix()
	if err := accounts.AtomicJSON(path, map[string]calendar.Anchor{"imperium": {At: stamp, Checked: stamp, DateChecked: stamp, Phase: 25*2880 + 21*120 - 60, Source: "czas"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".holidays.json", []byte(`{"minutes":{"imperium.pelnia-mannslieb":[0,1]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cs, err := calendar.Open(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	items, err := timer.Open(filepath.Join(dir, "timers"))
	if err != nil {
		t.Fatal(err)
	}
	w := NewReminderWorker(items, ReminderConfig{Calendar: cs, Channel: "123", Path: filepath.Join(dir, "state"), QuietStart: 1380, QuietEnd: 360})
	w.now = func() time.Time { return now }
	calls := make(chan holidayPost, 6)
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var p holidayPost
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error(err)
		}
		calls <- p
		if len(calls) == 1 {
			rw.WriteHeader(429)
			return
		}
		rw.WriteHeader(200)
	}))
	defer server.Close()
	w.base = server.URL
	ctx := context.Background()
	if err = w.Sync(ctx); err != nil || len(calls) != 0 {
		t.Fatal("quiet hour", err)
	}
	now = now.Add(50 * time.Second)
	if err = w.Sync(ctx); err != nil || len(calls) != 0 {
		t.Fatal("quiet alarm replayed", err)
	}
	now = now.Add(15 * time.Second)
	if err = w.Sync(ctx); err == nil || len(w.state.Holidays) != 0 {
		t.Fatal("expected 429 without ack")
	}
	now = now.Add(10 * time.Second)
	if err = w.Sync(ctx); err != nil || len(calls) != 2 {
		t.Fatal("retry", err, len(calls))
	}
	a, b := <-calls, <-calls
	if a.Nonce != b.Nonce || !strings.Contains(b.Content, "czas przybliżony") || !strings.Contains(b.Content, "Pełnia Mannslieb") {
		t.Fatal(a, b)
	}
	if err = w.Sync(ctx); err != nil || len(calls) > 0 {
		t.Fatal("duplicate on retry", err)
	}
}
