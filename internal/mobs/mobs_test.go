package mobs

import (
	"arkadia-bot/internal/accounts"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRules(t *testing.T) {
	s := defaults()
	for _, tc := range []struct{ desc, want string }{{"wielka zielona wiwerna", "wiwerna"}, {"wiwernary", ""}, {"Tarwik", "tarwik"}, {"zawadiacki  nieogolony mezczyzna", "mezczyzna"}, {"pukacz", ""}} {
		if got := Match(s.Rules, tc.desc); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
func TestSharedMobs(t *testing.T) {
	dir := t.TempDir()
	a, e := accounts.Open(filepath.Join(dir, "accounts.json"), "admin", "admin-password-1234", map[string]bool{"mob": true}, true)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(dir, "mobs.json")
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	mux := http.NewServeMux()
	s.Register(mux)
	h := a.Wrap(mux)
	var cookie *http.Cookie
	var token string
	req := func(method, path, body string, form bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if form {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", "https://example.test")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := req("POST", "/login", url.Values{"username": {"admin"}, "password": {"admin-password-1234"}}.Encode(), true)
	cookie = w.Result().Cookies()[0]
	w = req("GET", "/account", "", false)
	csrf := regexp.MustCompile(`name="csrf" value="([a-f0-9]+)"`).FindStringSubmatch(w.Body.String())[1]
	w = req("POST", "/account", url.Values{"csrf": {csrf}, "action": {"token"}}.Encode(), true)
	token = regexp.MustCompile(`<code>([a-f0-9]{64})</code>`).FindStringSubmatch(w.Body.String())[1]
	body := `{"revision":1,"room_id":1234,"region":"Brokilon","descriptions":["wielka wiwerna","mala wiwerna","pukacz"]}`
	for i := 0; i < 2; i++ {
		w = req("POST", "/api/v1/mob/observe", body, false)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		var receipt struct {
			Added          int
			AddedLocations []Location `json:"added_locations"`
		}
		if json.Unmarshal(w.Body.Bytes(), &receipt) != nil || receipt.Added != 1-i || len(receipt.AddedLocations) != 1-i {
			t.Fatal(w.Body.String())
		}
		if i == 0 && (receipt.AddedLocations[0].Kind != "wiwerna" || receipt.AddedLocations[0].RoomID != 1234) {
			t.Fatal(receipt)
		}
	}
	if len(s.snapshot().Locations) != 1 {
		t.Fatal(s.snapshot())
	}
	w = req("GET", "/api/v1/mob/state?section=locations", "", false)
	var v struct {
		Items []Location
		Next  int
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Items) != 1 || v.Next != -1 {
		t.Fatal(w.Code, w.Body)
	}
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "last_visit") || strings.Contains(string(b), "admin") {
		t.Fatal("private data persisted")
	}
	w = req("GET", "/admin/mobs", "", false)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "wiwerna") {
		t.Fatal(w.Code, w.Body)
	}
	w = req("POST", "/admin/mobs", url.Values{"csrf": {csrf}, "action": {"clear"}, "confirm": {"CLEAR"}, "revision": {"1"}}.Encode(), true)
	if w.Code != 303 || len(s.snapshot().Locations) != 0 {
		t.Fatal(w.Code, w.Body)
	}
	w = req("POST", "/api/v1/mob/observe", body, false)
	if w.Code != 409 {
		t.Fatal("old observation recreated", w.Code)
	}
	s2, e := Open(p)
	if e != nil || len(s2.snapshot().Locations) != 0 || s2.snapshot().Revision != 2 {
		t.Fatal(e)
	}
}
