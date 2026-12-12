// Package catalog provides the authoritative names of timer items.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed keys.json
var keys []byte

type Entry struct {
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	Region         string   `json:"region,omitempty"`
	LocationID     string   `json:"location_id,omitempty"`
	Description    string   `json:"description,omitempty"`
	UseDescription string   `json:"use_description,omitempty"`
	Types          []string `json:"types,omitempty"`
}
type Catalog struct {
	Entries     []Entry
	MagicLoaded bool
}

func Normalize(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z").Replace(strings.ToLower(s))), " ")
}
func Load(path string) (*Catalog, error) {
	c := &Catalog{}
	if e := json.Unmarshal(keys, &c.Entries); e != nil {
		return nil, e
	}
	if path == "" {
		return c, nil
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var data struct {
		Version int `json:"version"`
		Magics  map[string]struct {
			Types []string `json:"type"`
		} `json:"magics"`
	}
	if e = json.Unmarshal(b, &data); e != nil {
		return nil, e
	}
	if data.Version != 2 || len(data.Magics) == 0 {
		return nil, fmt.Errorf("nieobsługiwany lub pusty katalog magii")
	}
	for name, m := range data.Magics {
		if Normalize(name) == "" {
			return nil, fmt.Errorf("pusta nazwa magii")
		}
		c.Entries = append(c.Entries, Entry{Name: name, Kind: "magic", Types: m.Types})
	}
	c.MagicLoaded = true
	sort.Slice(c.Entries, func(i, j int) bool { return c.Entries[i].Name < c.Entries[j].Name })
	return c, nil
}
func (c *Catalog) Search(q, kind string, limit int) []Entry {
	out := []Entry{}
	q = Normalize(q)
	for _, e := range c.Entries {
		if (kind == "" || kind == e.Kind) && strings.Contains(Normalize(e.Name), q) {
			out = append(out, e)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}
func (c *Catalog) Resolve(name, kind string) (Entry, error) {
	var found []Entry
	for _, e := range c.Entries {
		if (kind == "" || kind == e.Kind) && Normalize(e.Name) == Normalize(name) {
			found = append(found, e)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) > 1 {
		return Entry{}, fmt.Errorf("niejednoznaczna nazwa; podaj typ klucz/magia")
	}
	if !c.MagicLoaded && kind != "key" {
		return Entry{}, fmt.Errorf("nieznana nazwa klucza; katalog magii nie został załadowany")
	}
	return Entry{}, fmt.Errorf("nieznany przedmiot: %s; użyj /bot timer check", name)
}

var dateSuffix = regexp.MustCompile(`(?:^|\s)(\d{4}-\d{2}-\d{2}(?:[ T]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:\d{2})?)?)$`)
var guilds = regexp.MustCompile(`^[A-Z][A-Z0-9_-]*(?:\s*,\s*[A-Z][A-Z0-9_-]*)*$`)

func Kind(s string) string {
	switch Normalize(s) {
	case "key", "klucz":
		return "key"
	case "magic", "magia":
		return "magic"
	}
	return ""
}

// ParseAdd accepts [klucz|magia] NAME [GUILD,GUILD] [DATE]. Longest exact name wins.
func (c *Catalog) ParseAdd(raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	p := map[string]string{}
	if m := dateSuffix.FindStringSubmatchIndex(raw); m != nil {
		p["taken_at"] = raw[m[2]:m[3]]
		raw = strings.TrimSpace(raw[:m[0]])
	}
	words := strings.Fields(raw)
	if len(words) == 0 {
		return nil, fmt.Errorf("podaj nazwę przedmiotu")
	}
	kind := Kind(words[0])
	if kind != "" {
		words = words[1:]
	}
	for n := len(words); n > 0; n-- {
		name := strings.Join(words[:n], " ")
		e, err := c.Resolve(name, kind)
		if err != nil {
			if strings.Contains(err.Error(), "niejednoznaczna") {
				return nil, err
			}
			continue
		}
		rest := strings.Join(words[n:], " ")
		if rest != "" && !guilds.MatchString(rest) {
			return nil, fmt.Errorf("gildie: skróty oddzielone przecinkiem, np. AL,OS")
		}
		p["name"], p["kind"], p["allies"] = e.Name, e.Kind, rest
		return p, nil
	}
	return nil, fmt.Errorf("nie rozpoznano nazwy w katalogu; sprawdź /bot timer check")
}

func (e Entry) MapURL() string {
	if e.Kind != "key" {
		return ""
	}
	if n, err := strconv.ParseUint(e.LocationID, 10, 64); err == nil && n > 0 {
		return "https://delwing.github.io/arkadia-mapa/?loc=" + strconv.FormatUint(n, 10)
	}
	return ""
}

// LoadKeys overrides the embedded key catalog with a complete editable file.
func (c *Catalog) LoadKeys(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var entries []Entry
	if err = json.Unmarshal(b, &entries); err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("pusty katalog kluczy")
	}
	seen := map[string]bool{}
	for _, e := range entries {
		k := Normalize(e.Name)
		if k == "" || seen[k] || e.Kind != "key" || (e.LocationID != "" && e.MapURL() == "") {
			return fmt.Errorf("nieprawidłowy klucz: %s", e.Name)
		}
		seen[k] = true
	}
	for _, e := range c.Entries {
		if e.Kind == "magic" {
			entries = append(entries, e)
		}
	}
	c.Entries = entries
	sort.Slice(c.Entries, func(i, j int) bool { return c.Entries[i].Name < c.Entries[j].Name })
	return nil
}
