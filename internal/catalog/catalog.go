// Package catalog provides the authoritative names of timer items.
package catalog

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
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
	mu          sync.RWMutex
	keyPath     string
	Entries     []Entry
	MagicLoaded bool
}

// Merge the retired purpose field into the single editable description.
// This also preserves catalogs created with older releases.
func (e *Entry) mergeDescription() {
	e.Description = strings.TrimSpace(e.Description)
	legacy := strings.TrimSpace(e.UseDescription)
	if legacy != "" && legacy != e.Description {
		if e.Description == "" {
			e.Description = legacy
		} else {
			e.Description += " / " + legacy
		}
	}
	e.UseDescription = ""
}

func Normalize(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z").Replace(strings.ToLower(s))), " ")
}
func Load(path string) (*Catalog, error) {
	c := &Catalog{}
	if e := json.Unmarshal(keys, &c.Entries); e != nil {
		return nil, e
	}
	for i := range c.Entries {
		c.Entries[i].mergeDescription()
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
	c.mu.RLock()
	defer c.mu.RUnlock()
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

// ID is a stable compact identifier for a catalog entry, suitable for Discord components.
func (e Entry) ID() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(e.Kind+"\x00"+e.Name)))
}

func (c *Catalog) ByID(id string) (Entry, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, e := range c.Entries {
		if e.ID() == id {
			return e, nil
		}
	}
	return Entry{}, fmt.Errorf("przedmiot nie jest już dostępny w katalogu; wyszukaj ponownie")
}

// SearchForAdd prioritizes names beginning with the query, then other matches.
func (c *Catalog) SearchForAdd(q string, limit int) []Entry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	q = Normalize(q)
	prefix, other := []Entry{}, []Entry{}
	for _, e := range c.Entries {
		n := Normalize(e.Name)
		if strings.HasPrefix(n, q) {
			prefix = append(prefix, e)
		} else if strings.Contains(n, q) {
			other = append(other, e)
		}
	}
	out := append(prefix, other...)
	return out[:min(limit, len(out))]
}

func (c *Catalog) Resolve(name, kind string) (Entry, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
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
	c.mu.Lock()
	defer c.mu.Unlock()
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
	for i := range entries {
		entries[i].mergeDescription()
	}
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
	c.keyPath = path
	sort.Slice(c.Entries, func(i, j int) bool { return c.Entries[i].Name < c.Entries[j].Name })
	return nil
}

// OpenKeys creates a persistent copy of the bundled keys if the default file does not exist.
func (c *Catalog) OpenKeys(path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err = writeKeys(path, keys); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	return c.LoadKeys(path)
}

// Revision is an optimistic lock for the web editor.
func (e Entry) Revision() string {
	b, _ := json.Marshal(e)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func writeKeys(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".keys-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// UpdateKey is deliberately not exposed through the command router. Names are stable identities.
func (c *Catalog) UpdateKey(name, revision string, fields Entry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.keyPath == "" {
		return fmt.Errorf("brak zapisywalnego katalogu kluczy")
	}
	fields.Region = strings.TrimSpace(fields.Region)
	fields.LocationID = strings.TrimSpace(fields.LocationID)
	if fields.LocationID != "" {
		n, err := strconv.ParseUint(fields.LocationID, 10, 64)
		if err != nil || n == 0 {
			return fmt.Errorf("ID lokacji musi być dodatnią liczbą całkowitą")
		}
		fields.LocationID = strconv.FormatUint(n, 10)
	}
	if !utf8.ValidString(fields.Region) || utf8.RuneCountInString(fields.Region) > 500 {
		return fmt.Errorf("region: maksymalnie 500 znaków")
	}
	fields.Description = strings.TrimSpace(fields.Description)
	if !utf8.ValidString(fields.Description) || utf8.RuneCountInString(fields.Description) > 1024 {
		return fmt.Errorf("opis: maksymalnie 1024 znaki")
	}
	entries := append([]Entry(nil), c.Entries...)
	found := false
	for i, e := range entries {
		if e.Kind != "key" || Normalize(e.Name) != Normalize(name) {
			continue
		}
		if revision == "" || revision != e.Revision() {
			return fmt.Errorf("katalog zmienił się; otwórz formularz ponownie")
		}
		// Empty means unknown. Keep an existing legacy value only if unchanged.
		if fields.Region != "" && fields.Region != "Ishtar" && fields.Region != "Imperium" && fields.Region != e.Region {
			return fmt.Errorf("region musi być Ishtar lub Imperium (lub nieustalony)")
		}
		e.LocationID, e.Region, e.Description, e.UseDescription = fields.LocationID, fields.Region, fields.Description, ""
		entries[i] = e
		found = true
		break
	}
	if !found {
		return fmt.Errorf("nieznany klucz")
	}
	onlyKeys := []Entry{}
	for _, e := range entries {
		if e.Kind == "key" {
			onlyKeys = append(onlyKeys, e)
		}
	}
	b, err := json.MarshalIndent(onlyKeys, "", "  ")
	if err != nil {
		return err
	}
	if err = writeKeys(c.keyPath, append(b, '\n')); err != nil {
		return fmt.Errorf("nie zapisano katalogu: %w", err)
	}
	c.Entries = entries
	return nil
}
