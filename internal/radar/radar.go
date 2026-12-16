// Package radar provides opt-in, ephemeral in-game position sharing.
package radar

import (
	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/ui"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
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

type Player struct {
	Name    string    `json:"name"`
	RoomID  int       `json:"room_id"`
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
	AccountActive                                                              func(string, string) bool
	AccountDisplay                                                             func(string) string
	AccountMode                                                                bool
	MapFile, PlayersFile, ViewerUser, ViewerPassword, AdminUser, AdminPassword string
	TTL                                                                        time.Duration
	AutoUpdate                                                                 bool
	VendorDir                                                                  string
}
type Service struct {
	cfg          Config
	credentials  map[[32]byte]string
	mu           sync.Mutex
	sessions     map[string]session
	now          func() time.Time
	source       *MapSource
	revision     uint64
	updateStatus UpdateStatus
	upstream     *mapUpdater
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
	if c.TTL < 20*time.Second || c.TTL > 10*time.Minute || (!c.AccountMode && (c.ViewerUser == "" || len(c.ViewerPassword) < 16 || c.ViewerUser == c.AdminUser || c.ViewerPassword == c.AdminPassword)) {
		return nil, fmt.Errorf("radar: distinct viewer credentials (password >=16) and TTL 20–600s required")
	}
	s := &Service{cfg: c, credentials: map[[32]byte]string{}, sessions: map[string]session{}, now: time.Now}
	if !c.AccountMode {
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
	}
	if c.VendorDir == "" {
		s.cfg.VendorDir = "vendor/radar"
	}
	if _, e := os.Stat(filepath.Join(s.cfg.VendorDir, "mudlet-map-renderer/dist/index.mjs")); e != nil {
		log.Print("Radar browser renderer missing: run scripts/install-radar-renderer.sh")
	}
	if strings.HasSuffix(strings.ToLower(s.cfg.MapFile), ".json") {
		s.cfg.MapFile = filepath.Join(filepath.Dir(s.cfg.MapFile), "map_master3.dat")
	}
	if e := s.loadCache(); e != nil {
		log.Printf("Radar DAT cache unavailable: %v", e)
		s.updateStatus.Message = "Brak lokalnej mapy DAT; pobierz wydanie GitHub."
	}
	s.upstream = newMapUpdater()
	return s, nil
}
func (s *Service) Summary() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	version := "not loaded"
	if s.source != nil {
		version = s.source.Tag
	}
	if s.cfg.AccountMode {
		return fmt.Sprintf("account-managed players; TTL %s; DAT map %s", s.cfg.TTL, version)
	}
	return fmt.Sprintf("%d configured players; TTL %s; DAT map %s", len(s.credentials), s.cfg.TTL, version)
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
	m.HandleFunc("/radar/admin", s.web)
	m.HandleFunc("/radar/admin/update", s.updateHTTP)
	m.HandleFunc("/api/v1/map/status", s.web)
	m.HandleFunc("/radar/radar.css", s.web)
	m.HandleFunc("/radar/menu.css", s.web)
	m.HandleFunc("/api/v1/map/position", s.position)
	m.HandleFunc("/api/v1/map/players", s.web)
	m.HandleFunc("/radar/map_master3.dat", s.web)
	m.HandleFunc("/radar/vendor/", s.web)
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
	if s.cfg.AccountMode {
		u, valid := accounts.Principal(r)
		ok = valid
		exists = valid && u.Can("map")
		name = u.Name
	}
	if !ok || !exists {
		http.Error(w, "unauthorized", 401)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	var u update
	if d.Decode(&u) != nil || d.Decode(new(any)) != io.EOF || u.Active == nil || u.Seq <= 0 || u.Seq > 9007199254740991 {
		if !core.WriteDiagnostic(w, r, 400, "invalid_position", "Nieprawidlowy format raportu pozycji.") {
			http.Error(w, "invalid position", 400)
		}
		return
	}
	now := s.now().UTC() // bound timestamp to prevent delayed requests from resurrecting an old position.
	if u.Seq < now.Add(-2*time.Minute).UnixMilli() || u.Seq > now.Add(2*time.Minute).UnixMilli() {
		if !core.WriteDiagnostic(w, r, 400, "clock_difference", "Roznica czasu klienta i serwera przekracza 2 minuty lub raport jest opozniony. Sprawdz zegar systemowy.") {
			http.Error(w, "clock difference or old update", 400)
		}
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
		if u.RoomID <= 0 || u.RoomID > 2147483647 {
			if !core.WriteDiagnostic(w, r, 400, "invalid_room_id", "Nieprawidlowe ID lokacji Radaru.") {
				http.Error(w, "invalid room id", 400)
			}
			return
		}
		// Binary map is decoded in the viewer; unknown IDs are shown as unmapped.
		next.Player = &Player{Name: name, RoomID: u.RoomID, Updated: now}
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
			if now.Sub(v.Player.Updated) < s.cfg.TTL && (s.cfg.AccountActive == nil || s.cfg.AccountActive(name, "map")) {
				player := *v.Player
				if s.cfg.AccountDisplay != nil {
					player.Name = s.cfg.AccountDisplay(name)
				}
				out = append(out, player)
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
	hash := sha256.Sum256([]byte(importMap))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'sha256-"+base64.StdEncoding.EncodeToString(hash[:])+"'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	u, p, ok := r.BasicAuth()
	admin := ok && s.isAdmin(u, p)
	principal, accountOK := accounts.Principal(r)
	if s.cfg.AccountMode {
		if !accountOK {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if !principal.Can("map") || (r.URL.Path == "/radar/admin" && !principal.Admin) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		admin = principal.Admin
		ok = true
	}
	if r.URL.Path == "/radar/admin" && !admin {
		w.Header().Set("WWW-Authenticate", `Basic realm="Arkadia map administration"`)
		http.Error(w, "administrator required", 401)
		return
	}
	if !ok || (!s.cfg.AccountMode && !((eq(u, s.cfg.ViewerUser) && eq(p, s.cfg.ViewerPassword)) || admin)) {
		w.Header().Set("WWW-Authenticate", `Basic realm="Arkadia radar"`)
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	switch r.URL.Path {
	case "/radar", "/radar/", "/radar/admin":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		html := strings.ReplaceAll(string(page), "__IMPORT_MAP__", importMap)
		updateHidden := "hidden"
		title := "Radar Arkadii"
		if r.URL.Path == "/radar/admin" {
			title = "Zarządzanie mapą"
		}
		if admin {
			updateHidden = ""
		}
		html = strings.ReplaceAll(html, "__UPDATE_HIDDEN__", updateHidden)
		html = strings.ReplaceAll(html, "__RADAR_TITLE__", title)
		menu := ui.Menu(r)
		if !s.cfg.AccountMode {
			menu = ui.Menu(r, ui.Navigation{Legacy: true, Timer: true, Radar: true, MapAdmin: true})
		}
		html = strings.ReplaceAll(html, "__ARKADIA_MENU__", string(menu))
		w.Write([]byte(html))
	case "/radar/radar.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(script)
	case "/radar/menu.css":
		ui.Asset(w, r)
	case "/radar/radar.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Write(style)
	case "/api/v1/map/players":
		jsonOut(w, s.snapshot())
	case "/api/v1/map/status":
		jsonOut(w, s.status(admin))
	case "/radar/map_master3.dat":
		s.serveMap(w, r)

	default:
		if strings.HasPrefix(r.URL.Path, "/radar/vendor/") {
			s.serveVendor(w, r)
			return
		}
		http.NotFound(w, r)
	}
}

// Only installed browser modules; never serve configuration or directory listings.
func (s *Service) serveVendor(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/radar/vendor/")
	if !filepath.IsLocal(rel) || filepath.ToSlash(filepath.Clean(rel)) != rel || !(strings.HasSuffix(rel, ".js") || strings.HasSuffix(rel, ".mjs")) {
		http.NotFound(w, r)
		return
	}
	f, e := os.Open(filepath.Join(s.cfg.VendorDir, filepath.FromSlash(rel)))
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}
