package discord

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAddFromBoard(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "magic.json")
	if err := os.WriteFile(path, []byte(`{"version":2,"magics":{"azurowy koscistobialy amulet":{"type":["naszyjnik"]},"zloty klucz":{"type":["magia"]}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := catalog.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	r := core.New()
	store, err := timer.Open(filepath.Join(dir, "timers.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	r.Register(&timer.Service{Catalog: c, Store: store, Config: timer.Config{Guild: "WKS", KeyHours: 120, MagicHours: 120, MagicOverrides: map[string]int{"azurowy koscistobialy amulet": 192}, Zone: time.UTC}, Now: func() time.Time { return now }})
	b := NewBoard(r, "g", "ch", "test", "")
	b.state = boardState{Channel: "ch", ID: "456"}
	b.publishLink()
	h := Handler{Router: r, Board: b, Guild: "g", Channel: "ch", Roles: map[string]bool{"r": true}, Zone: time.UTC}
	send := func(typ int, role string, data M) M {
		t.Helper()
		raw, _ := json.Marshal(M{"type": typ, "guild_id": "g", "channel_id": "ch", "message": M{"id": "456"}, "member": M{"roles": []string{role}, "user": M{"id": "user"}}, "data": data})
		var i Interaction
		if err := json.Unmarshal(raw, &i); err != nil {
			t.Fatal(err)
		}
		return h.handle(ctx, i)
	}
	field := func(id, value string) M { return M{"type": 18, "component": M{"custom_id": id, "value": value}} }
	query := func(q string) M { return M{"custom_id": "timer:add-query", "components": []M{field("query", q)}} }
	for _, kind := range []string{"", "key", "magic", "archive"} {
		out := h.listData(nil, kind, 0, true)
		raw, _ := json.Marshal(out)
		if strings.Contains(string(raw), "timer:add-search") != (kind != "archive") {
			t.Fatal(out)
		}
	}
	button := M{"custom_id": "timer:add-search"}
	if out := send(3, "wrong", button); out["type"] != 4 {
		t.Fatal(out)
	}
	if out := send(3, "r", button); out["type"] != 9 {
		t.Fatal(out)
	}
	empty := send(5, "r", query(""))
	data := empty["data"].(M)
	if data["flags"] != 64 || !strings.Contains(data["content"].(string), "25") || len(data["components"].([]M)[0]["components"].([]M)[0]["options"].([]M)) != 25 {
		t.Fatal(empty)
	}
	none := send(5, "r", query("zzzzz"))
	if !strings.Contains(none["data"].(M)["content"].(string), "Brak dopasowań") {
		t.Fatal(none)
	}
	for _, q := range []string{"złoty klucz", "azurowy"} {
		result := send(5, "r", query(q))
		data := result["data"].(M)
		if result["type"] != 4 || data["flags"] != 64 {
			t.Fatal(result)
		}
		component := data["components"].([]M)[0]["components"].([]M)[0]
		wantHours := 120
		wantName := "zloty klucz"
		var pick M
		if q == "azurowy" {
			wantHours = 192
			wantName = "azurowy koscistobialy amulet"
			entry, err := c.Resolve(wantName, "magic")
			if err != nil || component["type"] != 2 || component["label"] != "Dodaj" || component["custom_id"] != "timer:add-open:"+entry.ID() || !strings.Contains(data["content"].(string), wantName) {
				t.Fatal(result, err)
			}
			pick = M{"custom_id": component["custom_id"]}
		} else {
			opts := component["options"].([]M)
			if component["type"] != 3 || len(opts) != 2 {
				t.Fatal(opts)
			}
			var value string
			for _, opt := range opts {
				if opt["description"] == "Klucz" {
					value = opt["value"].(string)
				}
			}
			if value == "" {
				t.Fatal(opts)
			}
			pick = M{"custom_id": "timer:add-pick", "values": []string{value}}
		}
		if out := send(3, "wrong", pick); out["type"] != 4 {
			t.Fatal(out)
		}
		form := send(3, "r", pick)
		if form["type"] != 9 {
			t.Fatal(form)
		}
		id := form["data"].(M)["custom_id"].(string)
		if len(id) > 100 {
			t.Fatal(id)
		}
		before := len(store.List())
		bad := M{"custom_id": id, "components": []M{field("hours", "-2")}}
		if out := send(5, "r", bad); out["type"] != 4 || len(store.List()) != before {
			t.Fatal(out)
		}
		save := M{"custom_id": id, "components": []M{field("allies", "AL,OS"), field("location", "Brokilon"), field("name", "forged"), field("kind", "forged")}}
		if out := send(5, "wrong", save); out["type"] != 4 || len(store.List()) != before {
			t.Fatal(out)
		}
		out := send(5, "r", save)
		if out["type"] != 7 || len(store.List()) != before+1 {
			t.Fatal(out)
		}
		found := false
		for _, item := range store.List() {
			if item.Name == wantName && item.Hours == wantHours && item.TakenAt.Equal(now) && item.CreatedBy == "discord/user" && item.Location == "Brokilon" && len(item.Allies) == 2 {
				found = true
			}
		}
		if !found {
			t.Fatal(store.List())
		}
	}
	// A unique key also uses a direct button, regardless of spelling/diacritics.
	unique := send(5, "r", query("popękana runiczna tabliczka"))
	component := unique["data"].(M)["components"].([]M)[0]["components"].([]M)[0]
	if component["type"] != 2 || !strings.HasPrefix(component["custom_id"].(string), "timer:add-open:") {
		t.Fatal(unique)
	}
	if out := send(3, "r", M{"custom_id": "timer:add-open:unknown"}); out["type"] != 4 {
		t.Fatal(out)
	}
	// Explicit overrides and dates are passed through to the timer service.
	e, _ := c.Resolve("zloty klucz", "key")
	out := send(5, "r", M{"custom_id": "timer:add-save:" + e.ID(), "components": []M{field("hours", "144"), field("taken_at", "2026-12-12 08:00")}})
	if out["type"] != 7 {
		t.Fatal(out)
	}
	found := false
	for _, item := range store.List() {
		if item.Hours == 144 && item.TakenAt.Equal(now.Add(-25*time.Hour)) {
			found = true
		}
	}
	if !found {
		t.Fatal(store.List())
	}
	if out := send(3, "r", M{"custom_id": "timer:add-pick", "values": []string{"unknown"}}); out["type"] != 4 {
		t.Fatal(out)
	}
}
