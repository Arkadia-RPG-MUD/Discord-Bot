package discord

import (
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/calendar"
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
	Channel string `json:"channel"`
	ID      string `json:"message_id"`
}
type Board struct {
	router                            *core.Router
	guild, channel, token, path, base string
	kind, legacyPath                  string
	client                            *http.Client
	mu                                sync.Mutex
	state                             boardState
	fingerprint                       [32]byte
	last                              time.Time
	loaded, unsaved                  bool
	published                         atomic.Value
}

func NewBoard(r *core.Router, g, ch, token, path string) *Board {
	return &Board{router: r, guild: g, channel: ch, token: token, path: path, base: "https://discord.com/api/v10", client: &http.Client{Timeout: 12 * time.Second}}
}

// Keep state per channel; adopt the old shared message only if its channel matches.
func NewKindBoard(r *core.Router, g, ch, token, path, kind string) *Board {
	b := NewBoard(r, g, ch, token, path+"."+ch+".json")
	b.kind = kind
	b.legacyPath = path
	return b
}
func NewCalendarBoard(r *core.Router, g, ch, token, path string) *Board {
	b := NewBoard(r,g,ch,token,path+"."+ch+".json")
	b.kind="calendar"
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
		if _, e = strconv.ParseUint(b.state.ID, 10, 64); e != nil {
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
	raw, _ := json.Marshal(p)
	req, e := http.NewRequestWithContext(ctx, method, b.base+path, bytes.NewReader(raw))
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
	out, e := io.ReadAll(io.LimitReader(res.Body, 65536))
	return res.StatusCode, out, e
}
func (b *Board) Sync(ctx context.Context, now time.Time) error {
	// A single worker owns message creation and edits; mutex also protects Link().
	b.mu.Lock()
	defer b.mu.Unlock()
	if e := b.load(); e != nil {
		return e
	}
	var data M
	var raw []byte
	if b.kind == "calendar" || b.kind == "clock" {
		v, err := b.router.Execute(ctx, core.Request{Module:"calendar",Command:"list",Params:map[string]string{"domain":"all"}})
		if err != nil {return err}
		views,ok:=v.([]calendar.View);if !ok{return fmt.Errorf("invalid calendar response")}
		data = calendarData(views, b.kind == "clock")
		raw,_=json.Marshal(data)
	} else {
		v, err := b.router.Execute(ctx, core.Request{Module: "timer", Command: "list", Params: map[string]string{"kind": b.kind}})
		if err != nil { return err }
		items := v.([]timer.View)
		snapshot := append([]timer.View{}, items...)
		for n := range snapshot { snapshot[n].RemainingHours = 0 }
		raw, _ = json.Marshal(snapshot)
		data = (Handler{}).listData(items, b.kind, 0, true)["data"].(M)
		data["content"] = "**Rejestr gildii — aktualizacja <t:" + strconv.FormatInt(now.Unix(), 10) + ":R>**"
	}
	fp := sha256.Sum256(raw)
	if b.state.ID != "" && fp == b.fingerprint && now.Sub(b.last) < time.Hour {return nil}
	route := "/channels/" + b.channel + "/messages"
	if b.state.ID != "" {
		status, body, e := b.request(ctx, "PATCH", route+"/"+b.state.ID, data)
		if e != nil {
			return e
		}
		if status >= 200 && status < 300 {
			if b.unsaved {
				if e = b.save(); e != nil {
					return e
				}
				b.unsaved = false
			}
			b.last = now
			b.fingerprint = fp
			return nil
		}
		var api struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(body, &api)
		if status != 404 || api.Code != 10008 {
			return fmt.Errorf("Discord board PATCH status %d", status)
		}
		b.state.ID = ""
		b.published.Store("")
	}
	// Discord nonce prevents duplicate messages on short network retries.
	key := b.channel + "/arkadia-board"
	if b.kind == "calendar" || b.kind == "clock" {
		key += "/" + b.kind
	}
	nonce := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))[:24]
	data["nonce"] = nonce
	data["enforce_nonce"] = true
	status, body, e := b.request(ctx, "POST", route, data)
	if e != nil {
		return e
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("Discord board POST status %d", status)
	}
	var result struct {
		ID string `json:"id"`
	}
	if e = json.Unmarshal(body, &result); e != nil || result.ID == "" {
		return fmt.Errorf("Discord board: missing message ID")
	}
	b.state = boardState{Channel: b.channel, ID: result.ID}
	b.publishLink()
	b.unsaved = true
	if e = b.save(); e != nil {
		return e
	}
	b.unsaved = false
	b.last = now
	b.fingerprint = fp
	return nil
}
func (b *Board) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if e := b.Sync(ctx, time.Now()); e != nil && ctx.Err() == nil {
			log.Printf("discord board: %v", e)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (b *Board) publishLink() {
	b.published.Store("https://discord.com/channels/" + b.guild + "/" + b.channel + "/" + b.state.ID)
}
