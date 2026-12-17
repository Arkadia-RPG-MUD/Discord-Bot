package discord

import (
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBoardSingleMessage(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	r := core.New()
	s, _ := timer.Open(filepath.Join(t.TempDir(), "db.json"))
	r.Register(&timer.Service{Store: s, Config: timer.Config{Guild: "WKS", KeyHours: 120, Zone: time.UTC}, Now: func() time.Time { return now }})
	var mu sync.Mutex
	var posts, patches int
	missing := false
	last := ""
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if req.Header.Get("Authorization") != "Bot test" {
			t.Error("missing token")
		}
		if req.Method == http.MethodGet {
			if req.URL.RequestURI() != "/channels/123/messages?limit=1" {
				t.Error(req.URL.RequestURI())
			}
			if missing {
				w.Write([]byte(`[]`))
			} else {
				w.Write([]byte(`[{"id":"456"}]`))
			}
			return
		}
		var d M
		if e := json.NewDecoder(req.Body).Decode(&d); e != nil {
			t.Error(e)
		}
		if req.Method == "POST" && d["flags"] != float64(4096) || req.Method == "PATCH" && d["flags"] != nil {
			t.Error("board must be silent and public")
		}
		raw, _ := json.Marshal(d)
		last = string(raw)
		switch req.Method {
		case "POST":
			posts++
			if req.URL.Path != "/channels/123/messages" {
				t.Error(req.URL.Path)
			}
			if d["enforce_nonce"] != true {
				t.Error("missing nonce")
			}
			if posts == 1 {
				w.Write([]byte(`{"id":"456"}`))
			} else {
				w.Write([]byte(`{"id":"789"}`))
			}
		case "PATCH":
			patches++
			if missing {
				missing = false
				w.WriteHeader(404)
				w.Write([]byte(`{"code":10008}`))
				return
			}
			if req.URL.Path != "/channels/123/messages/456" {
				t.Error(req.URL.Path)
			}
			w.Write([]byte(`{"id":"456"}`))
		default:
			t.Error(req.Method)
			w.WriteHeader(400)
		}
	}))
	defer mock.Close()
	state := filepath.Join(t.TempDir(), "board.json")
	makeBoard := func() *Board { b := NewBoard(r, "321", "123", "test", state); b.base = mock.URL; return b }
	b := makeBoard()
	syncBoard := func() {
		t.Helper()
		if e := b.Sync(ctx, now); e != nil {
			t.Fatal(e)
		}
	}
	syncBoard()
	syncBoard()
	if posts != 1 || patches != 0 || !strings.HasSuffix(b.Link(), "/456") || !strings.Contains(last, "timer:add-search") {
		t.Fatal(posts, patches, b.Link())
	}
	now = now.Add(time.Hour)
	syncBoard()
	if posts != 1 || patches != 1 {
		t.Fatal(posts, patches)
	}
	_, e := r.Execute(ctx, core.Request{Module: "timer", Command: "add", Params: map[string]string{"kind": "key", "name": "test key", "location": "Brokilon", "allies": "AL,OS"}})
	if e != nil {
		t.Fatal(e)
	}
	now = now.Add(5 * time.Second)
	syncBoard()
	if posts != 1 || patches != 2 || !strings.Contains(last, "Brokilon") || !strings.Contains(last, "AL, OS") {
		t.Fatal(posts, patches, last)
	}
	b = makeBoard()
	syncBoard()
	if posts != 1 || patches != 3 || !strings.HasSuffix(b.Link(), "/456") {
		t.Fatal(posts, patches, b.Link())
	}
	missing = true
	now = now.Add(time.Hour)
	syncBoard()
	if posts != 2 || patches != 4 || !strings.HasSuffix(b.Link(), "/789") {
		t.Fatal(posts, patches, b.Link())
	}
}

func TestBoardReadOnlyNavigation(t *testing.T) {
	b := NewBoard(nil, "321", "123", "test", "")
	b.state = boardState{Channel: "123", ID: "456"}
	b.publishLink()
	h := Handler{Board: b, Guild: "321", Channel: "123"}
	var i Interaction
	i.Type = 3
	i.Guild = "321"
	i.Channel = "123"
	i.Member.User.ID = "u"
	i.Message.ID = "456"
	i.Data.CustomID = "timer:nav:all:1:2"
	if !h.boardReadOnly(i) {
		t.Fatal("public navigation denied")
	}
	i.Data.CustomID = "timer:pick:all:1"
	if h.boardReadOnly(i) {
		t.Fatal("edit bypass")
	}
	i.Data.CustomID = "timer:nav:archive:1:2"
	if h.boardReadOnly(i) {
		t.Fatal("archive bypass")
	}
}
