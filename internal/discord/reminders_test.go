package discord

import (
	"arkadia-bot/internal/timer"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReminderThresholdsQuietAndRestart(t *testing.T) {
	zone, e := time.LoadLocation("Europe/Warsaw")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, zone)
	dir := t.TempDir()
	s, e := timer.Open(filepath.Join(dir, "items.json"))
	if e != nil {
		t.Fatal(e)
	}
	expiry := now.Add(48 * time.Hour)
	i := timer.Item{ID: "a", Kind: "key", Name: "klucz @everyone <@123> @here", Location: "@everyone", TakenAt: expiry.Add(-120 * time.Hour), Hours: 120}
	if e = s.Create(i); e != nil {
		t.Fatal(e)
	}
	m := i
	m.ID = "m"
	m.Kind = "magic"
	if e = s.Create(m); e != nil {
		t.Fatal(e)
	}
	var received []string
	fail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/channels/123/messages" || r.Header.Get("Authorization") != "Bot test" {
			t.Error("bad endpoint/auth")
		}
		var p struct {
			Content string
			Allowed struct{ Parse []string } `json:"allowed_mentions"`
			Nonce   string
			Enforce bool `json:"enforce_nonce"`
		}
		if e := json.NewDecoder(r.Body).Decode(&p); e != nil {
			t.Error(e)
		}
		if !strings.HasPrefix(p.Content, "@here\n") || strings.Count(p.Content, "@here") != 1 || strings.Contains(p.Content, "@everyone") || strings.Contains(p.Content, "<@123>") || len(p.Allowed.Parse) != 1 || p.Allowed.Parse[0] != "everyone" || !p.Enforce || len(p.Nonce) != 24 {
			t.Errorf("unsafe payload: %+v", p)
		}
		if fail {
			w.WriteHeader(429)
			return
		}
		received = append(received, p.Content)
		w.WriteHeader(200)
	}))
	defer server.Close()
	cfg := ReminderConfig{Channel: "123", Token: "test", Path: filepath.Join(dir, "state.json"), Hours: []int{1, 6, 12, 24, 48}, Kinds: map[string]bool{"key": true}, Zone: zone, QuietStart: 23 * 60, QuietEnd: 6 * 60}
	newWorker := func() *ReminderWorker {
		w := NewReminderWorker(s, cfg)
		w.base = server.URL
		w.now = func() time.Time { return now }
		return w
	}
	w := newWorker()
	sync := func() {
		t.Helper()
		if e := w.Sync(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
	check := func(n int, phrase string) {
		t.Helper()
		if len(received) != n {
			t.Fatalf("got %d notifications, want %d", len(received), n)
		}
		if n > 0 && !strings.Contains(received[n-1], phrase) {
			t.Fatalf("missing %q: %s", phrase, received[n-1])
		}
	}
	sync()
	check(1, "próg 48 h")
	sync()
	w = newWorker()
	sync()
	check(1, "próg 48 h")
	now = expiry.Add(-24 * time.Hour)
	fail = true
	if e = w.Sync(context.Background()); e == nil {
		t.Fatal("expected error")
	}
	fail = false
	sync()
	check(2, "próg 24 h")
	now = expiry.Add(-12 * time.Hour)
	sync()
	check(2, "próg 24 h") // midnight, quiet
	now = expiry.Add(-6 * time.Hour)
	sync()
	check(3, "próg 6 h") // 06:00, coalesce 12 and 6
	now = expiry.Add(-time.Hour)
	sync()
	check(4, "próg 1 h")
	now = expiry
	sync()
	check(4, "próg 1 h")
}

func TestReminderEditedExpiryAndRemoved(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	s, _ := timer.Open(filepath.Join(dir, "items.json"))
	i := timer.Item{ID: "a", Kind: "key", TakenAt: now.Add(-4 * 24 * time.Hour), Hours: 120}
	_ = s.Create(i)
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count++; w.WriteHeader(200) }))
	defer server.Close()
	w := NewReminderWorker(s, ReminderConfig{Channel: "123", Token: "t", Path: filepath.Join(dir, "state.json"), Hours: []int{1, 6, 12, 24, 48}, Kinds: map[string]bool{"key": true}})
	w.base = server.URL
	w.now = func() time.Time { return now }
	sync := func() {
		t.Helper()
		if e := w.Sync(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
	sync()
	if count != 1 {
		t.Fatal(count)
	}
	_, _ = s.Update("a", func(i timer.Item) (timer.Item, error) { i.Location = "new"; return i, nil })
	sync()
	if count != 1 {
		t.Fatal("location change resent")
	}
	_, _ = s.Update("a", func(i timer.Item) (timer.Item, error) { i.Hours += 6; return i, nil })
	sync()
	if count != 2 {
		t.Fatal("new expiry not scheduled")
	}
	_, _ = s.Update("a", func(i timer.Item) (timer.Item, error) { i.Archived = true; return i, nil })
	sync()
	if count != 2 || len(w.state.Sent) != 0 {
		t.Fatal("archived reminder")
	}
}

func TestQuietBoundaries(t *testing.T) {
	c := ReminderConfig{Zone: time.UTC, QuietStart: 23 * 60, QuietEnd: 6 * 60}
	for _, x := range []struct {
		h, m int
		want bool
	}{{22, 59, false}, {23, 0, true}, {0, 0, true}, {5, 59, true}, {6, 0, false}} {
		if c.quiet(time.Date(2026, 1, 1, x.h, x.m, 0, 0, time.UTC)) != x.want {
			t.Fatal(x)
		}
	}
	c.QuietStart = 8 * 60
	c.QuietEnd = 10 * 60
	if !c.quiet(time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)) {
		t.Fatal("day quiet")
	}
	c.QuietEnd = c.QuietStart
	if c.quiet(time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)) {
		t.Fatal("disabled quiet")
	}
	if h, e := ParseReminderHours("48,1,6,1"); e != nil || len(h) != 3 || h[0] != 1 {
		t.Fatal(h, e)
	}
	if _, e := ParseReminderHours("0"); e == nil {
		t.Fatal("invalid hours")
	}
	if _, e := ParseQuietTime("24:00"); e == nil {
		t.Fatal("invalid time")
	}
}
