package timer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// FileStore persists an atomic JSON snapshot. One process per file.
type FileStore struct {
	mu        sync.RWMutex
	path      string
	items     map[string]Item
	Retention time.Duration
}

func Open(path string) (*FileStore, error) {
	s := &FileStore{path: path, items: map[string]Item{}, Retention: 7 * 24 * time.Hour}
	b, e := os.ReadFile(path)
	if errors.Is(e, os.ErrNotExist) {
		return s, nil
	}
	if e != nil {
		return nil, e
	}
	if e = json.Unmarshal(b, &s.items); e != nil {
		return nil, e
	}
	if s.items == nil {
		return nil, errors.New("invalid null database")
	}
	return s, nil
}
func clone(i Item) Item {
	i.Allies = append([]string{}, i.Allies...)
	if i.RemovedAt != nil {
		t := *i.RemovedAt
		i.RemovedAt = &t
	}
	return i
}
func (s *FileStore) List() []Item {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Item, 0, len(s.items))
	for _, i := range s.items {
		out = append(out, clone(i))
	}
	return out
}
func (s *FileStore) Get(id string) (Item, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	i, ok := s.items[id]
	if !ok {
		return Item{}, errors.New("nie znaleziono przedmiotu")
	}
	return clone(i), nil
}
func (s *FileStore) Create(i Item) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[i.ID]; ok {
		return errors.New("duplicate ID")
	}
	s.items[i.ID] = clone(i)
	if e := s.save(); e != nil {
		delete(s.items, i.ID)
		return e
	}
	return nil
}
func (s *FileStore) Update(id string, f func(Item) (Item, error)) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.items[id]
	if !ok {
		return Item{}, errors.New("nie znaleziono przedmiotu")
	}
	i, e := f(clone(old))
	if e != nil {
		return Item{}, e
	}
	s.items[id] = clone(i)
	if e = s.save(); e != nil {
		s.items[id] = old
		return Item{}, e
	}
	return clone(i), nil
}
func (s *FileStore) save() error {
	dir := filepath.Dir(s.path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".timers-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if e = enc.Encode(s.items); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), s.path); e != nil {
		return e
	}
	if d, e := os.Open(dir); e == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// Delete removes a record atomically, with optional version validation under lock.
func (s *FileStore) Delete(id string, validate func(Item) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.items[id]
	if !ok {
		return errors.New("nie znaleziono przedmiotu")
	}
	if validate != nil {
		if e := validate(clone(old)); e != nil {
			return e
		}
	}
	delete(s.items, id)
	if e := s.save(); e != nil {
		s.items[id] = old
		return e
	}
	return nil
}

// Prune permanently removes records beyond the retention period in one atomic write.
func (s *FileStore) Prune(now time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := map[string]Item{}
	for id, i := range s.items {
		if i.Status(now) != "active" && !now.Before(i.ArchiveTime().Add(s.Retention)) {
			removed[id] = i
			delete(s.items, id)
		}
	}
	if len(removed) == 0 {
		return 0, nil
	}
	if e := s.save(); e != nil {
		for id, i := range removed {
			s.items[id] = i
		}
		return 0, e
	}
	return len(removed), nil
}
