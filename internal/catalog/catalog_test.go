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
