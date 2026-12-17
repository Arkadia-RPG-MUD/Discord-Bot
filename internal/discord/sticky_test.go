package discord

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Simulate channel history, not just HTTP status codes. Never count two POSTs
// with the same nonce as two messages, just as on Discord during short retries.
type channelLog struct {
	mu               sync.Mutex
	id               int
	order            map[string][]string
	messages         map[string]M
	nonces           map[string]string
	failMethod       string
	hideHistory      bool
	losePostResponse bool
	deleted          []string
}

func (l *channelLog) add(ch string, v M) string {
	l.id++
	id := strconv.Itoa(l.id)
	l.messages[id] = v
	l.order[ch] = append(l.order[ch], id)
	return id
}

func (l *channelLog) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 4 || parts[1] != "channels" || parts[3] != "messages" || r.Header.Get("Authorization") != "Bot test" {
		w.WriteHeader(400)
		return
	}
	ch := parts[2]
	order := l.order[ch]
	if l.failMethod == r.Method {
		l.failMethod = ""
		w.WriteHeader(503)
		return
	}
	switch r.Method {
	case http.MethodGet:
		if r.URL.RawQuery != "limit=1" || len(parts) != 4 {
			w.WriteHeader(400)
		} else if l.hideHistory || len(order) == 0 {
			fmt.Fprint(w, "[]")
		} else {
			fmt.Fprintf(w, `[{"id":"%s"}]`, order[len(order)-1])
		}
	case http.MethodPost, http.MethodPatch:
		var data M
		if json.NewDecoder(r.Body).Decode(&data) != nil {
			w.WriteHeader(400)
			return
		}
		if r.Method == http.MethodPatch {
			id := parts[4]
			if _, ok := l.messages[id]; !ok {
				w.WriteHeader(404)
				fmt.Fprint(w, `{"code":10008}`)
				return
			}
			l.messages[id] = data
			fmt.Fprintf(w, `{"id":"%s"}`, id)
			return
		}
		nonce, _ := data["nonce"].(string)
		if nonce == "" || len(nonce) > 25 || data["enforce_nonce"] != true {
			w.WriteHeader(400)
			return
		}
		id := l.nonces[nonce]
		if id == "" {
			id = l.add(ch, data)
			l.nonces[nonce] = id
		}
		if l.losePostResponse {
			l.losePostResponse = false
			w.WriteHeader(502)
			return
		}
		fmt.Fprintf(w, `{"id":"%s"}`, id)
	case http.MethodDelete:
		id := parts[4]
		for n, v := range order {
			if v == id {
				l.order[ch] = append(order[:n], order[n+1:]...)
				l.deleted = append(l.deleted, id)
				delete(l.messages, id)
				w.WriteHeader(204)
				return
			}
		}
		w.WriteHeader(404)
		fmt.Fprint(w, `{"code":10008}`)
	default:
		w.WriteHeader(405)
	}
}

