package discord

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/registry"
)

func TestSignedRegistryCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	people := []registry.Person{}
	posters := []registry.Poster{}
	for i, name := range strings.Fields("Mira Nora Xena Anka Bea Lena") {
		people = append(people, registry.Person{ID: i + 1, Version: 2, Profile: registry.Profile{Identity: registry.Identity{Name: name, Short: "dziki roznooki elf"}, Title: "Strażnik", Guild: "LE"}})
		posters = append(posters, registry.Poster{Source: registry.Source{Room: 101 + i, Area: "Oxenfurt"}, ScannedAt: time.Now(),
			Entries: []registry.Entry{{Observation: registry.Observation{Description: "Dziki roznooki elf", Reward: registry.Reward{Gold: 4, Copper: 2}}, PersonID: i}}})
	}
	if err := accounts.AtomicJSON(path, M{"bp_revision": 2, "lg_revision": 2, "people": people, "posters": posters}); err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Open(path, time.UTC, true, true)
	if err != nil {
		t.Fatal(err)
	}
	router := core.New()
	reg.Register(http.NewServeMux(), router)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	h := Handler{Router: router, PublicKey: pub, Guild: "g", Roles: map[string]bool{"r": true}}
	send := func(typ int, role string, data M) string {
		t.Helper()
		body, _ := json.Marshal(M{"type": typ, "guild_id": "g", "member": M{"roles": []string{role}, "user": M{"id": "u"}}, "data": data})
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		req := httptest.NewRequest("POST", "/discord/interactions", strings.NewReader(string(body)))
		req.Header.Set("X-Signature-Timestamp", ts)
		req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(ed25519.Sign(priv, append([]byte(ts), body...))))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		return w.Body.String()
	}
	for _, cmd := range registryCommands() {
		raw := send(2, "r", M{"name": cmd["name"]})
		if !strings.Contains(raw, `"flags":64`) || !strings.Contains(raw, "Strona 1/2") || !strings.Contains(raw, `"allowed_mentions"`) {
			t.Fatal(raw)
		}
		if cmd["name"] == "lg" && (!strings.Contains(raw, "4 zl 2 mdz") || !strings.Contains(raw, "Sugestie") || !strings.Contains(raw, "Mira · LE")) {
			t.Fatal(raw)
		}
		if raw := send(2, "x", M{"name": cmd["name"]}); !strings.Contains(raw, "Brak uprawnień") {
			t.Fatal(raw)
		}
	}
	data := M{"name": "bp", "options": []M{{"name": "szukaj", "value": "straznik"}}}
	if raw := send(2, "r", data); !strings.Contains(raw, "reg:bp:2:straznik") {
		t.Fatal(raw)
	}
	if raw := send(3, "r", M{"custom_id": "reg:bp:2:straznik"}); !strings.Contains(raw, "Strona 2/2") || !strings.Contains(raw, `"type":7`) {
		t.Fatal(raw)
	}
	if raw := send(3, "other", M{"custom_id": "reg:bp:2:straznik"}); strings.Contains(raw, "Strażnik") {
		t.Fatal(raw)
	}
	if raw := send(2, "r", M{"name": "bot", "options": []M{{"name": "bp", "options": []M{{"name": "search", "options": []M{{"name": "szukaj", "value": "xena"}}}}}}}); !strings.Contains(raw, "Xena") || strings.Contains(raw, "Nora") {
		t.Fatal(raw)
	}
	if raw := send(2, "r", M{"name": "bot", "options": []M{{"name": "lg", "options": []M{{"name": "scan"}}}}}); !strings.Contains(raw, "Nieznana komenda") {
		t.Fatal(raw)
	}
	if _, err := router.Execute(context.Background(), core.Request{Module: "bp", Command: "import"}); err == nil {
		t.Fatal("unprivileged import")
	}
}
