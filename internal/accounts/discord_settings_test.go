package accounts

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDiscordSettingsAdminAndPersistence(t *testing.T) {
	t.Setenv("DISCORD_GUILD_ID", "1307064927025893436")
	t.Setenv("DISCORD_ROLE_IDS", "1308433936711553085,1580976246643499243")
	t.Setenv("DISCORD_CHANNEL_ID", "1307065250084028487,1307065380782735370")
	t.Setenv("DISCORD_PUBLIC_CARDS", "true")
	t.Setenv("DISCORD_CALENDAR_CHANNEL_ID", "1307064927529467977")
	t.Setenv("DISCORD_REMINDER_CHANNEL_ID", "1307064927529467976")
	path := filepath.Join(t.TempDir(), "discord.json")
	s, e := OpenDiscordSettings(path, DiscordFromEnv())
	if e != nil {
		t.Fatal(e)
	}
	d := s.Get()
	if d.KeyChannel != "1307065250084028487" || d.MagicChannel != "1307065380782735370" || !d.PublicCards || d.CalendarChannel != "1307064927529467977" {
		t.Fatal(d)
	}
	bad := d
	bad.MagicChannel = bad.KeyChannel
	if s.Save(bad) == nil {
		t.Fatal("same channel")
	}
	bad = d
	bad.CalendarChannel = bad.KeyChannel
	if s.Save(bad) == nil {
		t.Fatal("calendar channel must be distinct")
	}
	st, e := Open(filepath.Join(t.TempDir(), "users.json"), "admin", "admin-password-1234", map[string]bool{"map": true}, true)
	if e != nil {
		t.Fatal(e)
	}
	st.Discord = s
	st.users["alice"] = User{Name: "alice", Character: "Dymes", Modules: []string{"map"}}
	st.sessions[hash("admin-cookie")] = loginSession{"admin", "csrf", time.Now().Add(time.Hour)}
	st.sessions[hash("alice-cookie")] = loginSession{"alice", "csrf", time.Now().Add(time.Hour)}
	h := st.Wrap(http.NewServeMux())
	do := func(method, cookie string, f url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://example.test/admin/discord", strings.NewReader(f.Encode()))
		r.AddCookie(&http.Cookie{Name: "arkadia_session", Value: cookie})
		r.Header.Set("Origin", "https://example.test")
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := do("GET", "alice-cookie", nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := do("GET", "admin-cookie", nil); w.Code != 200 || !strings.Contains(w.Body.String(), d.MagicChannel) {
		t.Fatal(w.Code, w.Body)
	}
	f := url.Values{"csrf": {"csrf"}, "guild": {d.Guild}, "roles": {d.Roles}, "key": {d.KeyChannel}, "magic": {d.MagicChannel}, "reminder": {"1307064927529467976"}, "public": {"on"}, "calendar": {d.CalendarChannel}}
	if w := do("POST", "alice-cookie", f); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := do("POST", "admin-cookie", f); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	s2, e := OpenDiscordSettings(path, DiscordSettings{})
	if e != nil || s2.Get() != d {
		t.Fatal(e, s2.Get())
	}
	if st.CharacterName("ALICE") != "Dymes" {
		t.Fatal("character")
	}
}
func TestOneTokenAndMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.json")
	s, e := Open(path, "admin", "admin-password-1234", map[string]bool{}, true)
	if e != nil {
		t.Fatal(e)
	}
	u := s.users["admin"]
	u, raw, e := newToken(u, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = newToken(u, ""); e == nil {
		t.Fatal("second token")
	}
	old := u.Tokens[0]
	old.ID = "legacy"
	old.Created = old.Created.Add(-time.Hour)
	old.Hash = hash(strings.Repeat("a", 64))
	u.Tokens = append([]Token{old}, u.Tokens...)
	s.users["admin"] = u
	if e = s.save(s.users); e != nil {
		t.Fatal(e)
	}
	s, e = Open(path, "unused", "unused", map[string]bool{}, true)
	if e != nil {
		t.Fatal(e)
	}
	if len(s.users["admin"].Tokens) != 1 || s.users["admin"].Tokens[0].Hash != hash(raw) {
		t.Fatal("migration")
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "legacy") || strings.Contains(string(b), raw) {
		t.Fatal("migration not persisted or plaintext")
	}
}
