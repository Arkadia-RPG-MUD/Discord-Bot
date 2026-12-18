package registry

import (
	"bytes"
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/ui"
)

//go:embed registry.html
var html string
var view = template.Must(template.New("registry").Parse(html))

type screen struct {
	Result
	Menu                                  template.HTML
	CSRF, Filter, Title, Prev, Next, Path string
	LG, Admin, Archive, CanAdd            bool
	Revision                              int
	Guilds                                []string
	Zone                                  *time.Location
}

func (s *Service) web(w http.ResponseWriter, r *http.Request) {
	u, ok := accounts.Principal(r)
	lg := r.URL.Path == "/lg"
	if !ok || !u.Can(r.URL.Path[1:]) || (!lg && !s.bp) || (lg && !s.lg) {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.Method == http.MethodPost {
		f := r.PostForm // parsed and checked (including Origin and CSRF) by accounts
		if !u.Admin && (!lg || f.Get("action") != "assign" || f.Get("add_bp") != "") {
			http.Error(w, "Forbidden", 403)
			return
		}
		if err := s.change(lg, f); err != nil {
			status := 400
			if errors.Is(err, errStale) {
				status = 409
			}
			if errors.Is(err, errSave) {
				status = 500
			}
			http.Error(w, err.Error(), status)
			return
		}
		http.Redirect(w, r, r.URL.Path+"?"+r.URL.Query().Encode(), http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", 405)
		return
	}
	v := s.read()
	q := r.URL.Query()
	d := screen{Path: r.URL.Path, Menu: ui.Menu(r), CSRF: accounts.CSRF(r), Admin: u.Admin, CanAdd: u.Admin && s.bp, LG: lg, Archive: !lg && u.Admin && q.Get("archive") == "1", Filter: q.Get("q"), Guilds: guilds, Zone: s.zone, Revision: v.BP, Title: "Baza postaci"}
	if lg {
		d.Title = "Listy gończe"
		d.Revision = v.LG
	}
	d.Result = v.search(r.URL.Path[1:], d.Filter, number(q.Get("page"), 1), 25, d.Archive)
	link := func(i int) string { q.Set("page", strconv.Itoa(i)); return d.Path + "?" + q.Encode() }
	if d.Page > 1 {
		d.Prev = link(d.Page - 1)
	}
	if d.Page < d.Pages {
		d.Next = link(d.Page + 1)
	}
	var b bytes.Buffer
	if err := view.Execute(&b, d); err != nil {
		http.Error(w, "Błąd wyświetlania danych", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", ui.Policy)
	w.Write(b.Bytes())
}
func (s *Service) change(lg bool, f url.Values) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.current.state
	rev := number(f.Get("revision"), 0)
	if lg && rev != n.LG || !lg && rev != n.BP {
		return errStale
	}
	action := f.Get("action")
	if !lg {
		id := number(f.Get("id"), 0)
		p := Profile{Identity{f.Get("name"), f.Get("short")}, f.Get("title"), f.Get("guild")}
		if action != "save" && action != "archive" {
			return errors.New("Nieznana operacja.")
		}
		if _, err := n.edit(id, p, action == "archive"); err != nil {
			return err
		}
	} else {
		i := n.findRoom(Source{Room: number(f.Get("room"), 0)})
		if i < 0 {
			return errStale
		}
		n.Posters = slices.Clone(n.Posters)
		switch action {
		case "remove":
			if f.Get("confirm") != "yes" {
				return errors.New("Potwierdź usunięcie listu.")
			}
			n.Posters = slices.Delete(n.Posters, i, i+1)
			n.LastRemoval = n.LG + 1
		case "assign":
			if err := n.assign(i, f, s.bp); err != nil {
				return err
			}
		default:
			return errors.New("Nieznana operacja.")
		}
	}
	n.LG++
	return s.save(n)
}
func (n *state) assign(i int, f url.Values, bp bool) error {
	items := n.Posters[i].Entries
	j := slices.IndexFunc(items, func(e Entry) bool { return e.Description == f.Get("description") })
	if j < 0 {
		return errStale
	}
	e := items[j]
	name := strings.TrimSpace(f.Get("custom"))
	if name == "" {
		name = strings.TrimSpace(f.Get("choice"))
	}
	e.PersonID = 0
	e.Manual = ""
	if name != "" {
		p := Profile{Identity: Identity{name, e.Description}}
		if !p.prepare() {
			return errors.New("Podaj jedno imię bez tytułu.")
		}
		for _, person := range n.People {
			if !person.Archived && person.key() == p.key() {
				e.PersonID = person.ID
				break
			}
		}
		if e.PersonID == 0 {
			if f.Get("add_bp") == "on" && bp {
				id, err := n.edit(0, p, false)
				if err != nil {
					return err
				}
				e.PersonID = id
			} else {
				e.Manual = p.Name
			}
		}
	} else if f.Get("add_bp") == "on" {
		return errors.New("Wybierz lub wpisz imię.")
	}
	n.Posters[i].Entries = slices.Clone(n.Posters[i].Entries)
	n.Posters[i].Entries[j] = e
	return nil
}
