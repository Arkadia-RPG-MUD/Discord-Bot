package discord

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSignedInteractions(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	r := core.New()
	s, _ := timer.Open(filepath.Join(t.TempDir(), "db.json"))
	r.Register(&timer.Service{Store: s, Config: timer.Config{Guild: "OHM", KeyHours: 120, MagicHours: 120, Zone: time.UTC}, Now: time.Now})
	h := Handler{Router: r, PublicKey: pub, Guild: "g", Roles: map[string]bool{"r": true}, Zone: time.UTC}
	send := func(body string, signed bool) (int, M) {
		t.Helper()
		req := httptest.NewRequest("POST", "/discord/interactions", strings.NewReader(body))
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		req.Header.Set("X-Signature-Timestamp", ts)
		if signed {
			req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(ed25519.Sign(priv, []byte(ts+body))))
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var out M
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if code, _ := send(`{"type":1}`, false); code != 401 {
		t.Fatal(code)
	}
	if code, out := send(`{"type":1}`, true); code != 200 || out["type"] != float64(1) {
		t.Fatal(code, out)
	}
	body := `{"type":2,"guild_id":"g","member":{"roles":["r"],"user":{"id":"u"}},"data":{"name":"bot","options":[{"name":"timer","options":[{"name":"add","options":[{"name":"kind","value":"magic"},{"name":"name","value":"Amulet"}]}]}]}}`
	if _, out := send(strings.Replace(body, `["r"]`, `["wrong"]`, 1), true); len(s.List()) != 0 || out["type"] != float64(4) {
		t.Fatal(out)
	}
	if _, out := send(body, true); len(s.List()) != 1 || out["type"] != float64(4) {
		t.Fatal(out)
	}
	id := s.List()[0].ID
	component := `{"type":3,"guild_id":"g","member":{"roles":["r"],"user":{"id":"u"}},"data":{"custom_id":"timer:edit:` + id + `:1"}}`
	if _, out := send(component, true); out["type"] != float64(9) {
		t.Fatal(out)
	}
	modal := `{"type":5,"guild_id":"g","member":{"roles":["r"],"user":{"id":"u"}},"data":{"custom_id":"timer:save:` + id + `:1","components":[{"type":18,"component":{"custom_id":"hours","value":"192"}}]}}`
	if _, out := send(modal, true); out["type"] != float64(7) || s.List()[0].Hours != 192 {
		t.Fatal(out)
	}
}

func TestCatalogAutocomplete(t *testing.T) {
	c, e := catalog.Load("")
	if e != nil {
		t.Fatal(e)
	}
	r := core.New()
	r.Register(&timer.Service{Catalog: c, Now: time.Now})
	h := Handler{Router: r, Guild: "g", Roles: map[string]bool{"r": true}}
	var i Interaction
	json.Unmarshal([]byte(`{"type":4,"guild_id":"g","member":{"roles":["r"],"user":{"id":"u"}},"data":{"name":"bot","options":[{"name":"timer","options":[{"name":"add","options":[{"name":"name","value":"złoty klucz","focused":true}]}]}]}}`), &i)
	out := h.handle(context.Background(), i)
	if out["type"] != 8 {
		t.Fatal(out)
	}
	choices := out["data"].(M)["choices"].([]M)
	if len(choices) != 1 || choices[0]["value"] != "zloty klucz" {
		t.Fatal(out)
	}
}
