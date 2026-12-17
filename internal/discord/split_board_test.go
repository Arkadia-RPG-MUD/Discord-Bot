package discord

import (
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSplitBoardsAndRoleOnly(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	r := core.New()
	db, _ := timer.Open(filepath.Join(t.TempDir(), "timers.json"))
	r.Register(&timer.Service{Store: db, Config: timer.Config{Guild: "WKS", KeyHours: 120, MagicHours: 120, Zone: time.UTC}, Now: func() time.Time { return now }})
	for kind, name := range map[string]string{"key": "test-key-only", "magic": "test-magic-only"} {
		if _, e := r.Execute(ctx, core.Request{Module: "timer", Command: "add", Params: map[string]string{"kind": kind, "name": name}}); e != nil {
			t.Fatal(e)
		}
	}
	var mu sync.Mutex
	received := map[string]string{}
	posts := 0
	patches := 0
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if q.Method == http.MethodGet {
			if q.URL.Path == "/channels/123/messages" {
				w.Write([]byte(`[{"id":"456"}]`))
			} else {
				w.Write([]byte(`[{"id":"789"}]`))
			}
			return
		}
		var m M
		if e := json.NewDecoder(q.Body).Decode(&m); e != nil {
			t.Error(e)
		}
		raw, _ := json.Marshal(m)
		received[q.URL.Path] = string(raw)
		if q.Method == "PATCH" {
			patches++
			w.Write([]byte(`{"id":"456"}`))
		} else {
			posts++
			w.Write([]byte(`{"id":"789"}`))
		}
	}))
	defer mock.Close()
	base := filepath.Join(t.TempDir(), "board.json")
	os.WriteFile(base, []byte(`{"channel":"123","message_id":"456"}`), 0600)
	k := NewKindBoard(r, "321", "123", "test", base, "key")
	m := NewKindBoard(r, "321", "124", "test", base, "magic")
	k.base = mock.URL
	m.base = mock.URL
	for _, b := range []*Board{k, m} {
		if e := b.Sync(ctx, now); e != nil {
			t.Fatal(e)
		}
	}
	mu.Lock()
	a, b := received["/channels/123/messages/456"], received["/channels/124/messages"]
	if posts != 1 || patches != 1 || !strings.Contains(a, "test-key-only") || strings.Contains(a, "test-magic-only") || !strings.Contains(b, "test-magic-only") || strings.Contains(b, "test-key-only") {
		t.Fatal(posts, patches, a, b)
	}
	mu.Unlock()
	h := Handler{Board: k, MagicBoard: m, Guild: "321", Channel: "123", MagicChannel: "124", Roles: map[string]bool{"role": true}, Router: r}
	var i Interaction
	i.Type = 3
	i.Guild = "321"
	i.Channel = "999"
	i.Member.User.ID = "no-account"
	i.Member.Roles = []string{"role"}
	if !h.authorized(i) {
		t.Fatal("role-only denied")
	}
	i.Member.Roles = nil
	if h.authorized(i) {
		t.Fatal("missing role allowed")
	}
	i.Channel = "124"
	i.Message.ID = "789"
	i.Data.CustomID = "timer:nav:magic:0:1"
	if !h.boardReadOnly(i) {
		t.Fatal("magic navigation")
	}
	i.Data.CustomID = "timer:nav:key:0:1"
	if h.boardReadOnly(i) {
		t.Fatal("wrong kind navigation")
	}
	// New instances must update both previous message IDs, not create new ones.
	for _, b := range []*Board{NewKindBoard(r, "321", "123", "test", base, "key"), NewKindBoard(r, "321", "124", "test", base, "magic")} {
		b.base = mock.URL
		if e := b.Sync(ctx, now); e != nil {
			t.Fatal(e)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if posts != 1 || patches != 3 {
		t.Fatal(posts, patches)
	}
}
