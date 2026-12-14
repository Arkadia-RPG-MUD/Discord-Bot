// Package radar provides opt-in, ephemeral in-game position sharing.
package radar

import (
	"arkadia-bot/internal/buildinfo"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

//go:embed index.html
var page []byte

//go:embed radar.js
var script []byte

//go:embed radar.css
var style []byte

type Room struct {
	ID    int    `json:"id"`
	Area  int    `json:"area"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Z     int    `json:"z"`
	Name  string `json:"name"`
	Exits []int  `json:"exits"`
}
type Area struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}
type Map struct {
	Areas []Area `json:"areas"`
	Rooms []Room `json:"rooms"`
}
type Player struct {
	Name    string    `json:"name"`
	RoomID  int       `json:"room_id"`
	Area    int       `json:"area"`
	Z       int       `json:"z"`
	Updated time.Time `json:"updated"`
}
type update struct {
	RoomID int   `json:"room_id"`
	Seq    int64 `json:"seq"`
	Active *bool `json:"active"`
}
type session struct {
	Seq    int64
	Player *Player
}
type Config struct {
	MapFile, PlayersFile, ViewerUser, ViewerPassword, AdminUser, AdminPassword string
	TTL                                                                        time.Duration
}
type Service struct {
	cfg         Config
	credentials map[[32]byte]string
	rooms       map[int]Room
	planes      map[[2]int][]Room
	areas       []Area
	mu          sync.Mutex
	sessions    map[string]session
	now         func() time.Time
}

func readJSON(path string, limit int64, dst any) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil {
		return e
	}
	if int64(len(b)) > limit {
		return fmt.Errorf("file too large: %s", path)
	}
	return json.Unmarshal(b, dst)
}
func Open(c Config) (*Service, error) {
	if c.TTL < 20*time.Second || c.TTL > 10*time.Minute || c.ViewerUser == "" || len(c.ViewerPassword) < 16 || c.ViewerUser == c.AdminUser || c.ViewerPassword == c.AdminPassword {
		return nil, fmt.Errorf("radar: distinct viewer credentials (password >=16) and TTL 20–600s required")
	}
	s := &Service{cfg: c, credentials: map[[32]byte]string{}, rooms: map[int]Room{}, planes: map[[2]int][]Room{}, sessions: map[string]session{}, now: time.Now}
	var players map[string]string
	if e := readJSON(c.PlayersFile, 1<<20, &players); e != nil {
		return nil, fmt.Errorf("radar players: %w", e)
	}
	if len(players) == 0 || len(players) > 500 {
		return nil, fmt.Errorf("radar: configure 1–500 players")
	}
	for name, token := range players {
		if strings.TrimSpace(name) != name || name == "" || len(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 || len(token) < 32 || strings.ContainsAny(token, " \t\r\n") || token == c.ViewerPassword || token == c.AdminPassword {
			return nil, fmt.Errorf("radar: invalid player name or token")
		}
		h := sha256.Sum256([]byte(token))
		if _, ok := s.credentials[h]; ok {
			return nil, fmt.Errorf("radar: duplicate token")
		}
		s.credentials[h] = name
	}
	var m Map
	if e := readJSON(c.MapFile, 128<<20, &m); e != nil {
		return nil, fmt.Errorf("radar map: %w", e)
	}
	if len(m.Rooms) == 0 || len(m.Rooms) > 500000 {
		return nil, fmt.Errorf("radar: invalid room count")
	}
	areaIDs := map[int]bool{}
	for _, a := range m.Areas {
		if areaIDs[a.ID] {
			return nil, fmt.Errorf("radar: duplicate area %d", a.ID)
		}
		areaIDs[a.ID] = true
		s.areas = append(s.areas, a)
	}
	for _, r := range m.Rooms {
		if r.ID <= 0 || r.X < -1000000 || r.X > 1000000 || r.Y < -1000000 || r.Y > 1000000 || r.Z < -10000 || r.Z > 10000 {
			return nil, fmt.Errorf("radar: invalid room %d", r.ID)
		}
		if _, ok := s.rooms[r.ID]; ok {
			return nil, fmt.Errorf("radar: duplicate room %d", r.ID)
		}
		if !areaIDs[r.Area] {
			areaIDs[r.Area] = true
			s.areas = append(s.areas, Area{r.Area, fmt.Sprintf("Area %d", r.Area)})
		}
		s.rooms[r.ID] = r
		p := [2]int{r.Area, r.Z}
		s.planes[p] = append(s.planes[p], r)
	}
	sort.Slice(s.areas, func(i, j int) bool { return s.areas[i].Name < s.areas[j].Name })
	return s, nil
}
func (s *Service) Summary() string {
	return fmt.Sprintf("%d rooms, %d areas, %d configured players; TTL %s", len(s.rooms), len(s.areas), len(s.credentials), s.cfg.TTL)
}

// RegisterDisabled distinguishes a disabled module from a missing proxy route.
func RegisterDisabled(m *http.ServeMux) {
	disabled := func(w http.ResponseWriter, r *http.Request) {
		common(w)
		http.Error(w, "Radar disabled (RADAR_ENABLED=false)", http.StatusServiceUnavailable)
	}
	for _, path := range []string{"/radar", "/radar/", "/api/v1/map/"} {
		m.HandleFunc(path, disabled)
	}
}

func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("/radar", s.web)
	m.HandleFunc("/radar/{$}", s.web)
	m.HandleFunc("/radar/radar.js", s.web)
	m.HandleFunc("/radar/radar.css", s.web)
	m.HandleFunc("/api/v1/map/position", s.position)
	m.HandleFunc("/api/v1/map/players", s.web)
	m.HandleFunc("/api/v1/map/areas", s.web)
	m.HandleFunc("/api/v1/map/rooms", s.web)
}
func eq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func common(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
}
func jsonOut(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
func (s *Service) position(w http.ResponseWriter, r *http.Request) {
	common(w)
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	name, exists := s.credentials[sha256.Sum256([]byte(token))]
	if !ok || !exists {
		http.Error(w, "unauthorized", 401)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	var u update
	if d.Decode(&u) != nil || d.Decode(new(any)) != io.EOF || u.Active == nil || u.Seq <= 0 || u.Seq > 9007199254740991 {
		http.Error(w, "invalid position", 400)
		return
	}
	now := s.now().UTC() // bound timestamp to prevent delayed requests from resurrecting an old position.
	if u.Seq < now.Add(-2*time.Minute).UnixMilli() || u.Seq > now.Add(2*time.Minute).UnixMilli() {
		http.Error(w, "clock difference or old update", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.sessions[name]
	if u.Seq <= old.Seq {
		jsonOut(w, map[string]bool{"ok": true, "ignored": true})
		return
	}
	next := session{Seq: u.Seq}
	if *u.Active {
		room, found := s.rooms[u.RoomID]
		if !found {
			s.sessions[name] = next
			http.Error(w, "unknown room; update server map", 422)
			return
		}
		next.Player = &Player{name, room.ID, room.Area, room.Z, now}
	}
	s.sessions[name] = next
	jsonOut(w, map[string]bool{"ok": true})
}
func (s *Service) snapshot() []Player {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Player{}
	for name, v := range s.sessions {
		if v.Player != nil {
			if now.Sub(v.Player.Updated) < s.cfg.TTL {
				out = append(out, *v.Player)
			} else {
				v.Player = nil
				s.sessions[name] = v
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func (s *Service) web(w http.ResponseWriter, r *http.Request) {
	common(w)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'")
	u, p, ok := r.BasicAuth()
	if !ok || !((eq(u, s.cfg.ViewerUser) && eq(p, s.cfg.ViewerPassword)) || (s.cfg.AdminPassword != "" && eq(u, s.cfg.AdminUser) && eq(p, s.cfg.AdminPassword))) {
		w.Header().Set("WWW-Authenticate", `Basic realm="Arkadia radar"`)
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	switch r.URL.Path {
	case "/radar", "/radar/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(strings.ReplaceAll(string(page), "__ARKADIA_VERSION__", buildinfo.Version())))
	case "/radar/radar.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(script)
	case "/radar/radar.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Write(style)
	case "/api/v1/map/players":
		jsonOut(w, s.snapshot())
	case "/api/v1/map/areas":
		type info struct {
			Area
			Levels []int `json:"levels"`
		}
		out := make([]info, 0, len(s.areas))
		levels := map[int][]int{}
		for k := range s.planes {
			levels[k[0]] = append(levels[k[0]], k[1])
		}
		for _, a := range s.areas {
			l := levels[a.ID]
			if len(l) > 0 {
				sort.Ints(l)
				out = append(out, info{a, l})
			}
		}
		jsonOut(w, out)
	case "/api/v1/map/rooms":
		a, e := strconv.Atoi(r.URL.Query().Get("area"))
		z, e2 := strconv.Atoi(r.URL.Query().Get("z"))
		if e != nil || e2 != nil {
			http.Error(w, "area and z required", 400)
			return
		}
		rooms, ok := s.planes[[2]int{a, z}]
		if !ok {
			http.NotFound(w, r)
			return
		}
		jsonOut(w, rooms)
	default:
		http.NotFound(w, r)
	}
}
