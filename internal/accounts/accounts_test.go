package accounts

import (
	"arkadia-bot/internal/ui"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestAccounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.json")
	s, e := Open(path, "admin", "admin-password-1234", map[string]bool{"timer": true, "map": true, "mob": true}, true)
	if e != nil {
		t.Fatal(e)
	}
	h := s.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := Principal(r)
		if !ok {
			t.Fatal("missing principal")
		}
		w.Write([]byte(u.Name))
		if r.Method == "GET" {
			w.Write([]byte(ui.Menu(r)))
		}
	}))
	do := func(method, path string, c *http.Cookie, form url.Values, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test"+path, strings.NewReader(form.Encode()))
		if c != nil {
			r.AddCookie(c)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if method == "POST" {
			r.Header.Set("Origin", "https://example.test")
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	login := func(name, pw string) *http.Cookie {
		w := do("POST", "/login", nil, url.Values{"username": {name}, "password": {pw}}, "")
		if w.Code != 303 || len(w.Result().Cookies()) != 1 {
			t.Fatalf("login %d %s", w.Code, w.Body)
		}
		c := w.Result().Cookies()[0]
		if !c.Secure || !c.HttpOnly {
			t.Fatal("insecure cookie")
		}
		return c
	}
	csrf := func(path string, c *http.Cookie) string {
		w := do("GET", path, c, nil, "")
		m := regexp.MustCompile(`name="csrf" value="([a-f0-9]+)"`).FindStringSubmatch(w.Body.String())
		if len(m) != 2 {
			t.Fatalf("csrf %d %s", w.Code, w.Body)
		}
		return m[1]
	}
	admin := login("admin", "admin-password-1234")
	ac := csrf("/admin", admin)
	w := do("POST", "/admin", admin, url.Values{"csrf": {ac}, "action": {"create"}, "name": {"Alice"}, "password": {"alice-password-1234"}, "mob": {"on"}, "character": {"Postac"}, "discord": {"123456789012345678"}}, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if s.CharacterName("alice") != "Postac" {
		t.Fatal("character save")
	}
	alice := login("alice", "alice-password-1234")
	w = do("GET", "/", alice, nil, "")
	if !strings.Contains(w.Body.String(), "Mob Tracker") || strings.Contains(w.Body.String(), "Radar") || strings.Contains(w.Body.String(), "Timer") || strings.Contains(w.Body.String(), "Administracja") {
		t.Fatal(w.Body)
	}
	// Every authenticated page uses navigation derived from the same permissions.
	for _, p := range []string{"/", "/account", "/mobs"} {
		page := do("GET", p, alice, nil, "").Body.String()
		if !strings.Contains(page, `href="`+p+`" aria-current="page"`) || !strings.Contains(page, `action="/logout"`) || !strings.Contains(page, "Postac") {
			t.Fatalf("missing common menu on %s: %s", p, page)
		}
		for _, hidden := range []string{"/timer", "/radar", "/admin", "/admin/mobs", "/admin/discord", "/radar/admin"} {
			if strings.Contains(page, `href="`+hidden+`"`) {
				t.Fatalf("unexpected menu link %s on %s", hidden, p)
			}
		}
	}
	for _, p := range []string{"/", "/account", "/timer", "/mobs", "/radar", "/admin", "/admin/mobs", "/radar/admin"} {
		page := do("GET", p, admin, nil, "").Body.String()
		if !strings.Contains(page, `href="`+p+`" aria-current="page"`) || !strings.Contains(page, `href="/radar/admin"`) || strings.Contains(page, `href="/admin/discord"`) {
			t.Fatalf("incorrect admin menu on %s: %s", p, page)
		}
	}
	for _, p := range []string{"/timer", "/radar", "/admin", "/admin/mobs", "/radar/vendor/test.js", "/api/v1/map/players"} {
		if w = do("GET", p, alice, nil, ""); w.Code != 403 {
			t.Fatalf("%s: %d", p, w.Code)
		}
	}
	if w = do("GET", "/account/mudlet", alice, nil, ""); w.Code != 302 || w.Header().Get("Location") != "https://github.com/Arkadia-RPG-MUD/arkadia-bot-mudlet/releases/latest/download/ArkadiaBot.mpackage" {
		t.Fatal("package", w.Code)
	}
	if w = do("GET", "/mobs", alice, nil, ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w = do("POST", "/account", alice, url.Values{"action": {"token"}}, ""); w.Code != 403 {
		t.Fatal("csrf", w.Code)
	}
	av := csrf("/account", alice)
	w = do("POST", "/account", alice, url.Values{"csrf": {av}, "action": {"token"}, "label": {"Mudlet"}}, "")
	m := regexp.MustCompile(`<code>([a-f0-9]{64})</code>`).FindStringSubmatch(w.Body.String())
	if len(m) != 2 {
		t.Fatal(w.Code, w.Body)
	}
	token := m[1]
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), token) || strings.Contains(string(b), "alice-password-1234") {
		t.Fatal("stored plaintext")
	}
	if w = do("GET", "/api/v1/mob/state", nil, nil, token); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w = do("POST", "/api/v1/map/position", nil, nil, token); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if !s.DiscordAllowed("123456789012345678", "mob") || s.DiscordAllowed("123456789012345678", "timer") {
		t.Fatal("discord scopes")
	}
	w = do("POST", "/admin", admin, url.Values{"csrf": {ac}, "action": {"access"}, "name": {"Alice"}, "discord": {"123456789012345678"}}, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if w = do("GET", "/mobs", alice, nil, ""); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w = do("GET", "/api/v1/mob/state", nil, nil, token); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if s.DiscordAllowed("123456789012345678", "mob") {
		t.Fatal("revoked Discord")
	}
	// Old sessions are invalid after self-service password change; token is independent.
	w = do("POST", "/account", alice, url.Values{"csrf": {av}, "action": {"password"}, "current": {"alice-password-1234"}, "password": {"alice-new-password-1234"}}, "")
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body)
	}
	if w = do("GET", "/account", alice, nil, ""); w.Code != 303 {
		t.Fatal(w.Code)
	}
	alice = login("alice", "alice-new-password-1234")
	av = csrf("/account", alice)
	id := s.users["alice"].Tokens[0].ID
	w = do("POST", "/account", alice, url.Values{"csrf": {av}, "action": {"revoke"}, "id": {id}}, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if w = do("GET", "/api/v1/mob/state", nil, nil, token); w.Code != 401 {
		t.Fatal(w.Code)
	}
	s2, e := Open(path, "different", "unused", map[string]bool{"mob": true}, true)
	if e != nil || !verify(s2.users["alice"], "alice-new-password-1234") {
		t.Fatal("restart", e)
	}
}
