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
	if n, e := store.Prune(now); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	if archived := call("list", map[string]string{"status": "archive"}).([]View); len(archived) != 1 || archived[0].ID != v.ID {
		t.Fatal(archived)
	}
	if _, e = s.Execute(context.Background(), core.Request{Command: "delete", Params: map[string]string{"id": m.ID, "version": "0"}}); e == nil {
		t.Fatal("stale delete accepted")
	}
	call("delete", map[string]string{"id": m.ID})
	reopened, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if len(reopened.List()) != 2 {
		t.Fatal("archive not persisted")
	}
	if archived := call("list", map[string]string{"status": "archive"}).([]View); len(archived) != 2 {
		t.Fatal(archived)
	}
	now = now.Add(7 * 24 * time.Hour)
	if n, e := reopened.Prune(now); e != nil || n != 2 {
		t.Fatal(n, e)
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
	if n, e := s.Prune(now); n != 0 || e != nil {
		t.Fatal(n, e)
	}
	s, e := Open(path)
	if e != nil || len(s.List()) != 3 {
		t.Fatal(e)
	}
}

func TestRetentionAndMap(t *testing.T) {
	c, e := catalog.Load("")
	if e != nil {
		t.Fatal(e)
	}
	for n := range c.Entries {
		if c.Entries[n].Name == "zloty klucz" {
			c.Entries[n].LocationID = "12345"
			c.Entries[n].Description = "test destination"
		}
	}
	st, _ := Open(filepath.Join(t.TempDir(), "db.json"))
	now := time.Now().UTC()
	days := 2
	st.Retention = 48 * time.Hour
	s := &Service{Store: st, Catalog: c, Config: Config{Guild: "WKS", KeyHours: 120, Zone: time.UTC, ArchiveDays: &days}, Now: func() time.Time { return now }}
	call := func(cmd string, p map[string]string) any {
		t.Helper()
		v, e := s.Execute(context.Background(), core.Request{Command: cmd, Params: p})
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	v := call("add", map[string]string{"raw": "zloty klucz AL,OS", "location": "Rusalka"}).(View)
	if v.Description != "test destination" || v.UseDescription != v.Description || v.UseLocationID != "12345" || v.Location != "Rusalka" || v.MapURL == "" || len(v.Allies) != 2 {
		t.Fatal(v)
	}
	call("delete", map[string]string{"id": v.ID})
	if len(call("list", nil).([]View)) != 0 {
		t.Fatal("deleted active")
	}
	a := call("list", map[string]string{"status": "archive"}).([]View)
	if len(a) != 1 || a[0].RemainingHours != 0 || a[0].RemovedAt == nil {
		t.Fatal(a)
	}
	now = now.Add(48 * time.Hour)
	if len(call("list", map[string]string{"status": "archive"}).([]View)) != 0 {
		t.Fatal("archive retained past cutoff")
	}
	if n, e := st.Prune(now); n != 1 || e != nil {
		t.Fatal(n, e)
	}
}

func TestDoneKeyRetention(t *testing.T) {
	path := filepath.Join(t.TempDir(), "timers.json")
	store, err := Open(path)
	if err != nil { t.Fatal(err) }
	now := time.Unix(1800000000, 0).UTC()
	s := &Service{Store: store, Config: Config{KeyHours: 120, MagicHours: 120, Zone: time.UTC}, Now: func() time.Time { return now }}
	call := func(cmd string, p map[string]string) any {
		t.Helper()
		x, err := s.Execute(context.Background(), core.Request{Command: cmd, Params: p, Actor: "api/player"})
		if err != nil { t.Fatal(err) }
		return x
	}
	reject := func(id, version string) {
		t.Helper()
		if _, err := s.Execute(context.Background(), core.Request{Command: "done", Params: map[string]string{"id": id, "version": version}}); err == nil {
			t.Fatal("unexpected completion", id)
		}
	}
	key := call("add", map[string]string{"name":"klucz", "kind":"key"}).(View)
	other := call("add", map[string]string{"name":"klucz", "kind":"key"}).(View)
	magic := call("add", map[string]string{"name":"amulet", "kind":"magic"}).(View)
	reject(magic.ID, "1")
	reject(key.ID, "2")
	now = now.Add(time.Hour)
	call("done", map[string]string{"id":key.ID, "version":"1"})
	reject(key.ID, "")
	if len(call("list", nil).([]View)) != 2 { t.Fatal("wrong active count") }
	if v:=call("show",map[string]string{"id":other.ID}).(View);v.Done { t.Fatal(v) }
	store, err = Open(path)
	if err != nil { t.Fatal(err) }
	s.Store = store
	archive := func() []View { return call("list",map[string]string{"status":"archive"}).([]View) }
	rows := archive()
	if len(rows)!=1 { t.Fatal(rows) }
	v := rows[0]
	if v.ID!=key.ID || !v.Archived || !v.Done || v.Status!="done" || v.RemainingHours!=0 || v.Version!=2 || v.UpdatedBy!="api/player" || !v.ArchiveTime().Equal(now) {
		t.Fatal(v)
	}
	now=now.Add(7*24*time.Hour-time.Second)
	reject(other.ID,"1")
	if item,e:=store.Get(key.ID);e!=nil || item.Status(now)!="done" { t.Fatal(item,e) }
	if removed,e:=store.Prune(now);e!=nil || removed!=0 { t.Fatal(removed,e) }
	now=now.Add(time.Second)
	for _,row:=range archive() { if row.ID==key.ID { t.Fatal("retained past cutoff") } }
	if removed,e:=store.Prune(now);e!=nil || removed!=1 { t.Fatal(removed,e) }
}
