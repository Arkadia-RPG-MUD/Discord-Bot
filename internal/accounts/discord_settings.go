package accounts

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
)

// IDs remain strings: Discord snowflakes exceed safe JavaScript integer precision.
type DiscordSettings struct {
	Guild           string `json:"guild_id"`
	Roles           string `json:"role_ids"`
	KeyChannel      string `json:"key_channel_id"`
	MagicChannel    string `json:"magic_channel_id"`
	PublicCards     bool   `json:"public_cards"`
	ReminderChannel string `json:"reminder_channel_id"`
	CalendarChannel string `json:"calendar_channel_id"`
}
type DiscordSettingsStore struct {
	mu    sync.RWMutex
	path  string
	value DiscordSettings
}

func DiscordFromEnv() DiscordSettings {
	ch := strings.Split(os.Getenv("DISCORD_CHANNEL_ID"), ",")
	d := DiscordSettings{Guild: os.Getenv("DISCORD_GUILD_ID"), Roles: os.Getenv("DISCORD_ROLE_IDS"), KeyChannel: strings.TrimSpace(ch[0]), PublicCards: os.Getenv("DISCORD_PUBLIC_CARDS") == "true", ReminderChannel: os.Getenv("DISCORD_REMINDER_CHANNEL_ID"), CalendarChannel: os.Getenv("DISCORD_CALENDAR_CHANNEL_ID")}
	if len(ch) > 1 {
		d.MagicChannel = strings.TrimSpace(ch[1])
	}
	return d
}
func validSnowflake(v string) bool {
	n, e := strconv.ParseUint(v, 10, 64)
	return e == nil && n > 0 && discordRE.MatchString(v)
}
func (d *DiscordSettings) Validate() error {
	d.Guild = strings.TrimSpace(d.Guild)
	d.KeyChannel = strings.TrimSpace(d.KeyChannel)
	d.MagicChannel = strings.TrimSpace(d.MagicChannel)
	d.ReminderChannel = strings.TrimSpace(d.ReminderChannel)
	d.CalendarChannel = strings.TrimSpace(d.CalendarChannel)
	for _, id := range []string{d.Guild, d.KeyChannel, d.MagicChannel, d.ReminderChannel, d.CalendarChannel} {
		if id != "" && !validSnowflake(id) {
			return fmt.Errorf("Nieprawidlowe Discord ID")
		}
	}
	roles := []string{}
	seen := map[string]bool{}
	for _, r := range strings.Split(d.Roles, ",") {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if !validSnowflake(r) {
			return fmt.Errorf("Nieprawidlowe ID roli")
		}
		if !seen[r] {
			roles = append(roles, r)
			seen[r] = true
		}
	}
	d.Roles = strings.Join(roles, ",")
	if d.MagicChannel != "" && d.KeyChannel == "" {
		return fmt.Errorf("Podaj kanal kluczy obok kanalu magii")
	}
	if d.MagicChannel != "" && d.MagicChannel == d.KeyChannel {
		return fmt.Errorf("Kanaly kluczy i magii musza byc rozne")
	}
	if d.CalendarChannel != "" && (d.CalendarChannel == d.KeyChannel || d.CalendarChannel == d.MagicChannel || d.CalendarChannel == d.ReminderChannel) {return fmt.Errorf("Kanal kalendarza musi byc osobny")}
	if (d.CalendarChannel != "" || d.KeyChannel != "" || d.MagicChannel != "" || d.ReminderChannel != "" || d.Roles != "") && d.Guild == "" {
		return fmt.Errorf("Podaj ID serwera")
	}
	return nil
}
func OpenDiscordSettings(path string, defaults DiscordSettings) (*DiscordSettingsStore, error) {
	d := defaults
	b, e := os.ReadFile(path)
	if e == nil {
		if e = json.Unmarshal(b, &d); e != nil {
			return nil, e
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	if e = d.Validate(); e != nil {
		return nil, e
	}
	return &DiscordSettingsStore{path: path, value: d}, nil
}
func (s *DiscordSettingsStore) Get() DiscordSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}
func (s *DiscordSettingsStore) Save(d DiscordSettings) error {
	if e := d.Validate(); e != nil {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := AtomicJSON(s.path, d); e != nil {
		return e
	}
	s.value = d
	return nil
}
func (s *Store) discordPage(w http.ResponseWriter, r *http.Request, v loginSession) {
	message := ""
	if r.Method == "POST" {
		if !parse(w, r) || !checkCSRF(w, r, v) {
			return
		}
		d := DiscordSettings{Guild: r.PostForm.Get("guild"), Roles: r.PostForm.Get("roles"), KeyChannel: r.PostForm.Get("key"), MagicChannel: r.PostForm.Get("magic"), ReminderChannel: r.PostForm.Get("reminder"), CalendarChannel: r.PostForm.Get("calendar"), PublicCards: r.PostForm.Get("public") == "on"}
		if e := s.Discord.Save(d); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		message = "Zapisano. Uruchom ponownie usługę; po zmianie serwera zarejestruj komendy."
	} else if r.Method != "GET" {
		http.Error(w, "GET required", 405)
		return
	}
	s.render(w, r, "Konfiguracja Discorda", discordHTML, struct {
		D             DiscordSettings
		CSRF, Message string
	}{s.Discord.Get(), v.CSRF, message})
}

const discordHTML = `{{if .Message}}<p class="notice" role="status">{{.Message}}</p>{{end}}<section><form method="post" data-live><input type="hidden" name="csrf" value="{{.CSRF}}"><div class="fields"><label>ID serwera <input name="guild" inputmode="numeric" value="{{.D.Guild}}"></label><label class="wide">ID ról (oddzielone przecinkiem)<textarea name="roles">{{.D.Roles}}</textarea><small>Role uprawniają do komend niezależnie od kont WWW.</small></label><label>Kanał kluczy <input name="key" inputmode="numeric" value="{{.D.KeyChannel}}"></label><label>Kanał magii <input name="magic" inputmode="numeric" value="{{.D.MagicChannel}}"></label><label>Kanał kalendarza <input name="calendar" inputmode="numeric" value="{{.D.CalendarChannel}}"></label><label>Kanał przypomnień <input name="reminder" inputmode="numeric" value="{{.D.ReminderChannel}}"></label><label><input type="checkbox" name="public" {{if .D.PublicCards}}checked{{end}}> Publiczne karty (gdy rejestr jest wyłączony)</label></div><p class="notice">Przy włączonym rejestrze nowe karty widzą wszyscy z dostępem do odpowiedniego kanału. Aby utrzymać rejestr na końcu rozmowy, bot potrzebuje uprawnienia Read Message History. Zmiany wymagają restartu usługi. Token bota, Application ID i Public Key pozostają w .env.</p><div class="actions"><button class="primary">Zapisz konfigurację</button></div></form></section>`
