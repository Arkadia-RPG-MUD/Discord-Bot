package webui

import (
	"arkadia-bot/internal/buildinfo"
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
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
