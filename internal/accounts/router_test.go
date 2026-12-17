package accounts

import (
	"arkadia-bot/internal/ui"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWebRouterStatus(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "accounts.json"), "admin", "admin-password-1234", map[string]bool{"map": true, "timer": true, "mob": false, "calendar": true}, true)
	if err != nil {
		t.Fatal(err)
	}
	s.users["alice"] = User{Name: "alice", Modules: []string{"map", "calendar"}}
	s.users["bob"] = User{Name: "bob"}
	s.users["disabled"] = User{Name: "disabled", Disabled: true}
	until := time.Now().Add(time.Hour)
	for _, name := range []string{"admin", "alice", "bob", "disabled", "deleted"} {
		s.sessions[hash(name)] = loginSession{name, "csrf", until}
	}
	s.sessions[hash("expired")] = loginSession{"admin", "csrf", time.Now().Add(-time.Hour)}
	mux := http.NewServeMux()
	mux.HandleFunc("/admin/calendar/holidays.js", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for _, path := range []string{"/admin/calendar", "/calendar", "/calendar/status", "/calendar/calendar.js", "/calendar/reset", "/timer", "/radar", "/radar/{$}", "/radar/admin", "/radar/admin/update", "/radar/menu.css", "/api/v1/map/status", "/api/v1/map/players", "/api/v1/command", "/api/v1/map/position", "/healthz", "/version", "/discord/interactions"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	}
	mux.HandleFunc("/radar/vendor/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/radar/vendor/installed.js" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	h := s.Wrap(mux)
	for _, tc := range []struct {
		method, path, cookie string
		want                 int
	}{
		{"GET", "/admin/calendar?tab=holidays", "", 303}, {"GET", "/admin/calendar?tab=holidays", "alice", 403},
		{"POST", "/admin/calendar?tab=holidays", "alice", 403}, {"POST", "/admin/calendar?tab=holidays", "admin", 403},
		{"GET", "/admin/calendar/holidays.js", "", 303}, {"GET", "/admin/calendar/holidays.js", "alice", 403}, {"GET", "/admin/calendar/holidays.js", "admin", 200},
		{"GET", "/admin/calendar", "", 303}, {"GET", "/admin/calendar", "alice", 403}, {"GET", "/admin/calendar", "admin", 200}, {"POST", "/admin/calendar", "admin", 403},
		{"GET", "/", "", 303}, {"GET", "/timer", "", 303},
		{"GET", "/calendar", "", 303}, {"GET", "/calendar/status", "", 303}, {"GET", "/calendar", "alice", 200}, {"GET", "/calendar/status", "bob", 403}, {"GET", "/calendar/calendar.js", "", 303}, {"GET", "/calendar/calendar.js", "bob", 403}, {"GET", "/calendar/calendar.js", "alice", 200}, {"GET", "/calendar/nope", "alice", 404}, {"POST", "/calendar/reset", "alice", 403}, {"POST", "/calendar/reset", "admin", 403}, {"GET", "/radar", "", 303}, {"GET", "/radar/admin", "", 303},
		{"GET", "/mobs", "", 303}, {"GET", "/admin", "", 303},
		{"GET", "/admin/discord", "", 303}, {"GET", "/account/mudlet", "", 303},
		{"GET", "/unknown", "", 303}, {"GET", "/radar/unknown", "", 303},
		{"GET", "/api/v1/map/status", "", 303}, {"GET", "/api/v1/map/players", "", 303},
		{"POST", "/admin", "", 303}, {"POST", "/radar/admin/update", "", 303},
		{"GET", "/timer", "expired", 303}, {"GET", "/timer", "disabled", 303},
		{"GET", "/timer", "deleted", 303}, {"GET", "/timer", "invalid", 303},
		{"GET", "/login", "", 200}, {"GET", "/ui/menu.css", "", 200},
		{"GET", "/healthz", "", 200}, {"GET", "/version", "", 200},
		{"POST", "/discord/interactions", "", 200},
		{"POST", "/api/v1/command", "", 401}, {"POST", "/api/v1/map/position", "", 401},
		{"GET", "/radar", "alice", 200}, {"GET", "/radar/", "alice", 200},
		{"GET", "/radar/menu.css", "alice", 200}, {"GET", "/api/v1/map/status", "alice", 200},
		{"GET", "/radar/vendor/installed.js", "alice", 200},
		{"GET", "/radar/vendor/missing.js", "alice", 404},
		{"GET", "/radar/vendor/", "alice", 404},
		{"GET", "/radar/vendor/installed.js", "bob", 403},
		{"GET", "/radar", "bob", 403}, {"GET", "/api/v1/map/players", "bob", 403},
		{"GET", "/timer", "alice", 403}, {"GET", "/radar/admin", "alice", 403},
		{"POST", "/radar/admin/update", "alice", 403}, {"POST", "/timer", "alice", 403},
		{"GET", "/admin", "alice", 403}, {"POST", "/admin", "alice", 403},
		{"GET", "/unknown", "alice", 404}, {"GET", "/radar/unknown", "bob", 404},
		{"GET", "/api/v1/map/unknown", "bob", 404}, {"GET", "/admin/unknown", "alice", 404},
		{"GET", "/mobs", "admin", 404}, {"GET", "/admin/mobs", "alice", 404},
		{"GET", "/admin/discord", "admin", 404}, {"GET", "/admin/discord", "alice", 404},
		{"GET", "/admin", "admin", 200}, {"GET", "/timer", "admin", 200},
		{"POST", "/timer", "admin", 403}, // CSRF/origin protection remains.
	} {
		t.Run(tc.method+" "+tc.path+" "+tc.cookie, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "https://example.test"+tc.path, nil)
			if tc.cookie != "" {
				r.AddCookie(&http.Cookie{Name: "arkadia_session", Value: tc.cookie})
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("want %d got %d: %s", tc.want, w.Code, w.Body)
			}
			if tc.want == 303 && w.Header().Get("Location") != "/login" {
				t.Fatal("wrong login redirect", w.Header())
			}
			if tc.want == 403 && !strings.Contains(w.Body.String(), "Forbidden") {
				t.Fatal("wrong denial body", w.Body)
			}
		})
	}
}

func TestPublicClocksWithoutModuleAccess(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "accounts.json"), "admin", "admin-password-1234", map[string]bool{"calendar": true}, true)
	if err != nil {
		t.Fatal(err)
	}
	s.World = func() ui.WorldStatus {
		return ui.WorldStatus{Clocks: [2]ui.RegionClock{{Name: "Ishtar"}, {Name: "Imperium"}}, BornAt: 100, NowMS: 200000, Darkness: 33}
	}
	s.users["bob"] = User{Name: "bob"}
	s.sessions[hash("bob")] = loginSession{"bob", "csrf", time.Now().Add(time.Hour)}
	h := s.Wrap(http.NotFoundHandler())
	call := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://example.test"+path, nil)
		r.AddCookie(&http.Cookie{Name: "arkadia_session", Value: "bob"})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	page := call("/")
	if body := page.Body.String(); page.Code != 200 || !strings.Contains(body, "33% świata") || strings.Contains(body, "/calendar") || strings.Contains(body, "Kalendarz") {
		t.Fatal("private menu or missing public summary")
	}
	if call("/ui/world.json").Code != 200 || call("/calendar/status").Code != 403 || call("/admin/calendar").Code != 403 {
		t.Fatal("public summary must not grant module access")
	}
	s.enabled["calendar"] = false
	if strings.Contains(call("/login").Body.String(), "data-world-strip") || call("/ui/world.json").Code != 404 {
		t.Fatal("disabled calendar data is public")
	}
}
