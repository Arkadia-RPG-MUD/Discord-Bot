package webui

import (
	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/buildinfo"
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"arkadia-bot/internal/ui"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"strings"
	"time"
)

//go:embed index.html
var page string

type Handler struct {
	RadarEnabled                 bool
	Accounts                     *accounts.Store
	Router                       *core.Router
	Catalog                      *catalog.Catalog
	User, Password, Token, Guild string
	Zone                         *time.Location
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func (h Handler) Register(m *http.ServeMux) {
	m.HandleFunc("/ui/ui.css", ui.Asset)
	m.HandleFunc("/ui/menu.css", ui.Asset)
	m.HandleFunc("/ui/ui.js", ui.Asset)
	m.HandleFunc("/api/v1/command", h.api)
	if h.Accounts != nil {
		m.HandleFunc("/timer", h.web)
	} else {
		m.HandleFunc("/", h.web)
	}
}
func (h Handler) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "POST" {
		http.Error(w, `{"error":"POST required"}`, 405)
		return
	}
	if h.Accounts == nil && (h.Token == "" || !equal(r.Header.Get("Authorization"), "Bearer "+h.Token)) {
		http.Error(w, `{"error":"unauthorized"}`, 401)
		return
	}
	// Only authenticated registry scans and imports need a larger body.
	limit := int64(16384)
	batch := r.Header.Get("X-Arkadia-Batch")
	if batch != "" {
		u, ok := accounts.Principal(r)
		if !ok || h.Accounts == nil || (batch != "lg" && batch != "bp") || !h.Accounts.Can(u, batch) {
			http.NotFound(w, r)
			return
		}
		limit = 512 << 10
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	var req core.Request
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(&req); e != nil {
		http.Error(w, `{"error":"invalid JSON"}`, 400)
		return
	}
	if d.Decode(new(any)) != io.EOF {
		http.Error(w, `{"error":"invalid JSON"}`, 400)
		return
	}
	if batch != "" && (req.Module != batch || (req.Command != "import" && req.Command != "scan")) {
		http.Error(w, "invalid batch", 400)
		return
	}
	req.Actor = "mudlet/api"
	if h.Accounts != nil {
		u, ok := accounts.Principal(r)
		if !ok || !h.Accounts.Can(u, req.Module) {
			http.NotFound(w, r)
			return
		}
		req.Actor = "api/" + u.Name
	}
	if req.Module == "info" && req.Command == "modules" {
		u, _ := accounts.Principal(r)
		modules := []string{}
		for _, module := range accounts.Modules {
			if (h.Accounts != nil && h.Accounts.Can(u, module)) || (h.Accounts == nil && (module == "timer" || (module == "map" && h.RadarEnabled))) {
				modules = append(modules, module)
			}
		}
		result := map[string]any{"modules": modules}
		if r.Header.Get("X-Arkadia-Errors") == "json-v1" {
			result["version"] = buildinfo.Version()
			if u.Name != "" {
				result["account"] = u.Name
				result["admin"] = u.Admin
			}
		}
		_ = json.NewEncoder(w).Encode(result)
		return
	}
	if req.Module == "info" && req.Command == "help" {
		u, _ := accounts.Principal(r)
		help, ok := mudletHelp(req.Params["module"], func(module string) bool {
			if h.Accounts != nil {
				return h.Accounts.Can(u, module)
			}
			return module == "timer" || (module == "map" && h.RadarEnabled)
		})
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(help)
		return
	}
	v, e := h.Router.Execute(r.Context(), req)
	if e != nil {
		if core.WriteDiagnostic(w, r, http.StatusBadRequest, "command_failed", e.Error()) {
			return
		}
		w.WriteHeader(400)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": e.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}
func (h Handler) web(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/timer" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", ui.Policy)
	u, p, ok := r.BasicAuth()
	principal, accountOK := accounts.Principal(r)
	if h.Accounts != nil {
		if !accountOK {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if !h.Accounts.Can(principal, "timer") {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		u = principal.Name
	} else if !ok || !equal(u, h.User) || !equal(p, h.Password) || h.Password == "" {
		w.Header().Set("WWW-Authenticate", `Basic realm="Arkadia"`)
		http.Error(w, "Wymagane logowanie", 401)
		return
	}
	base := "/"
	if h.Accounts != nil {
		base = "/timer"
	}
	var errText string
	var keyEdit *catalog.Entry
	view := r.URL.Query().Get("view")
	if r.Method == "POST" {
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" || r.Header.Get("Sec-Fetch-Site") == "same-site" {
			http.Error(w, "Cross-origin POST", 403)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "https://"+r.Host && origin != "http://"+r.Host {
			http.Error(w, "Invalid Origin", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
		if e := r.ParseForm(); e != nil {
			http.Error(w, "invalid form", 400)
			return
		}
		params := map[string]string{}
		for k, v := range r.PostForm {
			if k != "command" && len(v) > 0 {
				params[k] = v[0]
			}
		}
		if r.PostForm.Get("command") == "key_update" {
			view = "keys"
			if params["return_view"] == "active" {
				view = ""
			}
			if h.Catalog == nil {
				http.Error(w, "katalog niedostępny", 503)
				return
			}
			fields := catalog.Entry{Name: params["name"], Kind: "key", LocationID: params["location_id"], Region: params["region"], Description: params["description"]}
			e := h.Catalog.UpdateKey(params["name"], params["revision"], fields)
			if e == nil {
				destination := base
				if view == "keys" {
					destination += "?view=keys"
				}
				http.Redirect(w, r, destination, 303)
				return
			}
			errText = e.Error()
			// Reopen the current saved record, rather than overwriting a newer edit.
			if current, err := h.Catalog.Resolve(params["name"], "key"); err == nil {
				keyEdit = &current
			}
		} else {
			_, e := h.Router.Execute(r.Context(), core.Request{Module: "timer", Command: r.PostForm.Get("command"), Params: params, Actor: "www/" + u})
			if e == nil {
				http.Redirect(w, r, base, 303)
				return
			}
			errText = e.Error()
		}
	} else if r.Method != "GET" {
		http.Error(w, "method not allowed", 405)
		return
	}
	status := "active"
	if r.URL.Query().Get("view") == "archive" {
		status = "archive"
	}
	v, e := h.Router.Execute(r.Context(), core.Request{Module: "timer", Command: "list", Params: map[string]string{"status": status}})
	if e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	var keys []catalog.Entry
	if view == "keys" {
		if x, err := h.Router.Execute(r.Context(), core.Request{Module: "timer", Command: "keys"}); err == nil {
			keys = x.([]catalog.Entry)
		} else {
			errText = err.Error()
		}
	}
	if view == "keys" && h.Catalog != nil && r.Method == "GET" {
		if name := r.URL.Query().Get("key_edit"); name != "" {
			if e, err := h.Catalog.Resolve(name, "key"); err == nil {
				keyEdit = &e
			} else {
				errText = err.Error()
			}
		}
	}
	var edit *timer.View
	if id := r.URL.Query().Get("edit"); id != "" {
		v, e := h.Router.Execute(r.Context(), core.Request{Module: "timer", Command: "show", Params: map[string]string{"id": id}})
		if e == nil {
			i := v.(timer.View)
			edit = &i
		} else {
			errText = e.Error()
		}
	}
	keyByName := map[string]catalog.Entry{}
	if h.Catalog != nil && view != "keys" {
		for _, item := range v.([]timer.View) {
			if item.Kind == "key" && item.Status == "active" {
				if entry, err := h.Catalog.Resolve(item.Name, "key"); err == nil {
					keyByName[item.Name] = entry
				}
			}
		}
	}
	t := template.Must(template.New("page").Funcs(template.FuncMap{"date": func(t time.Time) string { return t.In(h.Zone).Format("2006-01-02 15:04") }, "exact": func(t time.Time) string { return t.In(h.Zone).Format(time.RFC3339) }, "join": func(a []string) string { return strings.Join(a, ", ") }}).Parse(page))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	menu := ui.Menu(r)
	if h.Accounts == nil {
		menu = ui.Menu(r, ui.Navigation{Legacy: true, Timer: true, Radar: h.RadarEnabled})
	}
	_ = t.Execute(w, struct {
		Guild, Error          string
		Items                 []timer.View
		Edit                  *timer.View
		View                  string
		Keys                  []catalog.Entry
		KeyEdit               *catalog.Entry
		KeyByName             map[string]catalog.Entry
		RadarEnabled          bool
		Base, CSRF            string
		AccountMode           bool
		Menu                  template.HTML
	}{h.Guild, errText, v.([]timer.View), edit, view, keys, keyEdit, keyByName, h.RadarEnabled && (h.Accounts == nil || h.Accounts.Can(principal, "map")), base, accounts.CSRF(r), h.Accounts != nil, menu})
}
