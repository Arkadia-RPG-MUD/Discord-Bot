package discord

import (
	"arkadia-bot/internal/calendar"
	"arkadia-bot/internal/timer"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ReminderConfig uses real hours for expiry thresholds and local wall time for quiet hours.
type ReminderConfig struct {
	Calendar             *calendar.Service
	Channel, Token, Path string
	Hours                []int
	Kinds                map[string]bool
	Zone                 *time.Location
	QuietStart, QuietEnd int // minutes since local midnight; equal means no quiet hours
}

func ParseReminderHours(raw string) ([]int, error) {
	seen := map[int]bool{}
	var out []int
	for _, part := range strings.Split(raw, ",") {
		n, e := strconv.Atoi(strings.TrimSpace(part))
		if e != nil || n < 1 || n > 8760 {
			return nil, fmt.Errorf("REMINDER_HOURS: expected comma-separated integers 1-8760")
		}
		if !seen[n] {
			out = append(out, n)
			seen[n] = true
		}
	}
	sort.Ints(out)
	return out, nil
}
func ParseQuietTime(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	parts := strings.Split(raw, ":")
	if len(parts) > 2 {
		return 0, fmt.Errorf("invalid quiet hour: %q", raw)
	}
	h, e := strconv.Atoi(parts[0])
	m := 0
	if e != nil || h < 0 || h > 23 {
		return 0, fmt.Errorf("invalid quiet hour: %q", raw)
	}
	if len(parts) == 2 {
		m, e = strconv.Atoi(parts[1])
		if e != nil || m < 0 || m > 59 {
			return 0, fmt.Errorf("invalid quiet hour: %q", raw)
		}
	}
	return h*60 + m, nil
}
func (c ReminderConfig) quiet(now time.Time) bool {
	t := now.In(c.Zone)
	m := t.Hour()*60 + t.Minute()
	if c.QuietStart == c.QuietEnd {
		return false
	}
	if c.QuietStart < c.QuietEnd {
		return m >= c.QuietStart && m < c.QuietEnd
	}
	return m >= c.QuietStart || m < c.QuietEnd
}

type reminderRecord struct {
	Expires time.Time `json:"expires"`
	Hours   int       `json:"hours"`
}
type reminderState struct {
	Channel  string                    `json:"channel"`
	Sent     map[string]reminderRecord `json:"sent"`
	Holidays map[string]int64          `json:"holidays,omitempty"`
}
type ReminderWorker struct {
	cfg           ReminderConfig
	store         timer.Store
	state         reminderState
	loaded, dirty bool
	base          string
	client        *http.Client
	now           func() time.Time
}

func NewReminderWorker(store timer.Store, c ReminderConfig) *ReminderWorker {
	if c.Zone == nil {
		c.Zone = time.UTC
	}
	c.Hours = append([]int(nil), c.Hours...)
	sort.Ints(c.Hours)
	if c.Calendar != nil {
		c.Calendar.SetReminderDelivery(c.Channel, c.QuietStart, c.QuietEnd)
	}
	return &ReminderWorker{cfg: c, store: store, base: "https://discord.com/api/v10", client: &http.Client{Timeout: 12 * time.Second}, now: time.Now}
}
func (w *ReminderWorker) load() error {
	if w.loaded {
		return nil
	}
	s := reminderState{Channel: w.cfg.Channel, Sent: map[string]reminderRecord{}}
	raw, e := os.ReadFile(w.cfg.Path)
	if e == nil {
		if e = json.Unmarshal(raw, &s); e != nil {
			return e
		}
		if s.Sent == nil {
			return fmt.Errorf("reminder state invalid or belongs to another channel")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	for _, r := range s.Sent {
		if r.Hours < 1 || r.Expires.IsZero() {
			return fmt.Errorf("invalid reminder state record")
		}
	}
	if s.Holidays == nil {
		s.Holidays = map[string]int64{}
	}
	for key, start := range s.Holidays {
		if key == "" || start <= 0 {
			return fmt.Errorf("invalid holiday reminder state")
		}
	}
	// Keep deduplication history when an administrator moves the notification channel.
	if s.Channel != w.cfg.Channel {
		s.Channel = w.cfg.Channel
		w.dirty = true
	}
	w.state = s
	w.loaded = true
	return nil
}
func (w *ReminderWorker) save() error {
	dir := filepath.Dir(w.cfg.Path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".reminders-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = json.NewEncoder(f).Encode(w.state); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), w.cfg.Path); e != nil {
		return e
	}
	if d, e := os.Open(dir); e == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	w.dirty = false
	return nil
}

// Choose the most urgent crossed threshold, never replay older thresholds for the same expiry.
func (w *ReminderWorker) due(i timer.Item, now time.Time) int {
	if !w.cfg.Kinds[i.Kind] || i.Status(now) != "active" {
		return 0
	}
	left := i.Expires().Sub(now)
	for _, h := range w.cfg.Hours {
		if left <= time.Duration(h)*time.Hour {
			if old, ok := w.state.Sent[i.ID]; ok && old.Expires.Equal(i.Expires()) && old.Hours <= h {
				return 0
			}
			return h
		}
	}
	return 0
}

// Never let user-supplied values generate additional mentions, including @everyone/@here.
func reminderText(s string, n int) string { return md(strings.ReplaceAll(short(s, n), "@", "＠")) }
func (w *ReminderWorker) send(ctx context.Context, i timer.Item, h int, now time.Time) error {
	kind := "Klucz"
	symbol := "🔑"
	if i.Kind == "magic" {
		kind = "Magia"
		symbol = "🔮"
	}
	shared := "tylko nasz"
	if len(i.Allies) > 0 {
		shared = reminderText(strings.Join(i.Allies, ", "), 120)
	}
	loc := reminderText(i.Location, 160)
	if loc == "" {
		loc = "—"
	}
	content := fmt.Sprintf("@here\n%s **%s niedługo wygasa!**\n**%s**\nPozostało: **%.1f h** (próg %d h)\nWygasa: <t:%d:F> (<t:%d:R>)\nWspólny: %s · Wyjęcie: %s\nSprawdź, czy można jeszcze wykorzystać przedmiot.", symbol, kind, reminderText(i.Name, 150), i.Expires().Sub(now).Hours(), h, i.Expires().Unix(), i.Expires().Unix(), shared, loc)
	id := fmt.Sprintf("%s/%s/%d", i.ID, i.Expires().UTC().Format(time.RFC3339Nano), h)
	return w.postReminder(ctx, content, id, true, i.Expires())
}

func (w *ReminderWorker) postReminder(ctx context.Context, content, id string, here bool, deadline time.Time) error {
	mentions := []string{}
	if here {
		mentions = append(mentions, "everyone")
	}
	nonce := fmt.Sprintf("%x", sha256.Sum256([]byte(w.cfg.Channel+"/"+id)))[:24]
	raw, e := json.Marshal(M{"content": content, "allowed_mentions": M{"parse": mentions}, "nonce": nonce, "enforce_nonce": true})
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, w.base+"/channels/"+w.cfg.Channel+"/messages", bytes.NewReader(raw))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bot "+w.cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	// Recheck local time immediately before dispatch, including when a prior HTTP request was slow.
	if now := w.now(); w.cfg.quiet(now) || !now.Before(deadline) {
		return errReminderDeferred
	}
	res, e := w.client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 65536))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Discord reminder POST status %d", res.StatusCode)
	}
	return nil
}

