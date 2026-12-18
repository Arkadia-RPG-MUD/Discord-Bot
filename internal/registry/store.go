// Package registry keeps characters and wanted posters in one atomic file.
// A character is identified by an ID, not by a possibly ambiguous short description.
package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"arkadia-bot/internal/accounts"
)

type Identity struct {
	Name  string `json:"name"`
	Short string `json:"short"`
}
type Profile struct {
	Identity
	Title string `json:"title"`
	Guild string `json:"guild"`
}
type Person struct {
	Profile
	ID       int        `json:"id"`
	Version  int        `json:"version"`
	Previous []Identity `json:"previous,omitempty"`
	Archived bool       `json:"archived,omitempty"`
}
type Reward struct {
	Mithril int `json:"mithril,omitempty"`
	Gold    int `json:"gold,omitempty"`
	Silver  int `json:"silver,omitempty"`
	Copper  int `json:"copper,omitempty"`
}

func (r Reward) String() string {
	parts := []string{}
	for i, n := range []int{r.Mithril, r.Gold, r.Silver, r.Copper} {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, []string{"mith", "zl", "sr", "mdz"}[i]))
		}
	}
	return strings.Join(parts, " ")
}

type Observation struct {
	Description string   `json:"description"`
	Reward      Reward   `json:"reward"`
	Hints       []string `json:"hints,omitempty"`
	GuildHint   string   `json:"guild_hint,omitempty"`
}
type Entry struct {
	Observation
	// Only a web decision may set these. A new scan has no such fields.
	PersonID int    `json:"person_id,omitempty"`
	Manual   string `json:"manual,omitempty"`
}
type Source struct {
	Room     int    `json:"room_id"`
	Internal string `json:"internal_id,omitempty"`
	Area     string `json:"area"`
	RoomName string `json:"room_name"`
}
type Scan struct {
	Source
	LegacyTime string        `json:"scanned_at,omitempty"`
	Entries    []Observation `json:"entries"`
}
type Poster struct {
	Source
	Version   int       `json:"version"`
	ScannedAt time.Time `json:"scanned_at"`
	Entries   []Entry   `json:"entries"`
}
type state struct {
	LastRemoval int      `json:"last_removal,omitempty"`
	BP          int      `json:"bp_revision"`
	LG          int      `json:"lg_revision"`
	People      []Person `json:"people"` // append only, ID = index + 1
	Posters     []Poster `json:"posters"`
}

// Only these public fields leave BP for a poster. Suggestions never imply confirmation.
type Wanted struct {
	Source
	ScannedAt   time.Time `json:"scanned_at"`
	Description string    `json:"description"`
	Reward      Reward    `json:"reward"`
	Name        string    `json:"name"`
	Guild       string    `json:"guild"`
	Suggestions []string  `json:"suggestions"`
	GuildHint   string    `json:"guild_hint,omitempty"`
}
type snapshot struct {
	state
	wanted []Wanted
	// Sorted by version for incremental downloads.
	changes []Person
	byName  []int
	terms   []string
}
type Service struct {
	mu      sync.RWMutex
	path    string
	current *snapshot
	zone    *time.Location
	lg, bp  bool
}

var guilds = strings.Fields("CKN ES SC KS KM OS OHM SGW BK PE WKS LE KG KGKS MC OK RA GL ZT ZS ZH NPC GP")
var errStale = errors.New("Dane zmienily sie na serwerze. Odswiez widok lub wykonaj sync i ponow operacje.")
var errSave = errors.New("Nie udalo sie zapisac danych na serwerze.")

