package ui

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMenuCurrentPage(t *testing.T) {
	n := Navigation{Name: "alice", Character: "Aria <x>", CSRF: "session-csrf", Timer: true, Radar: true, Mob: true, Admin: true, Discord: true}
	for _, tc := range []struct{ path, link string }{
		{"/", "/"}, {"/timer?view=keys", "/timer"}, {"/timer?view=archive", "/timer"},
		{"/radar", "/radar"}, {"/radar/", "/radar"}, {"/mobs?q=wolf", "/mobs"},
		{"/account", "/account"}, {"/admin", "/admin"}, {"/admin/discord", "/admin/discord"},
		{"/admin/mobs", "/admin/mobs"}, {"/radar/admin", "/radar/admin"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := WithNavigation(httptest.NewRequest("GET", tc.path, nil), n)
			html := string(Menu(r))
			if strings.Count(html, `aria-current="page"`) != 1 || !strings.Contains(html, `href="`+tc.link+`" aria-current="page"`) {
				t.Fatal("incorrect active link", html)
			}
			for _, link := range []string{"/", "/timer", "/radar", "/mobs", "/account", "/admin", "/admin/discord", "/admin/mobs", "/radar/admin"} {
				if !strings.Contains(html, `href="`+link+`"`) {
					t.Fatalf("missing link %s", link)
				}
			}
			if !strings.Contains(html, "Aria &lt;x&gt;") || !strings.Contains(html, `method="post" action="/logout"`) || !strings.Contains(html, `name="csrf" value="session-csrf"`) {
				t.Fatal("identity escaping or logout", html)
			}
		})
	}
}

func TestMenuPermissions(t *testing.T) {
	for _, tc := range []struct {
		name string
		n Navigation
		hidden []string
	}{
		{"mob only", Navigation{Mob: true}, []string{"/timer", "/radar", "/admin", "/admin/discord", "/admin/mobs", "/radar/admin"}},
		{"admin disabled modules", Navigation{Admin: true, Timer: true}, []string{"/radar", "/mobs", "/admin/discord", "/admin/mobs", "/radar/admin"}},
		{"no modules", Navigation{}, []string{"/timer", "/radar", "/mobs", "/admin", "/admin/discord", "/admin/mobs", "/radar/admin"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			html := string(Menu(WithNavigation(httptest.NewRequest("GET", "/", nil), tc.n)))
			for _, link := range tc.hidden {
				if strings.Contains(html, `href="`+link+`"`) {
					t.Fatalf("unauthorized link %s: %s", link, html)
				}
			}
		})
	}
	r := httptest.NewRequest("GET", "/login", nil)
	if Menu(r) != "" {
		t.Fatal("login menu must be absent")
	}
	r = httptest.NewRequest("GET", "/", nil)
	html := string(Menu(r, Navigation{Legacy: true, Timer: true}))
	if !strings.Contains(html, `href="/" aria-current="page"`) || strings.Contains(html, "/account") || strings.Contains(html, "/logout") {
		t.Fatal("legacy menu must not expose unsupported account routes", html)
	}
}
