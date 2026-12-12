package webui

import (
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"net/http"
	"net/http/httptest"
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