func clean(s string) string    { return strings.Join(strings.Fields(s), " ") }
func norm(s string) string     { return strings.ToLower(clean(s)) }
func (i Identity) key() string { return norm(i.Name) + "\x00" + norm(i.Short) }
func text(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0 && !strings.ContainsAny(s, "<>")
}
func words(s string, max int) bool {
	if s == "" || !text(s, max) || !unicode.IsLetter([]rune(s)[0]) {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && r != ' ' && r != '-' && r != '\'' {
			return false
		}
	}
	return true
}
func (p *Profile) prepare() bool {
	p.Name = clean(p.Name)
	p.Short = norm(p.Short)
	p.Title = clean(p.Title)
	p.Guild = strings.ToUpper(strings.TrimSpace(p.Guild))
	if !words(p.Name, 64) || strings.Contains(p.Name, " ") || !words(p.Short, 160) || !text(p.Title, 320) || (p.Guild != "" && !slices.Contains(guilds, p.Guild)) {
		return false
	}
	first, n := utf8.DecodeRuneInString(p.Name)
	p.Name = string(unicode.ToUpper(first)) + p.Name[n:]
	return true
}
func (s *Scan) prepare() error {
	if s.Room <= 0 || s.Room > 2147483647 || !text(s.Internal, 120) || !text(s.Area, 160) || !text(s.RoomName, 200) || len(s.Entries) == 0 || len(s.Entries) > 250 {
		return errors.New("Niepoprawna lokacja lub liczba wpisow listu (1-250).")
	}
	s.Internal = strings.TrimSpace(s.Internal)
	s.RoomName = clean(s.RoomName)
	s.Area = clean(s.Area)
	seen := map[string]bool{}
	for i := range s.Entries {
		e := &s.Entries[i]
		e.Description = clean(e.Description)
		k := norm(e.Description)
		if !words(e.Description, 160) || len(strings.Fields(k)) != 3 || seen[k] || len(e.Hints) > 16 || !text(e.GuildHint, 16) {
			return errors.New("Niepoprawny lub powtorzony opis albo wskazowka.")
		}
		seen[k] = true
		if e.GuildHint != "" && !slices.Contains(guilds, e.GuildHint) {
			e.GuildHint = ""
		}
		for _, v := range e.Hints {
			if !words(v, 64) || strings.Contains(v, " ") {
				return errors.New("Niepoprawne imie w sugestii.")
			}
		}
		r := e.Reward
		if r == (Reward{}) {
			return errors.New("Brak nagrody.")
		}
		for _, v := range []int{r.Mithril, r.Gold, r.Silver, r.Copper} {
			if v < 0 || v > 1000000000 {
				return errors.New("Niepoprawna nagroda.")
			}
		}
	}
	return nil
}
func Open(path string, zone *time.Location, lg, bp bool) (*Service, error) {
	s := &Service{path: path, zone: zone, lg: lg, bp: bp}
	if zone == nil {
		s.zone = time.UTC
	}
	b, err := os.ReadFile(path)
	var n state
	if os.IsNotExist(err) {
		n = state{BP: 1, LG: 1, People: []Person{}, Posters: []Poster{}}
		err = accounts.AtomicJSON(path, n)
	} else if err == nil {
		err = json.Unmarshal(b, &n)
	}
	if err != nil {
		return nil, err
	}
	if n.BP < 1 || n.LG < 1 || n.People == nil || n.Posters == nil {
		return nil, errors.New("invalid registry file")
	}
	for i, p := range n.People {
		if p.ID != i+1 || p.Version < 1 || p.Version > n.BP || !p.Profile.prepare() {
			return nil, fmt.Errorf("invalid character #%d", i+1)
		}
	}
	s.current = build(n)
	return s, nil
}

func build(n state) *snapshot {
	v := &snapshot{state: n, changes: slices.Clone(n.People)}
	for i, p := range v.changes {
		if p.Archived {
			v.changes[i] = Person{ID: p.ID, Version: p.Version, Archived: true}
		}
	}
	sort.SliceStable(v.changes, func(i, j int) bool { return v.changes[i].Version < v.changes[j].Version })
	byDesc := map[string][]int{}
	retired := map[string]bool{}
	for i, p := range n.People {
		v.byName = append(v.byName, i)
		v.terms = append(v.terms, fold(p.Name+" "+p.Short+" "+p.Title+" "+p.Guild))
		if !p.Archived {
			byDesc[p.Short] = append(byDesc[p.Short], i)
		} else {
			retired[p.key()] = true
		}
		for _, old := range p.Previous {
			retired[old.key()] = true
		}
	}
	sort.Slice(v.byName, func(i, j int) bool {
		a, b := n.People[v.byName[i]], n.People[v.byName[j]]
		if a.Name == b.Name {
			return a.Short < b.Short
		}
		return a.Name < b.Name
	})
	for _, p := range n.Posters {
		for _, e := range p.Entries {
			w := Wanted{Source: p.Source, ScannedAt: p.ScannedAt, Description: e.Description, Reward: e.Reward, GuildHint: e.GuildHint, Name: e.Manual, Suggestions: []string{}}
			seen := map[string]bool{}
			add := func(name string) {
				k := norm(name)
				if !seen[k] && len(w.Suggestions) < 48 {
					seen[k] = true
					w.Suggestions = append(w.Suggestions, name)
				}
			}
			for _, idx := range byDesc[norm(e.Description)] {
				c := n.People[idx]
				if c.ID == e.PersonID || strings.EqualFold(c.Name, e.Manual) {
					w.Name = c.Name
					w.Guild = c.Guild
				}
				add(c.Name)
			}
			for _, name := range e.Hints {
				if !retired[(Identity{name, e.Description}).key()] {
					add(name)
				}
			}
			if w.Name != "" && !seen[norm(w.Name)] {
				w.Suggestions = append(w.Suggestions, w.Name)
			}
			sort.Strings(w.Suggestions)
			v.wanted = append(v.wanted, w)
		}
	}
	sort.Slice(v.wanted, func(i, j int) bool {
		a, b := v.wanted[i], v.wanted[j]
		if a.Room != b.Room {
			return a.Room < b.Room
		}
		return a.Description < b.Description
	})
	return v
}
func (s *Service) read() *snapshot { s.mu.RLock(); defer s.mu.RUnlock(); return s.current }

