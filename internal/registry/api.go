package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/core"
)

type module struct {
	service *Service
	name    string
}

func (m module) Name() string { return m.name }
func (s *Service) Register(mux *http.ServeMux, r *core.Router) {
	for name, on := range map[string]bool{"bp": s.bp, "lg": s.lg} {
		if !on {
			continue
		}
		mux.HandleFunc("/"+name, s.web)
		r.Register(module{s, name})
	}
}

type Page[T any] struct {
	Revision  int  `json:"revision"`
	Next      int  `json:"next"`
	Items     []T  `json:"items"`
	Unchanged bool `json:"unchanged,omitempty"`
}

func number(v string, def int) int {
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return -1
	}
	return n
}

// Mudlet can truncate large HTTP responses. The first page pins a revision,
// so an edit between requests cannot splice two catalogs together.
func page[T any](items []T, rev int, p map[string]string) (Page[T], error) {
	offset := number(p["offset"], 0)
	since := number(p["since"], 0)
	result := Page[T]{Revision: rev, Next: -1, Items: []T{}}
	if since < 0 || offset < 0 || offset > len(items) {
		return result, errors.New("Nieprawidlowa pozycja synchronizacji.")
	}
	if offset > 0 && number(p["revision"], 0) != rev {
		return result, errStale
	}
	if since == rev && offset == 0 {
		result.Unchanged = true
		return result, nil
	}
	size := 0
	for i := offset; i < len(items); i++ {
		b, _ := json.Marshal(items[i])
		if len(result.Items) > 0 && (len(result.Items) >= 80 || size+len(b) > 6800) {
			result.Next = i
			break
		}
		size += len(b) + 1
		result.Items = append(result.Items, items[i])
	}
	return result, nil
}
func payload(raw string, to any) error {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(to) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("Niepoprawny format danych.")
	}
	return nil
}
func (m module) Execute(ctx context.Context, r core.Request) (any, error) {
	s := m.service
	p := r.Params
	switch r.Command {
	case "list", "search":
		return s.read().search(m.name, p["q"], number(p["page"], 1), 5, false), nil
	case "state":
		v := s.read()
		if m.name == "lg" {
			return page(v.wanted, v.LG, p)
		}
		since := number(p["since"], 0)
		if since > v.BP {
			return nil, errors.New("Przywrocono starsza baze. Uzyj /bp sync.")
		}
		start := sort.Search(len(v.changes), func(i int) bool { return v.changes[i].Version > since })
		return page(v.changes[start:], v.BP, p)
	case "scan", "import":
		if r.Command == "import" && !accounts.AdminContext(ctx) {
			return nil, errors.New("Import wymaga konta administratora.")
		}
		if m.name == "lg" {
			var scan Scan
			if err := payload(p["data"], &scan); err != nil {
				return nil, err
			}
			rev, err := s.scan(scan, number(p["revision"], 0), r.Command == "import")
			if err != nil {
				return nil, err
			}
			return map[string]int{"revision": rev, "count": len(scan.Entries)}, nil
		}
		if r.Command == "import" {
			var rows []Profile
			if err := payload(p["data"], &rows); err != nil {
				return nil, err
			}
			count, invalid, err := s.importPeople(rows)
			if err != nil {
				return nil, err
			}
			return map[string]int{"added": count, "invalid": invalid, "total": len(rows)}, nil
		}
	}
	return nil, fmt.Errorf("Nieznana komenda %s", m.name)
}

type Result struct {
	People             []Person
	Wanted             []Wanted
	Count, Page, Pages int
}

var accents = strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z")

func fold(s string) string { return accents.Replace(norm(s)) }
func (v *snapshot) search(module, q string, page, size int, archive bool) Result {
	q = fold(q)
	var result Result
	// Page through indices so even an empty query does not clone all records.
	indices := []int{}
	if module == "bp" {
		for _, i := range v.byName {
			if v.People[i].Archived == archive && (q == "" || strings.Contains(v.terms[i], q)) {
				indices = append(indices, i)
			}
		}
	} else {
		for i, w := range v.wanted {
			if q == "" || strings.Contains(fold(w.Name+" "+w.Description+" "+w.Guild+" "+w.Area+" "+w.RoomName+" "+strconv.Itoa(w.Room)+" "+w.Reward.String()+" "+strings.Join(w.Suggestions, " ")), q) {
				indices = append(indices, i)
			}
		}
	}
	result.Count = len(indices)
	result.Pages = max(1, (result.Count+size-1)/size)
	result.Page = min(max(1, page), result.Pages)
	start := (result.Page - 1) * size
	for _, i := range indices[start:min(result.Count, start+size)] {
		if module == "bp" {
			result.People = append(result.People, v.People[i])
		} else {
			result.Wanted = append(result.Wanted, v.wanted[i])
		}
	}
	return result
}