func boardFixture(t *testing.T, split bool) (*channelLog, func() (Handler, *timer.FileStore)) {
	t.Helper()
	dir := t.TempDir()
	l := &channelLog{order: map[string][]string{}, messages: map[string]M{}, nonces: map[string]string{}}
	server := httptest.NewServer(l)
	t.Cleanup(server.Close)
	path := filepath.Join(dir, "board")
	magic := filepath.Join(dir, "magic.json")
	if err := os.WriteFile(magic, []byte(`{"version":2,"magics":{"azurowy amulet":{"type":["naszyjnik"]}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := catalog.Load(magic)
	if err != nil {
		t.Fatal(err)
	}
	return l, func() (Handler, *timer.FileStore) {
		store, err := timer.Open(filepath.Join(dir, "items.json"))
		if err != nil {
			t.Fatal(err)
		}
		s := &timer.Service{Catalog: c, Store: store, Config: timer.Config{Guild: "WKS", KeyHours: 120, MagicHours: 120, Zone: time.UTC}, Now: time.Now}
		r := core.New()
		r.Register(s)
		h := Handler{Router: r, Guild: "1", Channel: "11", Roles: map[string]bool{"A": true}, Zone: time.UTC}
		kind := ""
		if split {
			kind = "key"
			h.MagicChannel = "22"
			h.MagicBoard = NewKindBoard(r, h.Guild, "22", "test", path, "magic")
			h.MagicBoard.base = server.URL
		}
		h.Board = NewKindBoard(r, h.Guild, "11", "test", path, kind)
		h.Board.base = server.URL
		h.ConnectAnnouncements(s)
		return h, store
	}
}

func runBoard(t *testing.T, b *Board) {
	t.Helper()
	if err := b.Sync(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestBoardFollowsConversationAndSurvivesRestart(t *testing.T) {
	log, open := boardFixture(t, true)
	h, _ := open()
	b := h.Board
	runBoard(t, b)
	runBoard(t, h.MagicBoard)
	first := log.order["11"][0]
	log.add("33", M{"content": "other channel"})
	runBoard(t, b)
	if len(log.deleted) > 0 {
		t.Fatal("unrelated channel moved register")
	}
	log.add("11", M{"content": "gracz 1"})
	log.add("11", M{"content": "gracz 2"})
	log.failMethod = "POST"
	if b.Sync(context.Background(), time.Now()) == nil || len(log.deleted) > 0 || !strings.HasSuffix(b.Link(), "/"+first) {
		t.Fatal("lost the old register on failed POST")
	}
	log.failMethod = "DELETE"
	if b.Sync(context.Background(), time.Now()) == nil {
		t.Fatal("expected cleanup failure")
	}
	second := log.order["11"][3]
	if log.messages[second]["flags"] != float64(4096) || !strings.HasSuffix(b.Link(), "/"+second) {
		t.Fatal("new board missing", b.Link(), log.messages[second])
	}
	// The outstanding DELETE must be recovered from disk.
	h, _ = open()
	b = h.Board
	runBoard(t, b)
	runBoard(t, b)
	runBoard(t, h.MagicBoard)
	if fmt.Sprint(log.deleted) != "[1]" || fmt.Sprint(log.order["11"]) != "[4 5 6]" || fmt.Sprint(log.order["22"]) != "[2]" {
		t.Fatal(log.order, log.deleted)
	}
	log.add("11", M{"content": "kolejny wpis"})
	runBoard(t, b)
	runBoard(t, b)
	if fmt.Sprint(log.order["11"]) != "[4 5 7 8]" || fmt.Sprint(log.deleted) != "[1 6]" ||
		!strings.HasSuffix(b.Link(), "/8") {
		t.Fatal(log.order, log.deleted, b.Link())
	}
	// Losing read access must not cause blind creation or deletion.
	log.failMethod = "GET"
	if b.Sync(context.Background(), time.Now()) == nil || len(log.deleted) != 2 || log.id != 8 {
		t.Fatal(log.order, log.deleted)
	}
}

func TestAddCardPublicOnceAndOnlyInTargetChannel(t *testing.T) {
	log, open := boardFixture(t, true)
	h, store := open()
	ctx := context.Background()
	runBoard(t, h.Board)
	runBoard(t, h.MagicBoard)
	var i Interaction
	i.Type, i.Guild, i.Member.User.ID, i.Member.Roles, i.Data.Name = 2, h.Guild, "user", []string{"A"}, "bot"
	slash := func(ch, name string) M {
		i.Channel = ch
		i.Data.Options = []Option{{Name: "timer", Options: []Option{{Name: "add", Options: []Option{{Name: "name", Value: name}}}}}}
		return h.handle(ctx, i)["data"].(M)
	}
	d := slash("11", "zloty klucz")
	if d["flags"] != nil || d["embeds"] == nil || d["components"] == nil || d["allowed_mentions"] == nil || store.List()[0].PendingAnnouncement != "" {
		t.Fatal("expected direct public card", d)
	}
	log.add("11", d) // Discord creates this message from the interaction response.
	runBoard(t, h.Board)
	runBoard(t, h.Board)
	if fmt.Sprint(log.order["11"]) != "[3 4]" {
		t.Fatal(log.order)
	}
	d = slash("11", "azurowy amulet")
	if d["flags"] != 64 || d["embeds"] != nil || !strings.Contains(fmt.Sprint(d["content"]), "<#22>") {
		t.Fatal(d)
	}
	select {
	case <-h.MagicBoard.wake:
	default:
		t.Fatal("worker not notified")
	}
	runBoard(t, h.Board)
	log.failMethod = "POST"
	if h.MagicBoard.Sync(ctx, time.Now()) == nil {
		t.Fatal("expected POST error")
	}
	h, store = open()
	runBoard(t, h.MagicBoard)
	runBoard(t, h.MagicBoard)
	if fmt.Sprint(log.order["11"]) != "[3 4]" || fmt.Sprint(log.order["22"]) != "[5 6]" {
		t.Fatal(log.order)
	}
	card := log.messages["5"]
	if card["flags"] != nil || !strings.Contains(fmt.Sprint(card), "azurowy amulet") || strings.Contains(fmt.Sprint(card), "Zrobiony") ||
		log.messages["6"]["flags"] != float64(4096) || !strings.Contains(fmt.Sprint(log.messages["6"]), "Rejestr gildii") {
		t.Fatal(log.messages)
	}
	for _, it := range store.List() {
		if it.Version != 1 || it.PendingAnnouncement != "" {
			t.Fatal(it)
		}
	}
	h, _ = open()
	runBoard(t, h.Board)
	runBoard(t, h.MagicBoard)
	if log.id != 6 {
		t.Fatal("replayed after restart", log.order)
	}
	d = slash("22", "azurowy amulet")
	if d["flags"] != nil || !strings.Contains(fmt.Sprint(d["embeds"]), "azurowy amulet") {
		t.Fatal("expected a direct magic card", d)
	}
	log.add("22", d)
	runBoard(t, h.MagicBoard)
	if fmt.Sprint(log.order["22"]) != "[5 7 8]" {
		t.Fatal(log.order)
	}
}

func TestPickerAndExternalAdditionsCoalesceBoardOnly(t *testing.T) {
	log, open := boardFixture(t, false)
	h, store := open()
	ctx := context.Background()
	runBoard(t, h.Board)
	c, _ := catalog.Load("")
	entry, err := c.Resolve("zloty klucz", "key")
	if err != nil {
		t.Fatal(err)
	}
	var i Interaction
	i.Type, i.Guild, i.Channel, i.Member.User.ID, i.Member.Roles = 5, h.Guild, "11", "user", []string{"A"}
	i.Data.CustomID = "timer:add-save:" + entry.ID()
	i.Data.Components = []Component{{Component: &Component{CustomID: "location", Value: "@everyone"}}}
	if out := h.handle(ctx, i); out["type"] != 7 {
		t.Fatal(out)
	}
	for _, actor := range []string{"web/user", "mudlet/user"} {
		v, err := h.Router.Execute(ctx, core.Request{Module: "timer", Command: "add", Actor: actor, Params: map[string]string{"name": "azurowy amulet"}})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(v)
		if strings.Contains(string(raw), "pending_announcement") || strings.Contains(string(raw), "AnnouncementTarget") {
			t.Fatal("internal state leaked")
		}
	}
	if len(store.List()) != 3 {
		t.Fatal(store.List())
	}
	runBoard(t, h.Board)
	runBoard(t, h.Board)
	if fmt.Sprint(log.order["11"]) != "[2 3 4 5]" || fmt.Sprint(log.deleted) != "[1]" {
		t.Fatal(log.order, log.deleted)
	}
	for _, id := range []string{"2", "3", "4"} {
		d := log.messages[id]
		if d["flags"] != nil || !strings.Contains(fmt.Sprint(d["content"]), "Dodano") || fmt.Sprint(d["allowed_mentions"]) != "map[parse:[]]" {
			t.Fatal(d)
		}
	}
	if !strings.Contains(fmt.Sprint(log.messages["5"]), "3 przedmiotów") {
		t.Fatal(log.messages)
	}
	_, err = h.Router.Execute(ctx, core.Request{Module: "timer", Command: "edit", Params: map[string]string{"id": store.List()[0].ID, "hours": "144"}})
	if err != nil {
		t.Fatal(err)
	}
	runBoard(t, h.Board)
	if log.id != 5 {
		t.Fatal("editing sent a second card")
	}
}

func TestHiddenHistoryAndLostPostResponse(t *testing.T) {
	l, open := boardFixture(t, false)
	h, _ := open()
	b := h.Board
	runBoard(t, b)
	l.hideHistory = true
	ctx := context.Background()
	for n := 0; n < 2; n++ {
		if err := b.Sync(ctx, time.Now()); err == nil || !strings.Contains(err.Error(), "Read Message History") {
			t.Fatal("missing history diagnostic", err)
		}
	}
	if l.id != 1 || len(l.deleted) != 0 {
		t.Fatal("duplicate on missing permission", l.order)
	}
	l.hideHistory = false
	l.losePostResponse = true
	_, err := h.Router.Execute(ctx, core.Request{Module: "timer", Command: "add", Params: map[string]string{"name": "zloty klucz"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Sync(ctx, time.Now()); err == nil {
		t.Fatal("expected lost response")
	}
	h, _ = open()
	runBoard(t, h.Board)
	if fmt.Sprint(l.order["11"]) != "[2 3]" || !strings.Contains(fmt.Sprint(l.messages["2"]), "Dodano klucz") {
		t.Fatal(l.order)
	}
	l.add("11", M{"content": "gracz"})
	l.losePostResponse = true
	if err := h.Board.Sync(ctx, time.Now()); err == nil {
		t.Fatal("expected lost response")
	}
	runBoard(t, h.Board)
	if fmt.Sprint(l.order["11"]) != "[2 4 5]" || fmt.Sprint(l.deleted) != "[1 3]" {
		t.Fatal("repeated register", l.order, l.deleted)
	}
}

func TestNoAnnouncementAfterInvalidOrCancelledAdd(t *testing.T) {
	l, open := boardFixture(t, false)
	h, store := open()
	ctx := context.Background()
	runBoard(t, h.Board)
	req := core.Request{Module: "timer", Command: "add", Params: map[string]string{"name": "zloty klucz", "hours": "-1"}}
	if _, err := h.Router.Execute(ctx, req); err == nil || len(store.List()) != 0 {
		t.Fatal("invalid add accepted")
	}
	if len(h.Board.wake) > 0 {
		t.Fatal("notified on validation error")
	}
	req.Params["hours"] = "120"
	v, err := h.Router.Execute(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.Router.Execute(ctx, core.Request{Module: "timer", Command: "done", Params: map[string]string{"id": v.(timer.View).ID}}); err != nil {
		t.Fatal(err)
	}
	runBoard(t, h.Board)
	if l.id != 1 || store.List()[0].PendingAnnouncement != "" {
		t.Fatal("announced stale key")
	}
}
