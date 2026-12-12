package timer

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestLifecycle(t *testing.T) {
	zone, _ := time.LoadLocation("Europe/Warsaw")
	now := time.Date(2026, 3, 28, 12, 0, 0, 0, zone)
	path := filepath.Join(t.TempDir(), "db.json")
	store, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	s := &Service{Store: store, Config: Config{Guild: "OHM", KeyHours: 120, MagicHours: 120, Zone: zone, MagicOverrides: map[string]int{"amulet": 192}}, Now: func() time.Time { return now }}
	call := func(cmd string, p map[string]string) any {
		t.Helper()
		v, e := s.Execute(context.Background(), core.Request{Command: cmd, Params: p, Actor: "test"})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	v := call("add", map[string]string{"kind": "key", "name": "klucz", "allies": "AL, OS, AL, OHM"}).(View)
	if v.ExpiresAt.Sub(v.TakenAt) != 120*time.Hour || len(v.Allies) != 2 || v.ExpiresAt.In(zone).Hour() != 13 {
		t.Fatalf("DST or allies: %+v", v)
	}
	m := call("add", map[string]string{"kind": "magic", "name": "Amulet"}).(View)
	if m.Hours != 192 {
		t.Fatal(m)
	}
	v = call("edit", map[string]string{"id": v.ID, "hours": "24", "allies": "", "version": "1"}).(View)
	if v.Hours != 24 || len(v.Allies) != 0 || v.Version != 2 {
		t.Fatal(v)
	}
	if _, e = s.Execute(context.Background(), core.Request{Command: "edit", Params: map[string]string{"id": v.ID, "version": "1", "hours": "9"}}); e == nil {
		t.Fatal("stale update accepted")
	}
	if list := call("list", nil).([]View); len(list) != 2 || list[0].ID != v.ID || list[0].RemainingHours != 24 {
		t.Fatal(list)
	}
	now = v.ExpiresAt
	if list := call("list", nil).([]View); len(list) != 1 || list[0].ID != m.ID {
		t.Fatal(list)
	}
	if _, e = s.Execute(context.Background(), core.Request{Command: "show", Params: map[string]string{"id": v.ID}}); e == nil {
		t.Fatal("expired visible")
	}
	if n, e := store.Prune(now); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if _, e = store.Get(v.ID); e == nil {
		t.Fatal("expired not deleted")
	}
	if _, e = s.Execute(context.Background(), core.Request{Command: "delete", Params: map[string]string{"id": m.ID, "version": "0"}}); e == nil {
		t.Fatal("stale delete accepted")
	}
	call("delete", map[string]string{"id": m.ID})
	reopened, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if len(reopened.List()) != 0 {
		t.Fatal("deletion not persisted")
	}

}

func TestCatalogAdd(t *testing.T) {
	c, e := catalog.Load("")
	if e != nil {
		t.Fatal(e)
	}
	store, e := Open(filepath.Join(t.TempDir(), "db.json"))
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 11, 14, 30, 0, 0, time.UTC)
	s := &Service{Catalog: c, Store: store, Config: Config{Guild: "OHM", KeyHours: 120, MagicHours: 120, Zone: time.UTC}, Now: func() time.Time { return now }}
	v, e := s.Execute(context.Background(), core.Request{Command: "add", Params: map[string]string{"raw": "złoty klucz AL,OS"}})
	if e != nil {
		t.Fatal(e)
	}
	x := v.(View)
	if x.Kind != "key" || !x.TakenAt.Equal(now) || len(x.Allies) != 2 || x.Hours != 120 {
		t.Fatal(x)
	}
	if _, e = s.Execute(context.Background(), core.Request{Command: "add", Params: map[string]string{"name": "nieznany"}}); e == nil {
		t.Fatal("accepted unknown")
	}
	if len(store.List()) != 1 {
		t.Fatal("unexpected write")
	}
}

func TestPruneLegacy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.json")
	s, _ := Open(path)
	now := time.Now()
	for _, i := range []Item{{ID: "legacy", Archived: true, TakenAt: now, Hours: 120}, {ID: "expired", TakenAt: now.Add(-time.Hour), Hours: 1}, {ID: "active", TakenAt: now, Hours: 1}} {
		if e := s.Create(i); e != nil {
			t.Fatal(e)
		}
	}
	if n, e := s.Prune(now); n != 2 || e != nil {
		t.Fatal(n, e)
	}
	s, e := Open(path)
	if e != nil || len(s.List()) != 1 || s.List()[0].ID != "active" {
		t.Fatal(e)
	}
}
