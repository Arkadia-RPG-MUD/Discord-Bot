package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCatalog(t *testing.T) {
	c, e := Load("")
	if e != nil || len(c.Entries) != 64 {
		t.Fatal(e, c)
	}
	for _, tc := range []struct{ raw, name, allies, date string }{
		{"złoty klucz", "zloty klucz", "", ""},
		{"KLUCZ zloty klucz AL, OS 2026-12-08 21:22", "zloty klucz", "AL, OS", "2026-12-08 21:22"},
		{"zloty klucz 2026-12-08", "zloty klucz", "", "2026-12-08"},
		{"biala pachnaca karteczka AL", "biala pachnaca karteczka", "AL", ""},
	} {
		p, e := c.ParseAdd(tc.raw)
		if e != nil || p["name"] != tc.name || p["allies"] != tc.allies || p["taken_at"] != tc.date {
			t.Fatal(tc, p, e)
		}
	}
	for _, raw := range []string{"zloty klucz literowka", "zloty klucz 2026-2-1", "nieznany klucz", "MAGIA zloty klucz"} {
		if _, e := c.ParseAdd(raw); e == nil {
			t.Fatal(raw)
		}
	}
	f := filepath.Join(t.TempDir(), "magic.json")
	os.WriteFile(f, []byte(`{"version":2,"magics":{"azurowy koscistobialy amulet":{"type":["naszyjnik"]}}}`), 0600)
	c, e = Load(f)
	if e != nil {
		t.Fatal(e)
	}
	p, e := c.ParseAdd("MAGIA ażurowy kościstobiały amulet AL,OS")
	if e != nil || p["kind"] != "magic" {
		t.Fatal(p, e)
	}
}

func TestEditableKeyCatalog(t *testing.T) {
	c, e := Load("")
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "keys.json")
	if e = os.WriteFile(p, []byte(`[{"kind":"key","name":"zloty klucz","location_id":"12345","use_description":"test"}]`), 0600); e != nil {
		t.Fatal(e)
	}
	if e = c.LoadKeys(p); e != nil {
		t.Fatal(e)
	}
	entry, e := c.Resolve("złoty klucz", "key")
	if e != nil || entry.MapURL() != "https://delwing.github.io/arkadia-mapa/?loc=12345" || entry.UseDescription != "test" {
		t.Fatal(entry, e)
	}
	if e = os.WriteFile(p, []byte(`[{"kind":"key","name":"zloty klucz","location_id":"bad"}]`), 0600); e != nil {
		t.Fatal(e)
	}
	if c.LoadKeys(p) == nil {
		t.Fatal("accepted invalid ID")
	}
}

func TestUpdateKeyWriteFailure(t *testing.T) {
	c, _ := Load("")
	p := filepath.Join(t.TempDir(), "sub", "keys.json")
	if err := c.OpenKeys(p); err != nil {
		t.Fatal(err)
	}
	e, _ := c.Resolve("zloty klucz", "key")
	if err := os.RemoveAll(filepath.Dir(p)); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdateKey(e.Name, e.Revision(), Entry{LocationID: "10"}); err == nil {
		t.Fatal("write should fail")
	}
	got, _ := c.Resolve(e.Name, "key")
	if got.LocationID != e.LocationID {
		t.Fatal("memory changed despite failed write")
	}
}
