package ui

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
)

// Allowlist for unauthenticated pages. Keep the full calendar views, observations,
// event lists, statistics and access-controlled navigation out of this type.
type RegionClock struct {
	Name      string `json:"name"`
	Hour      string `json:"hour"`
	Date      string `json:"date"`
	Tomorrow  string `json:"tomorrow"`
	DaySecond int64  `json:"day_second"`
	Approx    bool   `json:"approx"`
}

type WorldStatus struct {
	NowMS    int64          `json:"now_ms"`
	Clocks   [2]RegionClock `json:"clocks"`
	BornAt   int64          `json:"born_at"`
	Restart  string         `json:"restart"`
	Darkness int            `json:"darkness"`
	Reading  string         `json:"reading"`
	Stale    bool           `json:"stale"`
	Window   string         `json:"window"`
	Basis    string         `json:"basis"`
}

func Elapsed(seconds int64) string {
	seconds = max(0, seconds)
	days := seconds / 86400
	prefix := ""
	if days == 1 {
		prefix = "1 dzień "
	} else if days > 1 {
		prefix = fmt.Sprintf("%d dni ", days)
	}
	return fmt.Sprintf("%s%02d:%02d:%02d", prefix, seconds/3600%24, seconds/60%60, seconds%60)
}

func (s WorldStatus) Uptime() string {
	if s.BornAt == 0 {
		return "—"
	}
	return Elapsed(s.NowMS/1000 - s.BornAt)
}

//go:embed world.html
var worldHTML string

//go:embed world.js
var worldJS []byte

var worldTemplate = template.Must(template.New("world").Parse(worldHTML))

type worldKey struct{}

// WithWorld stores a lazy provider so API calls and static assets don't
// acquire the calendar mutex. The login page never requires navigation.
func WithWorld(r *http.Request, read func() WorldStatus) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), worldKey{}, read))
}

func worldBar(r *http.Request) template.HTML {
	read, _ := r.Context().Value(worldKey{}).(func() WorldStatus)
	if read == nil {
		return ""
	}
	status := read()
	initial, err := json.Marshal(status)
	if err != nil {
		return ""
	}
	var out bytes.Buffer
	if err := worldTemplate.Execute(&out, struct {
		WorldStatus
		Initial string
	}{status, string(initial)}); err != nil {
		return ""
	}
	return template.HTML(out.String())
}

func ServeWorld(w http.ResponseWriter, r *http.Request, read func() WorldStatus) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(read())
	}
}
