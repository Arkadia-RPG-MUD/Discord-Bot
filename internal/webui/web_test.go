package webui

import (
	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/buildinfo"
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAPIAndWeb(t *testing.T) {
	store, _ := timer.Open(filepath.Join(t.TempDir(), "db.json"))
	r := core.New()
	r.Register(&timer.Service{Store: store, Config: timer.Config{Guild: "OHM", Zone: time.UTC, KeyHours: 120, MagicHours: 120}, Now: time.Now})
	m := http.NewServeMux()
	Handler{Router: r, User: "a", Password: "p", Token: "t", Guild: "OHM", Zone: time.UTC}.Register(m)
	do := func(req *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		return w
	}
	if w := do(httptest.NewRequest("GET", "/", nil)); w.Code != 401 {
		t.Fatal(w.Code)
	}
	raw := `{"module":"timer","command":"add","params":{"kind":"key","name":"Klucz testowy"}}`
	req := httptest.NewRequest("POST", "/api/v1/command", strings.NewReader(raw))
	req.Header.Set("Authorization", "Bearer t")
	if w := do(req); w.Code != 200 || !strings.Contains(w.Body.String(), "expires_at") {
		t.Fatal(w.Code, w.Body.String())
	}
	req = httptest.NewRequest("GET", "/?edit="+store.List()[0].ID, nil)
	req.SetBasicAuth("a", "p")
	if w := do(req); w.Code != 200 || !strings.Contains(w.Body.String(), "Klucz testowy") || !strings.Contains(w.Body.String(), "Usuń") {
		t.Fatal(w.Code, w.Body.String())
	}
	req = httptest.NewRequest("POST", "/", strings.NewReader("command=delete&id="+store.List()[0].ID))
	req.SetBasicAuth("a", "p")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if w := do(req); w.Code != 403 {
		t.Fatal(w.Code)
	}
	req = httptest.NewRequest("POST", "/", strings.NewReader("command=delete&id="+store.List()[0].ID))
	req.SetBasicAuth("a", "p")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.com")
	if w := do(req); w.Code != 303 || len(store.List()) != 1 || !store.List()[0].Archived {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestCatalogEditorWebOnly(t *testing.T) {
	dir := t.TempDir()
	c, err := catalog.Load("")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "keys.json")
	if err = c.OpenKeys(path); err != nil {
		t.Fatal(err)
	}
	store, _ := timer.Open(filepath.Join(dir, "db.json"))
	r := core.New()
	r.Register(&timer.Service{Store: store, Catalog: c, Config: timer.Config{Guild: "WKS", KeyHours: 120, Zone: time.UTC}, Now: time.Now})
	m := http.NewServeMux()
	Handler{Router: r, Catalog: c, User: "a", Password: "p", Token: "t", Zone: time.UTC}.Register(m)
	do := func(req *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		return w
	}
	req := httptest.NewRequest("GET", "/?view=keys&key_edit=zloty+klucz", nil)
	req.SetBasicAuth("a", "p")
	if w := do(req); w.Code != 200 || !strings.Contains(w.Body.String(), "Zapisz katalog") {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, tc := range []struct{ name, selected string }{
		{"zloty+klucz", `<option value="Ishtar" selected>Ishtar</option>`},
		{"szklany+klucz", `<option value="Imperium/Ishtar" selected>Bez zmiany (Imperium/Ishtar)</option>`},
	} {
		req := httptest.NewRequest("GET", "/?view=keys&key_edit="+tc.name, nil)
		req.SetBasicAuth("a", "p")
		w := do(req)
		if strings.Contains(w.Body.String(), "Przeznaczenie") || strings.Contains(w.Body.String(), "Opis z katalogu") || strings.Contains(w.Body.String(), `name="use_description"`) {
			t.Fatal("obsolete field visible")
		}
		for _, want := range []string{`<th>Opis</th>`, `<label>Opis<textarea`, `<select name="region">`, `value="Ishtar"`, `value="Imperium"`, tc.selected} {
			if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
				t.Fatalf("missing %q: %s", want, w.Body.String())
			}
		}
	}
	e, _ := c.Resolve("zloty klucz", "key")
	params := url.Values{"command": {"key_update"}, "name": {"zloty klucz"}, "revision": {e.Revision()}, "location_id": {"12345"}, "region": {"Ishtar"}, "description": {"Brokilon"}}
	post := func(auth, origin bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/?view=keys", strings.NewReader(params.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if auth {
			req.SetBasicAuth("a", "p")
		}
		if origin {
			req.Header.Set("Origin", "http://example.com")
		}
		return do(req)
	}
	if w := post(false, true); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := post(true, false); w.Code != 403 {
		t.Fatal(w.Code)
	}
	req = httptest.NewRequest("POST", "/api/v1/command", strings.NewReader(`{"module":"timer","command":"key_update","params":{"name":"zloty klucz","location_id":"12345"}}`))
	req.Header.Set("Authorization", "Bearer t")
	if w := do(req); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	if v, _ := c.Resolve("zloty klucz", "key"); v.LocationID != "" {
		t.Fatal(v)
	}
	added, err := r.Execute(context.Background(), core.Request{Module: "timer", Command: "add", Params: map[string]string{"name": "zloty klucz"}})
	if err != nil {
		t.Fatal(err)
	}
	id := added.(timer.View).ID
	if w := post(true, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	v, err := r.Execute(context.Background(), core.Request{Module: "timer", Command: "show", Params: map[string]string{"id": id}})
	if err != nil || v.(timer.View).UseLocationID != "12345" || v.(timer.View).Description != "Brokilon" {
		t.Fatal(v, err)
	}
	params.Set("location_id", "12346")
	if w := post(true, true); !strings.Contains(w.Body.String(), "katalog zmienił się") {
		t.Fatal(w.Code, w.Body.String())
	}
	reload, _ := catalog.Load("")
	if err = reload.LoadKeys(path); err != nil {
		t.Fatal(err)
	}
	saved, _ := reload.Resolve("zloty klucz", "key")
	if saved.LocationID != "12345" || saved.Description != "Brokilon" || saved.UseDescription != "" || len(reload.Search("", "key", 1000)) != 64 {
		t.Fatal(saved)
	}
	params.Set("revision", saved.Revision())
	params.Set("location_id", "invalid")
	if w := post(true, true); !strings.Contains(w.Body.String(), "dodatnią liczbą") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestRunningVersion(t *testing.T) {
	store, _ := timer.Open(filepath.Join(t.TempDir(), "db.json"))
	r := core.New()
	r.Register(buildinfo.Service{})
	r.Register(&timer.Service{Store: store, Config: timer.Config{Guild: "WKS", Zone: time.UTC, KeyHours: 120, MagicHours: 120}, Now: time.Now})
	m := http.NewServeMux()
	Handler{Router: r, User: "a", Password: "p", Token: "t", Zone: time.UTC}.Register(m)
	req := httptest.NewRequest("GET", "/", nil)
	req.SetBasicAuth("a", "p")
	w := httptest.NewRecorder()
	m.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), buildinfo.Version()) || !strings.Contains(w.Body.String(), "Radar wyłączony") {
		t.Fatal(w.Code, w.Body.String())
	}
	req = httptest.NewRequest("POST", "/api/v1/command", strings.NewReader(`{"module":"info","command":"version","params":{}}`))
	req.Header.Set("Authorization", "Bearer t")
	w = httptest.NewRecorder()
	m.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), buildinfo.Version()) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestMudletHelpScopes(t *testing.T) {
	help, ok := mudletHelp("", func(m string) bool { return m == "mob" })
	if !ok || !strings.Contains(help, "/mob [RODZAJ]") || !strings.Contains(help, "/mob delay [ms]") ||
		!strings.Contains(help, "/bot mob stats") || strings.Contains(help, "Timer") || strings.Contains(help, "Radar") {
		t.Fatal(help)
	}
	if _, ok := mudletHelp("timer", func(string) bool { return false }); ok {
		t.Fatal("hidden module exposed")
	}
	help, ok = mudletHelp("timer", func(m string) bool { return m == "timer" })
	if !ok || !strings.Contains(help, "/bot timer list") || strings.Contains(help, "/bot config") || strings.Contains(help, "/mob") {
		t.Fatal(help)
	}
	m := http.NewServeMux()
	Handler{Token: "secret", RadarEnabled: true}.Register(m)
	for _, tc := range []struct {
		token string
		code  int
	}{{"", 401}, {"secret", 200}} {
		req := httptest.NewRequest("POST", "/api/v1/command", strings.NewReader(`{"module":"info","command":"help","params":{"module":"map"}}`))
		if tc.token != "" {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		if w.Code != tc.code || (tc.code == 200 && !strings.Contains(w.Body.String(), "/radar [on|off|status|help]")) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestMudletHelpAccountMiddleware(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.json")
	token := strings.Repeat("a", 64)
	u := accounts.User{Name: "player", Salt: strings.Repeat("0", 32), PasswordHash: strings.Repeat("0", 64), Modules: []string{"mob", "map"}, Tokens: []accounts.Token{{Hash: fmt.Sprintf("%x", sha256.Sum256([]byte(token)))}}}
	admin := accounts.User{Name: "admin", Admin: true, Salt: u.Salt, PasswordHash: u.PasswordHash}
	if err := accounts.AtomicJSON(path, map[string]accounts.User{"admin": admin, "player": u}); err != nil {
		t.Fatal(err)
	}
	store, err := accounts.Open(path, "", "", map[string]bool{"timer": true, "map": false, "mob": true}, true)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Handler{Accounts: store}.Register(mux)
	h := store.Wrap(mux)
	for _, tc := range []struct {
		target string
		token  string
		code   int
	}{{"", token, 200}, {"mob", token, 200}, {"map", token, 404}, {"timer", token, 404}, {"", "", 401}} {
		r := httptest.NewRequest("POST", "/api/v1/command", strings.NewReader(fmt.Sprintf(`{"module":"info","command":"help","params":{"module":%q}}`, tc.target)))
		if tc.token != "" {
			r.Header.Set("Authorization", "Bearer "+tc.token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code, w.Body.String())
		}
		if w.Code == 200 && (!strings.Contains(w.Body.String(), "Mob Tracker") || strings.Contains(w.Body.String(), "/bot timer") || strings.Contains(w.Body.String(), "/bot map")) {
			t.Fatal(w.Body.String())
		}
	}
	for _, tc := range []struct {
		token string
		code  int
	}{{token, 200}, {"", 401}} {
		r := httptest.NewRequest("POST", "/api/v1/command?startup=test", strings.NewReader(`{"module":"info","command":"modules","params":{"status":"active"}}`))
		if tc.token != "" {
			r.Header.Set("Authorization", "Bearer "+tc.token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code || (tc.code == 200 && strings.TrimSpace(w.Body.String()) != `{"modules":["mob"]}`) {
			t.Fatal(w.Code, w.Body.String())
		}
	}

	req := httptest.NewRequest("POST", "/api/v1/command", strings.NewReader(`{"module":"info","command":"modules","params":{"status":"active"}}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Arkadia-Errors", "json-v1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"account":"player"`) || !strings.Contains(w.Body.String(), `"modules":["mob"]`) || !strings.Contains(w.Body.String(), buildinfo.Version()) {
		t.Fatal("missing authorized diagnostic identity", w.Code, w.Body)
	}

}

func TestActiveCatalogInlineEditor(t *testing.T) {
	dir := t.TempDir()
	c, err := catalog.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if err = c.OpenKeys(filepath.Join(dir, "keys.json")); err != nil {
		t.Fatal(err)
	}
	store, err := timer.Open(filepath.Join(dir, "timers.json"))
	if err != nil {
		t.Fatal(err)
	}
	r := core.New()
	r.Register(&timer.Service{Store: store, Catalog: c, Config: timer.Config{Guild: "WKS", Zone: time.UTC, KeyHours: 120}, Now: time.Now})
	v, err := r.Execute(context.Background(), core.Request{Module: "timer", Command: "add", Params: map[string]string{"name": "zloty klucz"}})
	if err != nil {
		t.Fatal(err)
	}
	id := v.(timer.View).ID
	mux := http.NewServeMux()
	Handler{Router: r, Catalog: c, User: "a", Password: "p", Zone: time.UTC}.Register(mux)
	call := func(method, path string, params url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(params.Encode()))
		req.SetBasicAuth("a", "p")
		req.Header.Set("Origin", "http://example.com")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	w := call("GET", "/?edit="+id, nil)
	for _, want := range []string{`data-open="item-` + id + `"`, `name="return_view" value="active"`, `Opis i miejsce użycia klucza`, `</html>`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("missing %q", want)
		}
	}
	e, _ := c.Resolve("zloty klucz", "key")
	params := url.Values{"command": {"key_update"}, "name": {"zloty klucz"}, "revision": {e.Revision()}, "description": {"Nowy opis testowy"}, "location_id": {"42"}, "region": {"Ishtar"}, "return_view": {"active"}}
	w = call("POST", "/", params)
	if w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}
	w = call("GET", "/", nil)
	if !strings.Contains(w.Body.String(), "Nowy opis testowy") || !strings.Contains(w.Body.String(), "loc=42") || !strings.Contains(w.Body.String(), "</html>") {
		t.Fatal(w.Body.String())
	}
	// stale catalog revision cannot overwrite the saved change.
	params.Set("description", "stale")
	w = call("POST", "/", params)
	if !strings.Contains(w.Body.String(), "katalog zmienił się") {
		t.Fatal(w.Code, w.Body.String())
	}
	e, _ = c.Resolve("zloty klucz", "key")
	if e.Description != "Nowy opis testowy" {
		t.Fatal(e)
	}
}

func TestMudletDiagnosticCommandError(t *testing.T) {
	store, err := timer.Open(filepath.Join(t.TempDir(), "timers.json"))
	if err != nil {
		t.Fatal(err)
	}
	router := core.New()
	router.Register(&timer.Service{Store: store, Config: timer.Config{Guild: "WKS", Zone: time.UTC}, Now: time.Now})
	mux := http.NewServeMux()
	Handler{Router: router, Token: "test-secret", Zone: time.UTC}.Register(mux)
	for _, tc := range []struct {
		token, mode string
		status      int
	}{
		{"test-secret", "", 400},
		{"test-secret", "json-v1", 200},
		{"invalid-token", "json-v1", 401},
	} {
		req := httptest.NewRequest("POST", "/api/v1/command", strings.NewReader(`{"module":"timer","command":"show","params":{"id":"missing"}}`))
		req.Header.Set("Authorization", "Bearer "+tc.token)
		req.Header.Set("X-Arkadia-Errors", tc.mode)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatal(w.Code, w.Body)
		}
		if tc.status == 200 && (!strings.Contains(w.Body.String(), "nie znaleziono przedmiotu") || !strings.Contains(w.Body.String(), `"http_status":400`) || !strings.Contains(w.Body.String(), `"code":"command_failed"`)) {
			t.Fatal("missing error details", w.Body)
		}
	}
}

func TestKeyDoneWeb(t *testing.T) {
	store,err:=timer.Open(filepath.Join(t.TempDir(),"timers.json"))
	if err!=nil { t.Fatal(err) }
	r:=core.New()
	r.Register(&timer.Service{Store:store,Config:timer.Config{Guild:"WKS",KeyHours:120,MagicHours:120,Zone:time.UTC},Now:time.Now})
	var id string
	for _,kind:=range []string{"key","magic"} {
		v,err:=r.Execute(context.Background(),core.Request{Module:"timer",Command:"add",Params:map[string]string{"kind":kind,"name":kind}})
		if err!=nil { t.Fatal(err) }
		if kind=="key" { id=v.(timer.View).ID }
	}
	mux:=http.NewServeMux()
	Handler{Router:r,User:"a",Password:"p",Token:"t",Guild:"WKS",Zone:time.UTC}.Register(mux)
	request:=func(method,path,body string)*httptest.ResponseRecorder {
		req:=httptest.NewRequest(method,path,strings.NewReader(body))
		req.SetBasicAuth("a","p")
		req.Header.Set("Content-Type","application/x-www-form-urlencoded")
		req.Header.Set("Origin","http://example.com")
		w:=httptest.NewRecorder()
		mux.ServeHTTP(w,req)
		return w
	}
	if body:=request("GET","/","").Body.String();strings.Count(body,`value="done"`)!=1 { t.Fatal(body) }
	if w:=request("POST","/","command=done&id="+id+"&version=1"); w.Code!=303 { t.Fatal(w.Code,w.Body.String()) }
	if body:=request("GET","/","").Body.String();strings.Contains(body,`value="done"`) { t.Fatal(body) }
	if body:=request("GET","/?view=archive","").Body.String();!strings.Contains(body,"Zrobiony") || strings.Contains(body,`value="done"`) { t.Fatal(body) }
}
