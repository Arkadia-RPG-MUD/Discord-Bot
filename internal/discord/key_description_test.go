package discord

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
)

func TestKeyDescriptionsInBoard(t *testing.T) {
	items := []timer.View{
		{Item: timer.Item{ID: "a", Kind: "key", Name: "zloty klucz"}, Description: "Kurhan - Brokilon", MapURL: "https://delwing.github.io/arkadia-mapa/?loc=42"},
		{Item: timer.Item{ID: "b", Kind: "key", Name: "inny klucz"}, Description: "  "},
		{Item: timer.Item{ID: "c", Kind: "magic", Name: "amulet"}},
	}
	data := (Handler{}).listData(items, "all", 0, true)["data"].(M)
	text := data["embeds"].([]M)[0]["description"].(string)
	if !strings.Contains(text, "[zloty klucz](https://delwing.github.io/arkadia-mapa/?loc=42)**\nKurhan - Brokilon\n**") || strings.Count(text, "🔴 **Brak opisu") != 1 || !strings.Contains(text, "inny klucz**\n🔴") {
		t.Fatal(text)
	}
	if strings.Contains(text, "amulet**\n🔴") {
		t.Fatal(text)
	}
}

func TestLongDescriptionsPaginate(t *testing.T) {
	var items []timer.View
	for n := 0; n < 5; n++ {
		items = append(items, timer.View{Item: timer.Item{Kind: "key", Name: "test", ID: "id"}, Description: strings.Repeat("*", 1024)})
	}
	for page := 0; page < 5; page++ {
		data := (Handler{}).listData(items, "key", page, true)["data"].(M)
		text := data["embeds"].([]M)[0]["description"].(string)
		if len(utf16.Encode([]rune(text))) > 4096 {
			t.Fatal("embed too long")
		}
		if !strings.Contains(text, "5 przedmiotów") {
			t.Fatal(text)
		}
	}
}

func TestBoardRefreshAfterCatalogEdit(t *testing.T) {
	c, _ := catalog.Load("")
	if err := c.OpenKeys(filepath.Join(t.TempDir(), "keys.json")); err != nil {
		t.Fatal(err)
	}
	db, _ := timer.Open(filepath.Join(t.TempDir(), "timers.json"))
	now := time.Now()
	r := core.New()
	r.Register(&timer.Service{Catalog: c, Store: db, Config: timer.Config{Guild: "WKS", KeyHours: 120, Zone: time.UTC}, Now: func() time.Time { return now }})
	if _, err := r.Execute(context.Background(), core.Request{Module: "timer", Command: "add", Params: map[string]string{"name": "duzy ciezki klucz", "kind": "key"}}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var last atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Method == http.MethodGet {
			w.Write([]byte(`[{"id":"456"}]`))
			return
		}
		b, _ := io.ReadAll(q.Body)
		last.Store(string(b))
		calls.Add(1)
		w.Write([]byte(`{"id":"456"}`))
	}))
	defer server.Close()
	b := NewKindBoard(r, "321", "123", "test", filepath.Join(t.TempDir(), "board.json"), "key")
	b.base = server.URL
	if err := b.Sync(context.Background(), now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(last.Load().(string), "Brak opisu") {
		t.Fatal(last.Load())
	}
	entry, _ := c.Resolve("duzy ciezki klucz", "key")
	rev := entry.Revision()
	entry.Description = "Seth - Wissenland"
	if err := c.UpdateKey(entry.Name, rev, entry); err != nil {
		t.Fatal(err)
	}
	if err := b.Sync(context.Background(), now.Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || !strings.Contains(last.Load().(string), "Seth - Wissenland") || strings.Contains(last.Load().(string), "Brak opisu") {
		t.Fatal(calls.Load(), last.Load())
	}
}