// Mutations hold the write lock and clone only slices they change. Failed writes
// never publish partial data or invalidate readers of the previous snapshot.
func (s *Service) save(n state) error {
	if err := accounts.AtomicJSON(s.path, n); err != nil {
		return errSave
	}
	s.current = build(n)
	return nil
}
func (n state) findRoom(src Source) int {
	for i, p := range n.Posters {
		if src.Internal != "" && src.Internal == p.Internal || src.Room == p.Room {
			return i
		}
	}
	return -1
}
func (s *Service) scan(scan Scan, rev int, onlyMissing bool) (int, error) {
	if err := scan.prepare(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.current.state
	i := n.findRoom(scan.Source)
	// Reports for other rooms and BP edits may race with this scan. Reject
	// only superseded scans and clients predating an explicit deletion.
	if rev < 1 || rev > n.LG || rev < n.LastRemoval || i >= 0 && rev < n.Posters[i].Version {
		return 0, errStale
	}
	old := map[string]Entry{}
	if i >= 0 {
		if onlyMissing {
			return n.LG, nil
		}
		for _, e := range n.Posters[i].Entries {
			old[norm(e.Description)] = e
		}
	} else if len(n.Posters) >= 2000 {
		return 0, errors.New("Limit lokalizacji listow.")
	}
	p := Poster{Source: scan.Source, Version: n.LG + 1, ScannedAt: time.Now().UTC().Truncate(time.Second)}
	if onlyMissing && scan.LegacyTime != "" {
		original, err := time.ParseInLocation(time.DateTime, scan.LegacyTime, s.zone)
		if err != nil {
			return 0, errors.New("Niepoprawna data starego listu.")
		}
		p.ScannedAt = original.UTC()
	}
	for _, item := range scan.Entries {
		prev := old[norm(item.Description)]
		p.Entries = append(p.Entries, Entry{item, prev.PersonID, prev.Manual})
	}
	n.Posters = slices.Clone(n.Posters)
	if i < 0 {
		n.Posters = append(n.Posters, p)
	} else {
		n.Posters[i] = p
	}
	n.LG++
	return n.LG, s.save(n)
}

// Import is additive. Even after an edit, an old client cannot re-create the
// previous spelling or overwrite the curated title and guild.
func (s *Service) importPeople(rows []Profile) (int, int, error) {
	if len(rows) < 1 || len(rows) > 250 {
		return 0, 0, errors.New("Oczekiwano 1-250 postaci.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.current.state
	known := map[string]bool{}
	for _, p := range n.People {
		known[p.key()] = true
		for _, prev := range p.Previous {
			known[prev.key()] = true
		}
	}
	added, invalid := 0, 0
	for _, p := range rows {
		if !p.prepare() {
			invalid++
			continue
		}
		k := p.key()
		if known[k] {
			continue
		}
		if len(n.People) >= 50000 {
			return 0, 0, errors.New("Limit postaci.")
		}
		if added == 0 {
			n.People = slices.Clone(n.People)
		}
		n.People = append(n.People, Person{Profile: p, ID: len(n.People) + 1, Version: n.BP + 1})
		known[k] = true
		added++
	}
	if added == 0 {
		return 0, invalid, nil
	}
	n.BP++
	n.LG++
	return added, invalid, s.save(n)
}

// An archived person stays out of sync and search. Local records are never deleted.
func (n *state) edit(id int, profile Profile, archive bool) (int, error) {
	if id < 0 || id > len(n.People) || id == 0 && archive {
		return 0, errors.New("Nie znaleziono postaci.")
	}
	p := Person{Profile: profile, ID: id, Version: n.BP + 1, Archived: archive}
	if id != 0 {
		old := n.People[id-1]
		if archive {
			p.Profile = old.Profile
		}
		p.Previous = old.Previous
		if p.key() != old.key() {
			p.Previous = append(slices.Clone(old.Previous), old.Identity)
			if len(p.Previous) > 12 {
				p.Previous = p.Previous[len(p.Previous)-12:]
			}
		}
	}
	if !p.Profile.prepare() {
		return 0, errors.New("Sprawdź imię, opis, tytuł i symbol gildii.")
	}
	for _, other := range n.People {
		if other.ID != id && other.key() == p.key() {
			return 0, errors.New("Taka para imienia i opisu już istnieje. Sprawdź również archiwum.")
		}
	}
	n.People = slices.Clone(n.People)
	if id == 0 {
		if len(n.People) >= 50000 {
			return 0, errors.New("Limit postaci.")
		}
		p.ID = len(n.People) + 1
		n.People = append(n.People, p)
	} else {
		n.People[id-1] = p
	}
	n.BP++
	// Relink a manual decision when BP gains its exact name and description.
	// Never move a confirmation to another description on an edit.
	n.Posters = slices.Clone(n.Posters)
	for i, poster := range n.Posters {
		var changed bool
		for j, e := range poster.Entries {
			same := norm(e.Description) == p.Short && !archive
			if e.PersonID == p.ID && !same {
				e.PersonID = 0
			} else if same && strings.EqualFold(e.Manual, p.Name) {
				e.Manual = ""
				e.PersonID = p.ID
			} else {
				continue
			}
			if !changed {
				n.Posters[i].Entries = slices.Clone(poster.Entries)
				changed = true
			}
			n.Posters[i].Entries[j] = e
		}
	}
	return p.ID, nil
}
