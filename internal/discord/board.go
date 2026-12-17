package discord

import (
	"arkadia-bot/internal/calendar"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type boardState struct {
	Channel    string `json:"channel"`
	ID         string `json:"message_id"`
	PreviousID string `json:"previous_message_id,omitempty"`
}
type Board struct {
	router                            *core.Router
	guild, channel, token, path, base string
	kind, legacyPath                  string
	client                            *http.Client
	store                             timer.Store
	wake                              chan struct{}
	mu                                sync.Mutex
	state                             boardState
	fingerprint                       [32]byte
	last                              time.Time
	loaded, unsaved                   bool
	published                         atomic.Value
}

func NewBoard(r *core.Router, g, ch, token, path string) *Board {
	return &Board{router: r, wake: make(chan struct{}, 1), guild: g, channel: ch, token: token, path: path, base: "https://discord.com/api/v10", client: &http.Client{Timeout: 12 * time.Second}}
}

// Keep state per channel; adopt the old shared message only if its channel matches.
func NewKindBoard(r *core.Router, g, ch, token, path, kind string) *Board {
	b := NewBoard(r, g, ch, token, path+"."+ch+".json")
	b.kind = kind
	b.legacyPath = path
	return b
}
func NewCalendarBoard(r *core.Router, g, ch, token, path string) *Board {
	b := NewBoard(r, g, ch, token, path+"."+ch+".json")
	b.kind = "calendar"
	return b
}

// Keep the original calendar state and all existing links intact.
func NewClockBoard(r *core.Router, g, ch, token, path string) *Board {
	b := NewBoard(r, g, ch, token, path+".clock."+ch+".json")
	b.kind = "clock"
	return b
}

func (b *Board) Link() string {
	if v := b.published.Load(); v != nil {
		return v.(string)
	}
	return ""
}
func (b *Board) load() error {
	if b.loaded {
		return nil
	}
	raw, e := os.ReadFile(b.path)
	if os.IsNotExist(e) && b.legacyPath != "" {
		if old, err := os.ReadFile(b.legacyPath); err == nil {
			var v boardState
			if json.Unmarshal(old, &v) == nil && v.Channel == b.channel {
				raw = old
				b.unsaved = true
				e = nil
			}
		}
	}
	if e == nil {
		if e = json.Unmarshal(raw, &b.state); e != nil {
			return e
		}
		if b.state.Channel != b.channel {
			return fmt.Errorf("board state belongs to another channel; move state file before changing channel")
		}
		if !messageID(b.state.ID) || (b.state.PreviousID != "" && (!messageID(b.state.PreviousID) || b.state.ID == b.state.PreviousID)) {
			return fmt.Errorf("invalid board message id")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	b.loaded = true
	if b.state.ID != "" {
		b.publishLink()
	}
	return nil
}
func (b *Board) save() error {
	if e := os.MkdirAll(filepath.Dir(b.path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(b.path), ".board-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = json.NewEncoder(f).Encode(b.state); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), b.path)
}
func (b *Board) request(ctx context.Context, method, path string, p M) (int, []byte, error) {
	var body io.Reader
	if p != nil {
		raw, err := json.Marshal(p)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(raw)
	}
	req, e := http.NewRequestWithContext(ctx, method, b.base+path, body)
	if e != nil {
		return 0, nil, e
	}
	req.Header.Set("Authorization", "Bot "+b.token)
	req.Header.Set("Content-Type", "application/json")
	res, e := b.client.Do(req)
	if e != nil {
		return 0, nil, e
	}
	defer res.Body.Close()
	out, e := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	return res.StatusCode, out, e
}

func messageID(id string) bool {
	n, err := strconv.ParseUint(id, 10, 64)
	return err == nil && n > 0
}

func (b *Board) route() string { return "/channels/" + b.channel + "/messages" }

func unknownMessage(status int, body []byte) bool {
	var api struct {
		Code int `json:"code"`
	}
	return status == http.StatusNotFound && json.Unmarshal(body, &api) == nil && api.Code == 10008
}

// Rotate the nonce with the old board ID, but reuse it on an uncertain retry.
// Additions have their own namespace and never share nonces with a board.
func (b *Board) post(ctx context.Context, data M, key string) (string, error) {
	data["nonce"] = fmt.Sprintf("%x", sha256.Sum256([]byte(b.channel+"/"+key)))[:24]
	data["enforce_nonce"] = true
	status, body, err := b.request(ctx, http.MethodPost, b.route(), data)
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("Discord POST status %d", status)
	}
	var result struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(body, &result) != nil || !messageID(result.ID) {
		return "", fmt.Errorf("Discord POST: invalid message ID")
	}
	return result.ID, nil
}

// Never delete the old board until the replacement and its cleanup task
// are durable. A restart can safely repeat DELETE after a lost response.
func (b *Board) finishMove(ctx context.Context) error {
	if b.unsaved {
		if err := b.save(); err != nil {
			return err
		}
		b.unsaved = false
	}
	if b.state.PreviousID == "" {
		return nil
	}
	status, body, err := b.request(ctx, http.MethodDelete, b.route()+"/"+b.state.PreviousID, nil)
	if err != nil {
		return err
	}
	if (status < 200 || status >= 300) && !unknownMessage(status, body) {
		return fmt.Errorf("Discord board DELETE status %d", status)
	}
	b.state.PreviousID = ""
	b.unsaved = true
	if err := b.save(); err != nil {
		return err
	}
	b.unsaved = false
	return nil
}

// Only the last message ID matters. An empty array also occurs without
// Read Message History and must never trigger a blind repost.
func (b *Board) latest(ctx context.Context) (string, error) {
	status, body, err := b.request(ctx, http.MethodGet, b.route()+"?limit=1", nil)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("Discord board GET status %d (check View Channel and Read Message History)", status)
	}
	var messages []struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(body, &messages) != nil || messages == nil || len(messages) > 1 {
		return "", fmt.Errorf("invalid Discord message history")
	}
	if len(messages) == 0 {
		return "", nil
	}
	if !messageID(messages[0].ID) {
		return "", fmt.Errorf("invalid Discord last message ID")
	}
	return messages[0].ID, nil
}

func (b *Board) Sync(ctx context.Context, now time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return err
	}
	if err := b.finishMove(ctx); err != nil {
		return err
	}
	var data M
	var raw []byte
	timers := b.kind != "calendar" && b.kind != "clock"
	var move, verify bool
	var historyErr error
	if !timers {
		v, err := b.router.Execute(ctx, core.Request{Module: "calendar", Command: "list", Params: map[string]string{"domain": "all"}})
		if err != nil {
			return err
		}
		views, ok := v.([]calendar.View)
		if !ok {
			return fmt.Errorf("invalid calendar response")
		}
		data = calendarData(views, b.kind == "clock")
		raw, _ = json.Marshal(data)
	} else {
		v, err := b.router.Execute(ctx, core.Request{Module: "timer", Command: "list", Params: map[string]string{"kind": b.kind}})
		if err != nil {
			return err
		}
		items := v.([]timer.View)
		sent, err := b.announce(ctx, items)
		if err != nil {
			return err
		}
		move = sent
		if b.state.ID != "" && !move {
			latest, err := b.latest(ctx)
			if err != nil {
				return err
			}
			lastID, _ := strconv.ParseUint(latest, 10, 64)
			currentID, _ := strconv.ParseUint(b.state.ID, 10, 64)
			move = lastID > currentID
			// A deleted board can expose an older message or an empty channel.
			// PATCH distinguishes that case from a stale/hidden history.
			verify = lastID < currentID
			if latest == "" {
				historyErr = fmt.Errorf("empty Discord history for existing board (check Read Message History)")
			}
		}
		snapshot := append([]timer.View{}, items...)
		for n := range snapshot {
			snapshot[n].RemainingHours = 0
		}
		raw, _ = json.Marshal(snapshot)
		data = (Handler{}).listData(items, b.kind, 0, true)["data"].(M)
		data["content"] = boardHeading(now)
	}
	fp := sha256.Sum256(raw)
	old := b.state.ID
	if old != "" && !move {
		if !verify && fp == b.fingerprint && now.Sub(b.last) < time.Hour {
			return nil
		}
		status, body, err := b.request(ctx, http.MethodPatch, b.route()+"/"+old, data)
		if err != nil {
			return err
		}
		if status >= 200 && status < 300 {
			b.last = now
			b.fingerprint = fp
			return historyErr
		}
		if !unknownMessage(status, body) {
			return fmt.Errorf("Discord board PATCH status %d", status)
		}
		b.published.Store("")
	}

	if timers {
		data["flags"] = 1 << 12 // SUPPRESS_NOTIFICATIONS only on the register.
	}
	id, err := b.post(ctx, data, "board/"+b.kind+"/"+old)
	if err != nil {
		return err
	}
	if id == old {
		return fmt.Errorf("Discord returned previous board ID")
	}
	b.state = boardState{Channel: b.channel, ID: id}
	if move {
		b.state.PreviousID = old
	}
	b.publishLink()
	b.unsaved = true
	b.last = now
	b.fingerprint = fp
	return b.finishMove(ctx)
}

func (b *Board) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if e := b.Sync(ctx, time.Now()); e != nil && ctx.Err() == nil {
			log.Printf("discord board %s: %v", b.channel, e)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-b.wake:
		case <-ticker.C:
		}
	}
}

func boardHeading(now time.Time) string {
	return fmt.Sprintf("**Rejestr gildii — aktualizacja <t:%d:R>**", now.Unix())
}

func (b *Board) publishLink() {
	b.published.Store("https://discord.com/channels/" + b.guild + "/" + b.channel + "/" + b.state.ID)
}
