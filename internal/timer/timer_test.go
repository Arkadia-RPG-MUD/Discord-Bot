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
	now = v.ExpiresAt
	if call("show", map[string]string{"id": v.ID}).(View).Status != "expired" {
		t.Fatal("expiry")
	}
	call("archive", map[string]string{"id": v.ID})
	reopened, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	s.Store = reopened
	if call("show", map[string]string{"id": v.ID}).(View).Status != "archived" {
		t.Fatal("persistence")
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
