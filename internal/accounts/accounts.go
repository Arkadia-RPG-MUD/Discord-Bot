// Package accounts owns authentication and module authorization for all transports.
package accounts

import (
	"arkadia-bot/internal/ui"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var Modules = []string{"timer", "map", "mob", "calendar", "lg", "bp"}
var usernameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,48}$`)
var discordRE = regexp.MustCompile(`^[0-9]{17,20}$`)

const rounds = 600000

type Token struct {
	ID      string    `json:"id"`
	Label   string    `json:"label"`
	Hash    string    `json:"hash"`
	Created time.Time `json:"created"`
}
type User struct {
	Name         string   `json:"name"`
	Character    string   `json:"character,omitempty"`
	Salt         string   `json:"salt"`
	PasswordHash string   `json:"password_hash"`
	Admin        bool     `json:"admin"`
	Disabled     bool     `json:"disabled"`
	DiscordID    string   `json:"discord_id,omitempty"`
	Modules      []string `json:"modules"`
	Tokens       []Token  `json:"tokens"`
}

func (u User) Can(module string) bool { return !u.Disabled && u.HasModule(module) }
func (u User) HasModule(module string) bool {
	if module == "info" {
		return true
	}
	if u.Admin {
		for _, m := range Modules {
			if m == module {
				return true
			}
		}
	}
	for _, m := range u.Modules {
		if m == module {
			return true
		}
	}
	return false
}

type loginSession struct {
	Name  string
	CSRF  string
	Until time.Time
}
type Store struct {
	mu       sync.Mutex
	path     string
	users    map[string]User
	sessions map[string]loginSession
	attempts map[string]attempt
	enabled  map[string]bool
	secure   bool
	slots    chan struct{}
	Discord  *DiscordSettingsStore
	World    func() ui.WorldStatus
}
type attempt struct {
	Count int
	Until time.Time
}
type contextKey struct{}

// AdminContext is set by authenticated middleware only, never by request JSON.
func AdminContext(ctx context.Context) bool {
	u, ok := ctx.Value(contextKey{}).(User)
	return ok && u.Admin && !u.Disabled
}

func Principal(r *http.Request) (User, bool) {
	u, ok := r.Context().Value(contextKey{}).(User)
	return u, ok
}
func withUser(r *http.Request, u User) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), contextKey{}, u))
}
func random(n int) (string, error) {
	b := make([]byte, n)
	_, e := rand.Read(b)
	return hex.EncodeToString(b), e
}
func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// PBKDF2-HMAC-SHA256, one 32-byte block, 600,000 iterations.
func derive(password string, salt []byte) string {
	mac := hmac.New(sha256.New, []byte(password))
	mac.Write(salt)
	mac.Write([]byte{0, 0, 0, 1})
	u := mac.Sum(nil)
	out := append([]byte(nil), u...)
	for i := 1; i < rounds; i++ {
		mac.Reset()
		mac.Write(u)
		u = mac.Sum(u[:0])
		for j := range out {
			out[j] ^= u[j]
		}
	}
	return hex.EncodeToString(out)
}
func setPassword(u *User, p string) error {
	if len(p) < 16 || len(p) > 256 {
		return errors.New("Haslo: 16-256 bajtow")
	}
	s, e := random(16)
	if e != nil {
		return e
	}
	b, _ := hex.DecodeString(s)
	u.Salt = s
	u.PasswordHash = derive(p, b)
	return nil
}
func verify(u User, p string) bool {
	if len(p) > 256 {
		return false
	}
	b, e := hex.DecodeString(u.Salt)
	if e != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(derive(p, b)), []byte(u.PasswordHash)) == 1
}
func Open(path, admin, password string, enabled map[string]bool, secure bool) (*Store, error) {
	s := &Store{path: path, users: map[string]User{}, sessions: map[string]loginSession{}, attempts: map[string]attempt{}, enabled: enabled, secure: secure, slots: make(chan struct{}, 2)}
	b, e := os.ReadFile(path)
	if e == nil {
		if e = json.Unmarshal(b, &s.users); e != nil {
			return nil, e
		}
		n := 0
		changed := false
		for k, u := range s.users {
			if k != strings.ToLower(u.Name) || !usernameRE.MatchString(u.Name) || len(u.Salt) != 32 || len(u.PasswordHash) != 64 {
				return nil, errors.New("invalid accounts file")
			}
			if len(u.Tokens) > 1 {
				sort.SliceStable(u.Tokens, func(i, j int) bool { return u.Tokens[i].Created.After(u.Tokens[j].Created) })
				u.Tokens = u.Tokens[:1]
				s.users[k] = u
				changed = true
			}
			if u.Admin && !u.Disabled {
				n++
			}
		}
		if n == 0 {
			return nil, errors.New("no active administrator")
		}
		if changed {
			if e := s.save(s.users); e != nil {
				return nil, e
			}
		}
		return s, nil
	}
	if !os.IsNotExist(e) {
		return nil, e
	}
	if !usernameRE.MatchString(admin) {
		return nil, errors.New("invalid WEB_USER")
	}
	u := User{Name: admin, Admin: true}
	if e = setPassword(&u, password); e != nil {
		return nil, e
	}
	s.users[strings.ToLower(admin)] = u
	return s, s.save(s.users)
}
func AtomicJSON(path string, v any) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".arkadia-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if e = enc.Encode(v); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (s *Store) save(users map[string]User) error { return AtomicJSON(s.path, users) }
func (s *Store) put(u User) error {
	next := make(map[string]User, len(s.users)+1)
	for k, v := range s.users {
		next[k] = v
	}
	next[strings.ToLower(u.Name)] = u
	if e := s.save(next); e != nil {
		return e
	}
	s.users = next
	return nil
}
func (s *Store) Can(u User, m string) bool { return u.Can(m) && (m == "info" || s.enabled[m]) }
func (s *Store) NameAllowed(name, module string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[strings.ToLower(name)]
	return ok && s.Can(u, module)
}
func (s *Store) CharacterName(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.users[strings.ToLower(name)]; ok && u.Character != "" {
		return u.Character
	}
	return name
}
func (s *Store) DiscordAllowed(id, module string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		return false
	}
	for _, u := range s.users {
		if u.DiscordID == id && s.Can(u, module) {
			return true
		}
	}
	return false
}
func (s *Store) Bearer(r *http.Request) (User, bool) {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(t) != 64 {
		return User{}, false
	}
	h := hash(t)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Disabled {
			continue
		}
		for _, t := range u.Tokens {
			if subtle.ConstantTimeCompare([]byte(t.Hash), []byte(h)) == 1 {
				return u, true
			}
		}
	}
	return User{}, false
}
func (s *Store) session(r *http.Request) (User, loginSession, bool) {
	c, e := r.Cookie("arkadia_session")
	if e != nil {
		return User{}, loginSession{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.sessions[hash(c.Value)]
	u, exists := s.users[v.Name]
	if !ok || !exists || u.Disabled || !time.Now().Before(v.Until) {
		return User{}, loginSession{}, false
	}
	return u, v, true
}
func (s *Store) cookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: "arkadia_session", Value: value, Path: "/", Secure: s.secure, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: age})
}
func (s *Store) login(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		s.render(w, r, "Logowanie", loginHTML, nil)
		return
	}
	if !parse(w, r) {
		return
	}
	name := strings.ToLower(r.Form.Get("username"))
	p := r.Form.Get("password")
	if !usernameRE.MatchString(name) || len(p) > 256 {
		http.Error(w, "Nieprawidlowe dane", 401)
		return
	}
	s.mu.Lock()
	now := time.Now()
	for k, a := range s.attempts {
		if now.After(a.Until) {
			delete(s.attempts, k)
		}
	}
	a := s.attempts[name]
	if a.Count >= 8 || len(s.attempts) >= 2048 && a.Count == 0 {
		s.mu.Unlock()
		http.Error(w, "Sprobuj pozniej", 429)
		return
	}
	if a.Count == 0 {
		a.Until = now.Add(10 * time.Minute)
	}
	a.Count++
	s.attempts[name] = a
	u, ok := s.users[name]
	s.mu.Unlock()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		http.Error(w, "Sprobuj pozniej", 429)
		return
	}
	valid := verify(u, p)
	if !ok {
		derive(p, make([]byte, 16))
	}
	if !ok || u.Disabled || !valid {
		http.Error(w, "Nieprawidlowe dane", 401)
		return
	}
	raw, e := random(32)
	if e != nil {
		http.Error(w, "Blad", 500)
		return
	}
	csrf, e := random(32)
	if e != nil {
		http.Error(w, "Blad", 500)
		return
	}
	s.mu.Lock()
	if v := s.users[name]; v.Disabled || v.PasswordHash != u.PasswordHash {
		s.mu.Unlock()
		http.Error(w, "Nieprawidlowe dane", 401)
		return
	}
	for k, v := range s.sessions {
		if now.After(v.Until) {
			delete(s.sessions, k)
		}
	}
	if len(s.sessions) >= 4096 {
		s.mu.Unlock()
		http.Error(w, "Sprobuj pozniej", 429)
		return
	}
	delete(s.attempts, name)
	s.sessions[hash(raw)] = loginSession{name, csrf, now.Add(12 * time.Hour)}
	s.mu.Unlock()
	s.cookie(w, raw, 43200)
	http.Redirect(w, r, "/", 303)
}
func (s *Store) revokeSessions(name string) {
	for k, v := range s.sessions {
		if v.Name == strings.ToLower(name) {
			delete(s.sessions, k)
		}
	}
}
func (s *Store) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		w.Header().Set("Cache-Control", "no-store")
		if s.enabled["calendar"] && s.World != nil {
			if p == "/ui/world.json" {
				ui.ServeWorld(w, r, s.World)
				return
			}
			r = ui.WithWorld(r, s.World)
		}
		switch p {
		case "/ui/ui.css", "/ui/ui.js", "/ui/menu.css", "/ui/world.js":
			ui.Asset(w, r)
			return
		case "/healthz", "/version", "/discord/interactions":
			next.ServeHTTP(w, r)
			return
		case "/login":
			s.login(w, r)
			return
		}
		if p == "/api/v1/command" || p == "/api/v1/map/position" || strings.HasPrefix(p, "/api/v1/mob/") {
			u, ok := s.Bearer(r)
			if !ok {
				http.Error(w, "unauthorized", 401)
				return
			}
			m := ""
			if p == "/api/v1/map/position" {
				m = "map"
			} else if strings.HasPrefix(p, "/api/v1/mob/") {
				m = "mob"
			}
			if m != "" && !s.Can(u, m) {
				http.NotFound(w, r)
				return
			}
			next.ServeHTTP(w, withUser(r, u))
			return
		}
		u, v, ok := s.session(r)
		if !ok {
			// All browser routes, including unknown URLs, require a session
			// before revealing route or permission information.
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		r = withUser(r, u)
		r = r.WithContext(context.WithValue(r.Context(), csrfKey{}, v.CSRF))
		r = s.withNavigation(r, u, v)
		switch p {
		case "/logout":
			if !parse(w, r) || !checkCSRF(w, r, v) {
				return
			}
			s.mu.Lock()
			c, _ := r.Cookie("arkadia_session")
			delete(s.sessions, hash(c.Value))
			s.mu.Unlock()
			s.cookie(w, "", -1)
			http.Redirect(w, r, "/login", 303)
			return
		case "/account":
			s.account(w, r, u, v)
			return
		case "/admin/discord":
			if s.Discord == nil {
				http.NotFound(w, r)
				return
			}
			if !u.Admin {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			s.discordPage(w, r, v)
			return
		case "/account/mudlet":
			if r.Method != "GET" && r.Method != "HEAD" {
				http.Error(w, "GET required", 405)
				return
			}
			// The package is built only by the distribution Release workflow.
			// Do not embed or proxy the binary in the Go service.
			w.Header().Set("Referrer-Policy", "no-referrer")
			http.Redirect(w, r, "https://github.com/Arkadia-RPG-MUD/arkadia-bot-mudlet/releases/latest/download/ArkadiaBot.mpackage", http.StatusFound)
			return
		case "/account/copy.js":
			if r.Method != "GET" {
				http.Error(w, "GET required", 405)
				return
			}
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.Write([]byte(copyJS))
			return
		case "/admin":
			if !u.Admin {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			s.admin(w, r, u, v)
			return
		case "/":
			s.home(w, r, u, v)
			return
		default:
			// Only known web routes inherit module permissions. A typo such
			// as /radar/unknown is not a protected Radar page.
			module, admin, exists := webRoute(p)
			if !exists || !s.enabled[module] {
				http.NotFound(w, r)
				return
			}
			if !s.Can(u, module) || (admin && !u.Admin) {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
		}
		if p == "/bp" || p == "/lg" || p == "/timer" || p == "/admin/mobs" || p == "/calendar/reset" || p == "/admin/calendar" {
			if r.Method == "POST" {
				if !parse(w, r) || !checkCSRF(w, r, v) {
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Store) withNavigation(r *http.Request, u User, v loginSession) *http.Request {
	return ui.WithNavigation(r, ui.Navigation{
		Name: u.Name, Character: u.Character, CSRF: v.CSRF,
		Timer: s.Can(u, "timer"), Radar: s.Can(u, "map"), Mob: s.Can(u, "mob"), Calendar: s.Can(u, "calendar"), LG: s.Can(u, "lg"), BP: s.Can(u, "bp"),
		Admin: u.Admin, Discord: u.Admin && s.Discord != nil,
	})
}

func CSRF(r *http.Request) string { v, _ := r.Context().Value(csrfKey{}).(string); return v }

type csrfKey struct{}

func (s *Store) Wrap(next http.Handler) http.Handler {
	return s.Middleware(next)
}

// webRoute enumerates the browser endpoints registered by Timer, Mob Tracker
// and Radar. The vendor subtree is a dynamic file route; Radar checks the file
// itself after authorization and responds 404 for missing files.
func webRoute(path string) (module string, admin bool, exists bool) {
	switch path {
	case "/timer":
		return "timer", false, true
	case "/calendar/reset", "/admin/calendar", "/admin/calendar/holidays.js":
		return "calendar", true, true
	case "/calendar", "/calendar/status", "/calendar/calendar.js":
		return "calendar", false, true
	case "/lg", "/bp":
		return path[1:], false, true
	case "/mobs":
		return "mob", false, true
	case "/admin/mobs":
		return "mob", true, true
	case "/radar/admin", "/radar/admin/update":
		return "map", true, true
	case "/radar", "/radar/", "/radar/radar.js", "/radar/radar.css",
		"/radar/menu.css", "/radar/map_master3.dat", "/api/v1/map/status", "/api/v1/map/players":
		return "map", false, true
	}
	if strings.HasPrefix(path, "/radar/vendor/") {
		rel := strings.TrimPrefix(path, "/radar/vendor/")
		if filepath.IsLocal(rel) && filepath.ToSlash(filepath.Clean(rel)) == rel &&
			(strings.HasSuffix(rel, ".js") || strings.HasSuffix(rel, ".mjs")) {
			return "map", false, true
		}
	}
	return "", false, false
}

func parse(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return false
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" || r.Header.Get("Sec-Fetch-Site") == "same-site" {
		http.Error(w, "Forbidden", 403)
		return false
	}
	if o := r.Header.Get("Origin"); o != "https://"+r.Host && o != "http://"+r.Host {
		http.Error(w, "Forbidden", 403)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 65536)
	if r.ParseForm() != nil {
		http.Error(w, "Bad form", 400)
		return false
	}
	return true
}
func checkCSRF(w http.ResponseWriter, r *http.Request, v loginSession) bool {
	if v.CSRF == "" || subtle.ConstantTimeCompare([]byte(v.CSRF), []byte(r.PostForm.Get("csrf"))) != 1 {
		http.Error(w, "Forbidden", 403)
		return false
	}
	return true
}
func (s *Store) visible(u User) []string {
	out := []string{}
	for _, m := range Modules {
		if s.Can(u, m) {
			out = append(out, m)
		}
	}
	return out
}
func (s *Store) home(w http.ResponseWriter, r *http.Request, u User, v loginSession) {
	if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	s.render(w, r, "Arkadia Bot", homeHTML, struct {
		Modules []string
	}{s.visible(u)})
}
func (s *Store) account(w http.ResponseWriter, r *http.Request, u User, v loginSession) {
	var secret, msg string
	if r.Method == "POST" {
		if !parse(w, r) || !checkCSRF(w, r, v) {
			return
		}
		action := r.PostForm.Get("action")
		var pw User
		if action == "password" {
			if !verify(u, r.PostForm.Get("current")) {
				http.Error(w, "Nieprawidlowe haslo", 403)
				return
			}
			pw = u
			if e := setPassword(&pw, r.PostForm.Get("password")); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		current := s.users[strings.ToLower(u.Name)]
		if current.Disabled || current.PasswordHash != u.PasswordHash {
			http.Error(w, "Zaloguj ponownie", 401)
			return
		}
		switch action {
		case "token":
			var e error
			current, secret, e = newToken(current, r.PostForm.Get("label"))
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
		case "revoke":
			current.Tokens = removeToken(current.Tokens, r.PostForm.Get("id"))
		case "password":
			current.Salt = pw.Salt
			current.PasswordHash = pw.PasswordHash
		default:
			http.Error(w, "Bad action", 400)
			return
		}
		if e := s.put(current); e != nil {
			http.Error(w, "Zapis nieudany", 500)
			return
		}
		if action == "password" {
			s.revokeSessions(u.Name)
			s.cookie(w, "", -1)
			http.Redirect(w, r, "/login", 303)
			return
		}
		u = current
		msg = "Zapisano"
	} else if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	s.render(w, r, "Moje konto", accountHTML, struct {
		User                  User
		CSRF, Secret, Message string
	}{u, v.CSRF, secret, msg})
}
func newToken(u User, label string) (User, string, error) {
	label = strings.TrimSpace(label)
	if len(label) > 80 || len(u.Tokens) >= 1 {
		return u, "", errors.New("Najpierw uniewaznij obecny token (limit: 1)")
	}
	raw, e := random(32)
	if e != nil {
		return u, "", e
	}
	id, e := random(8)
	if e != nil {
		return u, "", e
	}
	u.Tokens = append(append([]Token(nil), u.Tokens...), Token{id, label, hash(raw), time.Now().UTC()})
	return u, raw, nil
}
func removeToken(ts []Token, id string) []Token {
	out := []Token{}
	for _, t := range ts {
		if t.ID != id {
			out = append(out, t)
		}
	}
	return out
}
func (s *Store) admin(w http.ResponseWriter, r *http.Request, actor User, v loginSession) {
	var secret, msg string
	if r.Method == "POST" {
		if !parse(w, r) || !checkCSRF(w, r, v) {
			return
		}
		name := r.PostForm.Get("name")
		key := strings.ToLower(name)
		action := r.PostForm.Get("action")
		if !usernameRE.MatchString(name) {
			http.Error(w, "Invalid username", 400)
			return
		}
		var pw User
		if action == "create" || action == "reset" {
			pw.Name = name
			if e := setPassword(&pw, r.PostForm.Get("password")); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if a := s.users[strings.ToLower(actor.Name)]; !a.Admin || a.Disabled {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		u, exists := s.users[key]
		if action == "create" {
			if exists || len(s.users) >= 500 {
				http.Error(w, "Konto istnieje lub limit", 400)
				return
			}
			u = pw
		} else if !exists {
			http.NotFound(w, r)
			return
		}
		switch action {
		case "create", "access":
			id := strings.TrimSpace(r.PostForm.Get("discord"))
			if id != "" && !validSnowflake(id) {
				http.Error(w, "Invalid Discord ID", 400)
				return
			}
			for k, x := range s.users {
				if k != key && id != "" && x.DiscordID == id {
					http.Error(w, "Discord ID zajete", 400)
					return
				}
			}
			character := strings.TrimSpace(r.PostForm.Get("character"))
			if len([]rune(character)) > 64 || strings.ContainsAny(character, "\r\n\t") {
				http.Error(w, "Invalid character name", 400)
				return
			}
			for k, x := range s.users {
				if k != key && character != "" && strings.EqualFold(x.Character, character) {
					http.Error(w, "Imie postaci zajete", 400)
					return
				}
			}
			u.Character = character
			u.DiscordID = id
			u.Modules = []string{}
			for _, m := range Modules {
				if r.PostForm.Get(m) == "on" {
					u.Modules = append(u.Modules, m)
				}
			}
			if !u.Admin {
				u.Disabled = r.PostForm.Get("disabled") == "on"
				if u.Disabled {
					u.Tokens = nil
				}
			}
		case "reset":
			u.Salt = pw.Salt
			u.PasswordHash = pw.PasswordHash
			u.Tokens = nil
		case "token":
			if u.Disabled {
				http.Error(w, "Konto wylaczone", 400)
				return
			}
			var e error
			u, secret, e = newToken(u, r.PostForm.Get("label"))
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
		case "revoke":
			u.Tokens = removeToken(u.Tokens, r.PostForm.Get("id"))
		default:
			http.Error(w, "Bad action", 400)
			return
		}
		if e := s.put(u); e != nil {
			http.Error(w, "Zapis nieudany", 500)
			return
		}
		if action == "reset" || u.Disabled {
			s.revokeSessions(u.Name)
		}
		msg = "Zapisano"
	} else if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	} else {
		s.mu.Lock()
		defer s.mu.Unlock()
	}
	users := []User{}
	for _, u := range s.users {
		users = append(users, u)
	}
	sort.Slice(users, func(i, j int) bool { return users[i].Name < users[j].Name })
	r = s.withNavigation(r, s.users[strings.ToLower(actor.Name)], v)
	s.render(w, r, "Użytkownicy", adminHTML, struct {
		Users                 []User
		CSRF, Secret, Message string
	}{users, v.CSRF, secret, msg})
}
