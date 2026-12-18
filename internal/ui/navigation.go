package ui

import (
	"bytes"
	"context"
	"html/template"
	"net/http"
	"strings"

	"arkadia-bot/internal/buildinfo"
)

// Navigation describes only the pages that the current visitor may access.
// Account middleware builds it from the authenticated user's permissions.
type Navigation struct {
	Name, Character, CSRF               string
	Timer, Radar, Mob, Calendar, LG, BP bool
	Admin, Discord                      bool
	Legacy                              bool
	MapAdmin                            bool // Legacy Basic Auth map administration.
}

type navigationKey struct{}

func WithNavigation(r *http.Request, n Navigation) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), navigationKey{}, n))
}

type menuLink struct {
	URL, Label string
	Current    bool
}

type menuData struct {
	Navigation
	Version             string
	AccountCurrent      bool
	Primary, AdminLinks []menuLink
}

var menuTemplate = template.Must(template.New("menu").Parse(`<div class="app-menu"><div class="app-menu-top"><div class="app-brand"><strong>Arkadia Bot</strong><small>{{.Version}}</small></div>{{if not .Legacy}}<div class="app-session"><div class="app-identity"><strong>{{.Name}}</strong>{{if .Character}}<small>{{.Character}}</small>{{end}}</div><a class="app-account" href="/account"{{if .AccountCurrent}} aria-current="page"{{end}}>Moje konto</a><form method="post" action="/logout"><input type="hidden" name="csrf" value="{{.CSRF}}"><button type="submit" class="app-logout">Wyloguj</button></form></div>{{end}}</div><nav class="app-links" aria-label="Menu główne">{{range .Primary}}<a href="{{.URL}}"{{if .Current}} aria-current="page"{{end}}>{{.Label}}</a>{{end}}</nav>{{if .AdminLinks}}<div class="app-admin"><span class="app-admin-label">Administracja</span><nav class="app-links" aria-label="Administracja">{{range .AdminLinks}}<a href="{{.URL}}"{{if .Current}} aria-current="page"{{end}}>{{.Label}}</a>{{end}}</nav></div>{{end}}</div>`))

// The public status precedes the menu on every HTML page.
// Legacy Basic Auth handlers may provide a limited navigation without account
// links; no anonymous login page gets a menu.
func Menu(r *http.Request, fallback ...Navigation) template.HTML {
	n, ok := r.Context().Value(navigationKey{}).(Navigation)
	if !ok {
		if len(fallback) == 0 {
			return worldBar(r)
		}
		n = fallback[0]
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}
	d := menuData{Navigation: n, Version: buildinfo.Version(), AccountCurrent: path == "/account"}
	link := func(url, label string) menuLink {
		return menuLink{url, label, path == url}
	}
	timerURL := "/timer"
	if n.Legacy {
		timerURL = "/"
	} else {
		d.Primary = append(d.Primary, link("/", "Start"))
	}
	if n.Timer {
		d.Primary = append(d.Primary, link(timerURL, "Klucze i magia"))
	}
	if n.Radar {
		d.Primary = append(d.Primary, link("/radar", "Radar"))
	}
	if n.Mob {
		d.Primary = append(d.Primary, link("/mobs", "Mob Tracker"))
	}
	if n.LG {
		d.Primary = append(d.Primary, link("/lg", "Listy gończe"))
	}
	if n.BP {
		d.Primary = append(d.Primary, link("/bp", "Baza postaci"))
	}
	if n.Calendar {
		d.Primary = append(d.Primary, link("/calendar", "Kalendarz"))
	}
	if n.Admin && !n.Legacy {
		d.AdminLinks = append(d.AdminLinks, link("/admin", "Użytkownicy"))
		if n.Calendar {
			d.AdminLinks = append(d.AdminLinks, link("/admin/calendar", "Ustawienia kalendarza"))
		}
		if n.Discord {
			d.AdminLinks = append(d.AdminLinks, link("/admin/discord", "Discord"))
		}
		if n.Mob {
			d.AdminLinks = append(d.AdminLinks, link("/admin/mobs", "Zarządzanie mobami"))
		}
	}
	if n.Radar && (n.Admin || n.Legacy && n.MapAdmin) {
		d.AdminLinks = append(d.AdminLinks, link("/radar/admin", "Zarządzanie mapą"))
	}
	var b bytes.Buffer
	b.WriteString(string(worldBar(r)))
	if err := menuTemplate.Execute(&b, d); err != nil {
		return ""
	}
	// All variable values were escaped by html/template above.
	return template.HTML(b.String())
}
