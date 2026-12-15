package catalog

import (
	"os"
	"path/filepath"
	"strings"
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
	if e != nil || entry.MapURL() != "https://delwing.github.io/arkadia-mapa/?loc=12345" || entry.Description != "test" || entry.UseDescription != "" {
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

func TestKeyRegionChoices(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "keys.json")
	if err = c.OpenKeys(path); err != nil {
		t.Fatal(err)
	}
	for _, region := range []string{"Imperium", "Ishtar", ""} {
		e, _ := c.Resolve("zloty klucz", "key")
		e.Region = region
		old, _ := c.Resolve(e.Name, "key")
		if err := c.UpdateKey(e.Name, old.Revision(), e); err != nil {
			t.Fatal(err)
		}
		got, _ := c.Resolve(e.Name, "key")
		if got.Region != region {
			t.Fatal(got)
		}
	}
	e, _ := c.Resolve("zloty klucz", "key")
	for _, region := range []string{"Brokilon", "Imperium/Ishtar", "ishtar"} {
		bad := e
		bad.Region = region
		if err := c.UpdateKey(e.Name, e.Revision(), bad); err == nil {
			t.Fatalf("accepted %q", region)
		}
	}
	legacy, _ := c.Resolve("szklany klucz", "key")
	if legacy.Region != "Imperium/Ishtar" {
		t.Fatal(legacy)
	}
	edit := legacy
	edit.Description = "test"
	if err := c.UpdateKey(legacy.Name, legacy.Revision(), edit); err != nil {
		t.Fatal(err)
	}
	reload, _ := Load("")
	if err := reload.LoadKeys(path); err != nil {
		t.Fatal(err)
	}
	got, _ := reload.Resolve(legacy.Name, "key")
	if got.Region != legacy.Region || got.Description != "test" {
		t.Fatal(got)
	}
}

func TestMergeLegacyDescriptions(t *testing.T) {
	c, _ := Load("")
	path := filepath.Join(t.TempDir(), "keys.json")
	raw := `[{"name":"a","kind":"key","description":"First","use_description":"Second","location_id":"42"},{"name":"b","kind":"key","description":"Same","use_description":"Same"},{"name":"c","kind":"key","use_description":"Only legacy"}]`
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	if err := c.LoadKeys(path); err != nil {
		t.Fatal(err)
	}
	for n, want := range map[string]string{"a": "First / Second", "b": "Same", "c": "Only legacy"} {
		e, err := c.Resolve(n, "key")
		if err != nil || e.Description != want || e.UseDescription != "" {
			t.Fatal(e, err)
		}
	}
	e, _ := c.Resolve("a", "key")
	if e.LocationID != "42" {
		t.Fatal(e)
	}
	rev := e.Revision()
	e.Description = ""
	if err := c.UpdateKey(e.Name, rev, e); err != nil {
		t.Fatal(err)
	}
	if err := c.LoadKeys(path); err != nil {
		t.Fatal(err)
	}
	e, _ = c.Resolve("a", "key")
	if e.Description != "" {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "use_description") {
		t.Fatal(string(b))
	}
}
