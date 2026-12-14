package radar

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const secret = "0123456789abcdef0123456789abcdef"

func fixture(t *testing.T) *Service {
	t.Helper()
	d := t.TempDir()
	m := filepath.Join(d, "map.json")
	p := filepath.Join(d, "players.json")
	os.WriteFile(m, []byte(`{"areas":[{"id":1,"name":"Brokilon"}],"rooms":[{"id":10,"area":1,"x":0,"y":0,"z":0,"name":"A","exits":[11]},{"id":11,"area":1,"x":1,"y":0,"z":0,"name":"B"}]}`), 0600)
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
	if send(999, now.UnixMilli(), true, secret) != 422 {
		t.Fatal("unknown")
	}
}
func TestReadAuth(t *testing.T) {
	s := fixture(t)
	for _, path := range []string{"/radar", "/radar/radar.js", "/radar/radar.css", "/api/v1/map/players", "/api/v1/map/areas", "/api/v1/map/rooms?area=1&z=0"} {
		if req(s, "GET", path, "", secret, false).Code != 401 || req(s, "GET", path, "", "", true).Code != 200 {
			t.Fatal(path)
		}
	}
	w := req(s, "GET", "/api/v1/map/rooms?area=1&z=0", "", "", true)
	var rooms []Room
	if json.Unmarshal(w.Body.Bytes(), &rooms) != nil || len(rooms) != 2 {
		t.Fatal(w.Body.String())
	}
	if req(s, "POST", "/api/v1/map/position", `{}`, "", true).Code != 401 {
		t.Fatal("viewer write")
	}
}

func TestRadarDiagnosticRoutes(t *testing.T) {
	s := fixture(t)
	for _, path := range []string{"/radar", "/radar/"} {
		w := req(s, "GET", path, "", "", true)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Arkadia Bot v0.7.2") || strings.Contains(w.Body.String(), "__ARKADIA_VERSION__") {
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
