package radar

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"arkadia-bot/internal/buildinfo"
)

const secret = "0123456789abcdef0123456789abcdef"

func fixture(t *testing.T) *Service {
	t.Helper()
	d := t.TempDir()
	m := filepath.Join(d, "map.dat")
	p := filepath.Join(d, "players.json")

	os.WriteFile(p, []byte(`{"Obsydian":"`+secret+`"}`), 0600)
	s, e := Open(Config{MapFile: m, PlayersFile: p, ViewerUser: "radar", ViewerPassword: "viewer-secret-1234", AdminUser: "admin", AdminPassword: "admin-secret-12345", TTL: 90 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func req(s *Service, method, path, body, token string, viewer bool) *httptest.ResponseRecorder {
	m := http.NewServeMux()
	s.Register(m)
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if viewer {
		r.SetBasicAuth("radar", "viewer-secret-1234")
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, r)
	return w
}
func TestPositionLifecycle(t *testing.T) {
	s := fixture(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	seq := now.UnixMilli()
	send := func(room int, n int64, active bool, token string) int {
		return req(s, "POST", "/api/v1/map/position", fmt.Sprintf(`{"room_id":%d,"seq":%d,"active":%t}`, room, n, active), token, false).Code
	}
	if send(10, seq, true, "wrong") != 401 || send(10, seq, true, secret) != 200 {
		t.Fatal("auth")
	}
	if p := s.snapshot(); len(p) != 1 || p[0].Name != "Obsydian" || p[0].RoomID != 10 {
		t.Fatal(p)
	}
	send(11, seq+2, true, secret)
	send(10, seq+1, true, secret)
	if s.snapshot()[0].RoomID != 11 {
		t.Fatal("out of order")
	}
	send(0, seq+3, false, secret)
	send(11, seq+2, true, secret)
	if len(s.snapshot()) != 0 {
		t.Fatal("off resurrected")
	}
	send(10, seq+4, true, secret)
	now = now.Add(91 * time.Second)
	if len(s.snapshot()) != 0 {
		t.Fatal("stale")
	}
	if send(11, seq, true, secret) != 200 {
		t.Fatal("ignored")
	}
	if send(999, now.UnixMilli(), true, secret) != 200 || s.snapshot()[0].RoomID != 999 {
		t.Fatal("browser resolves unknown rooms")
	}
	if send(0, now.UnixMilli()+1, true, secret) != 400 {
		t.Fatal("invalid room")
	}
}
func TestReadAuth(t *testing.T) {
	s := fixture(t)
	for _, path := range []string{"/radar", "/radar/radar.js", "/radar/radar.css", "/radar/menu.css", "/api/v1/map/players"} {
		if req(s, "GET", path, "", secret, false).Code != 401 || req(s, "GET", path, "", "", true).Code != 200 {
			t.Fatal(path)
		}
	}

	if req(s, "POST", "/api/v1/map/position", `{}`, "", true).Code != 401 {
		t.Fatal("viewer write")
	}
}

func TestRadarDiagnosticRoutes(t *testing.T) {
	s := fixture(t)
	for _, path := range []string{"/radar", "/radar/"} {
		w := req(s, "GET", path, "", "", true)
		if w.Code != 200 || !strings.Contains(w.Body.String(), buildinfo.Version()) || !strings.Contains(w.Body.String(), `href="/radar" aria-current="page"`) || strings.Contains(w.Body.String(), "__ARKADIA_MENU__") {
			t.Fatal(path, w.Code, w.Body.String())
		}
		if req(s, "GET", path, "", "", false).Code != 401 {
			t.Fatal("auth", path)
		}
	}
	m := http.NewServeMux()
	RegisterDisabled(m)
	for _, path := range []string{"/radar", "/radar/", "/api/v1/map/areas", "/api/v1/map/position"} {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 503 {
			t.Fatal(path, w.Code)
		}
	}
}

func TestVendorAuthAndImportMap(t *testing.T) {
	s := fixture(t)
	s.cfg.VendorDir = t.TempDir()
	if e := os.WriteFile(filepath.Join(s.cfg.VendorDir, "test.mjs"), []byte("export const test = true;"), 0600); e != nil {
		t.Fatal(e)
	}
	if req(s, "GET", "/radar/vendor/test.mjs", "", "", false).Code != 401 {
		t.Fatal("auth")
	}
	w := req(s, "GET", "/radar/vendor/test.mjs", "", "", true)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
		t.Fatal(w.Code)
	}
	if req(s, "GET", "/radar/vendor/", "", "", true).Code != 404 {
		t.Fatal("directory listing")
	}
	w = req(s, "GET", "/radar", "", "", true)
	if !strings.Contains(w.Body.String(), importMap) || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sha256-") {
		t.Fatal("importmap")
	}
}

func TestCharacterDisplayUpdatesWithoutChangingSession(t *testing.T) {
	s := fixture(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	name := "Postac"
	s.cfg.AccountDisplay = func(login string) string {
		if login != "Obsydian" {
			t.Fatal(login)
		}
		return name
	}
	if w := req(s, "POST", "/api/v1/map/position", fmt.Sprintf(`{"room_id":42,"seq":%d,"active":true}`, now.UnixMilli()), secret, false); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if p := s.snapshot(); len(p) != 1 || p[0].Name != "Postac" {
		t.Fatal(p)
	}
	name = "NowaPostac"
	if p := s.snapshot(); len(p) != 1 || p[0].Name != "NowaPostac" || p[0].RoomID != 42 {
		t.Fatal(p)
	}
}
