package timer

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Item struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	TakenAt   time.Time `json:"taken_at"`
	Hours     int       `json:"hours"`
	Owner     string    `json:"owner"`
	Allies    []string  `json:"allies"`
	Location  string    `json:"location"`
	CreatedBy string    `json:"created_by"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
	Archived  bool      `json:"archived"`
	Version   int       `json:"version"`
}

func (i Item) Expires() time.Time { return i.TakenAt.Add(time.Duration(i.Hours) * time.Hour) }
func (i Item) Status(now time.Time) string {
	if i.Archived {
		return "archived"
	}
	if !now.Before(i.Expires()) {
		return "expired"
	}
	return "active"
}

type View struct {
	Item
	ExpiresAt time.Time `json:"expires_at"`
	Status    string    `json:"status"`
}

func view(i Item, now time.Time) View { return View{i, i.Expires(), i.Status(now)} }

// Store is intentionally replaceable, e.g. by SQLite/PostgreSQL.
type Store interface {
	List() []Item
	Get(string) (Item, error)
	Create(Item) error
	Update(string, func(Item) (Item, error)) (Item, error)
}
type Config struct {
	Guild                string
	KeyHours, MagicHours int
	MagicOverrides       map[string]int
	Zone                 *time.Location
}
type Service struct {
	Store   Store
	Catalog *catalog.Catalog
	Config  Config
	Now     func() time.Time
}

func (s *Service) Name() string { return "timer" }
func (s *Service) Execute(_ context.Context, r core.Request) (any, error) {
	p := r.Params
	now := s.Now().UTC()
	switch r.Command {
	case "check":
		if s.Catalog == nil {
			return nil, errors.New("katalog niedostępny")
		}
		return s.Catalog.Search(p["name"], catalog.Kind(p["kind"]), 100), nil

	case "list":
		out := []View{}
		filter := p["status"]
		if filter == "" {
			filter = "active"
		}
		if filter != "all" && filter != "active" && filter != "expired" && filter != "archived" {
			return nil, errors.New("nieznany status")
		}
		for _, i := range s.Store.List() {
			v := view(i, now)
			if (filter == "all" || v.Status == filter) && (p["kind"] == "" || p["kind"] == i.Kind) {
				out = append(out, v)
			}
		}
		sort.Slice(out, func(a, b int) bool {
			if out[a].ExpiresAt.Equal(out[b].ExpiresAt) {
				return out[a].ID < out[b].ID
			}
			return out[a].ExpiresAt.Before(out[b].ExpiresAt)
		})
		return out, nil
	case "show":
		i, e := s.Store.Get(p["id"])
		if e != nil {
			return nil, e
		}
		return view(i, now), nil
	case "add":
		if s.Catalog != nil {
			if raw := p["raw"]; raw != "" {
				var e error
				p, e = s.Catalog.ParseAdd(raw)
				if e != nil {
					return nil, e
				}
			}
			kind := catalog.Kind(p["kind"])
			if p["kind"] != "" && kind == "" {
				return nil, errors.New("nieznany typ przedmiotu")
			}
			if kind == "" {
				if head, tail, ok := strings.Cut(strings.TrimSpace(p["name"]), " "); ok && catalog.Kind(head) != "" {
					kind = catalog.Kind(head)
					p["name"] = tail
				}
			}
			entry, e := s.Catalog.Resolve(p["name"], kind)
			if e != nil {
				return nil, e
			}
			p["name"], p["kind"] = entry.Name, entry.Kind
		}
		kind := p["kind"]
		if kind != "key" && kind != "magic" {
			return nil, errors.New("kind: key lub magic")
		}
		id := make([]byte, 8)
		if _, e := rand.Read(id); e != nil {
			return nil, e
		}
		h := s.Config.KeyHours
		if kind == "magic" {
			h = s.Config.MagicHours
			if n, ok := s.Config.MagicOverrides[catalog.Normalize(p["name"])]; ok {
				h = n
			}
		}
		i := Item{ID: hex.EncodeToString(id), Kind: kind, Owner: s.Config.Guild, TakenAt: now, Hours: h, CreatedBy: r.Actor, Version: 1}
		if e := s.apply(&i, p, now); e != nil {
			return nil, e
		}
		i.UpdatedAt = now
		i.UpdatedBy = r.Actor
		if e := s.Store.Create(i); e != nil {
			return nil, e
		}
		return view(i, now), nil
	case "edit", "archive":
		i, e := s.Store.Update(p["id"], func(i Item) (Item, error) {
			if i.Archived {
				return i, errors.New("przedmiot zarchiwizowany")
			}
			if v := p["version"]; v != "" && v != strconv.Itoa(i.Version) {
				return i, errors.New("rekord zmieniony; otwórz go ponownie")
			}
			if r.Command == "archive" {
				i.Archived = true
			} else {
				if e := s.apply(&i, p, now); e != nil {
					return i, e
				}
			}
			i.Version++
			i.UpdatedAt = now
			i.UpdatedBy = r.Actor
			return i, nil
		})
		if e != nil {
			return nil, e
		}
		return view(i, now), nil
	default:
		return nil, errors.New("nieznana komenda timer")
	}
}
func (s *Service) apply(i *Item, p map[string]string, now time.Time) error {
	if v, ok := p["name"]; ok && v != i.Name {
		i.Name = strings.TrimSpace(v)
		if s.Catalog != nil {
			entry, e := s.Catalog.Resolve(i.Name, i.Kind)
			if e != nil {
				return e
			}
			i.Name = entry.Name
		}
	}
	if i.Name == "" || utf8.RuneCountInString(i.Name) > 150 {
		return errors.New("nazwa: 1–150 znaków")
	}
	if v, ok := p["location"]; ok {
		i.Location = strings.TrimSpace(v)
	}
	if utf8.RuneCountInString(i.Location) > 150 {
		return errors.New("lokalizacja: maks. 150 znaków")
	}
	if v := strings.TrimSpace(p["taken_at"]); v != "" {
		t, e := time.Parse(time.RFC3339, v)
		if e != nil {
			t, e = time.ParseInLocation("2006-01-02 15:04", v, s.Config.Zone)
		}
		if e != nil {
			t, e = time.ParseInLocation("2006-01-02", v, s.Config.Zone)
		}
		if e != nil {
			return errors.New("data: RRRR-MM-DD GG:MM lub RFC3339")
		}
		i.TakenAt = t.UTC()
	}
	if i.TakenAt.After(now.Add(time.Minute)) {
		return errors.New("data wyjęcia nie może być w przyszłości")
	}
	if v := strings.TrimSpace(p["hours"]); v != "" {
		h, e := strconv.Atoi(v)
		if e != nil {
			return errors.New("czas ważności: całkowita liczba godzin")
		}
		i.Hours = h
	}
	if i.Hours < 1 || i.Hours > 8760 {
		return errors.New("czas ważności: 1–8760 godzin")
	}
	if v, ok := p["allies"]; ok {
		i.Allies = []string{}
		seen := map[string]bool{strings.ToLower(i.Owner): true}
		for _, a := range strings.Split(v, ",") {
			a = strings.TrimSpace(a)
			k := strings.ToLower(a)
			if a == "" || seen[k] {
				continue
			}
			if utf8.RuneCountInString(a) > 50 || len(i.Allies) >= 15 {
				return fmt.Errorf("maks. 15 sojuszników po 50 znaków")
			}
			seen[k] = true
			i.Allies = append(i.Allies, a)
		}
	}
	if i.Allies == nil {
		i.Allies = []string{}
	}
	return nil
}