var errReminderDeferred = fmt.Errorf("reminder deferred")

func (w *ReminderWorker) prepare() error {
	if e := w.load(); e != nil {
		return e
	}
	if w.dirty {
		return w.save()
	}
	return nil
}

// Both schedules share one serial worker and one atomic delivery journal.
func (w *ReminderWorker) Sync(ctx context.Context) error {
	return errors.Join(w.syncTimers(ctx), w.syncHolidays(ctx))
}

func (w *ReminderWorker) syncTimers(ctx context.Context) error {
	if err := w.prepare(); err != nil {
		return err
	}
	items := w.store.List()
	now := w.now()
	active := map[string]bool{}
	for _, i := range items {
		if i.Status(now) == "active" {
			active[i.ID] = true
		}
	}
	for id := range w.state.Sent {
		if !active[id] {
			delete(w.state.Sent, id)
			w.dirty = true
		}
	}
	if w.dirty {
		if e := w.save(); e != nil {
			return e
		}
	}
	if w.cfg.quiet(now) {
		return nil
	}
	sort.Slice(items, func(a, b int) bool { return items[a].Expires().Before(items[b].Expires()) })
	for _, candidate := range items {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		now = w.now()
		if w.cfg.quiet(now) {
			return nil
		}
		// Re-read to avoid sending obsolete reminders for deleted/edited records.
		i, e := w.store.Get(candidate.ID)
		if e != nil {
			continue
		}
		h := w.due(i, now)
		if h == 0 {
			continue
		}
		if e = w.send(ctx, i, h, now); e == errReminderDeferred {
			continue
		} else if e != nil {
			return e
		}
		w.state.Sent[i.ID] = reminderRecord{Expires: i.Expires(), Hours: h}
		w.dirty = true
		if e = w.save(); e != nil {
			return e
		}
	}
	return nil
}
func (w *ReminderWorker) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	var holidayTick <-chan time.Time
	if w.cfg.Calendar != nil {
		h := time.NewTicker(10 * time.Second)
		defer h.Stop()
		holidayTick = h.C
	}
	err := w.Sync(ctx)
	for {
		if err != nil && ctx.Err() == nil {
			log.Printf("discord reminders: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			err = w.syncTimers(ctx)
		case <-holidayTick:
			err = w.syncHolidays(ctx)
		}
	}
}
