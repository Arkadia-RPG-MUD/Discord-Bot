package main

import (
	"arkadia-bot/internal/accounts"
	"arkadia-bot/internal/buildinfo"
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/calendar"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/discord"
	"arkadia-bot/internal/mobs"
	"arkadia-bot/internal/registry"
	"arkadia-bot/internal/radar"
	"arkadia-bot/internal/timer"
	"arkadia-bot/internal/webui"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func hours(k string, d int) int {
	n, e := strconv.Atoi(env(k, strconv.Itoa(d)))
	if e != nil || n < 1 || n > 8760 {
		log.Fatalf("%s: 1–8760 godzin", k)
	}
	return n
}
func main() {
	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Println("Arkadia Bot " + buildinfo.Version())
		return
	}
	log.Printf("Arkadia Bot %s", buildinfo.Version())
	settings, err := accounts.OpenDiscordSettings(env("DISCORD_SETTINGS_FILE", filepath.Join(filepath.Dir(env("DATA_FILE", "data/timers.json")), "discord-settings.json")), accounts.DiscordFromEnv())
	if err != nil {
		log.Fatal(err)
	}
	dc := settings.Get()
	if len(os.Args) > 1 && os.Args[1] == "register-discord" {
		if e := discord.Register(context.Background(), os.Getenv("DISCORD_APP_ID"), dc.Guild, os.Getenv("DISCORD_BOT_TOKEN")); e != nil {
			log.Fatal(e)
		}
		log.Println("Zarejestrowano /bot, /lg, /bp")
		return
	}
	zone, e := time.LoadLocation(env("APP_TZ", "Europe/Warsaw"))
	if e != nil {
		log.Fatal(e)
	}
	pass := os.Getenv("WEB_PASSWORD")
	guild := env("APP_GUILD", "OHM")
	store, e := timer.Open(env("DATA_FILE", "data/timers.json"))
	if e != nil {
		log.Fatal(e)
	}
	days, err := strconv.Atoi(env("ARCHIVE_DAYS", "7"))
	if err != nil || days < 0 || days > 365 {
		log.Fatal("ARCHIVE_DAYS: 0–365")
	}
	store.Retention = time.Duration(days) * 24 * time.Hour
	if n, e := store.Prune(time.Now()); e != nil {
		log.Fatal(e)
	} else if n > 0 {
		log.Printf("Usunięto %d nieaktywnych rekordów", n)
	}
	over := map[string]int{}
	if raw := os.Getenv("MAGIC_OVERRIDES_JSON"); raw != "" {
		var input map[string]int
		if e := json.Unmarshal([]byte(raw), &input); e != nil {
			log.Fatal("invalid MAGIC_OVERRIDES_JSON")
		}
		for k, v := range input {
			if v < 1 || v > 8760 {
				log.Fatal("invalid magic override hours")
			}
			over[catalog.Normalize(k)] = v
		}
	}
	catalogPath := env("MAGIC_CATALOG_FILE", "data/magics_data.json")
	if _, err := os.Stat(catalogPath); os.IsNotExist(err) {
		log.Printf("Brak %s: działa katalog kluczy; zaimportuj magię", catalogPath)
		catalogPath = ""
	}
	cat, e := catalog.Load(catalogPath)
	if e != nil {
		log.Fatal(e)
	}
	if path := os.Getenv("KEY_CATALOG_FILE"); path != "" {
		if err := cat.LoadKeys(path); err != nil {
			log.Fatal(err)
		}
	} else if err := cat.OpenKeys(filepath.Join(filepath.Dir(env("DATA_FILE", "data/timers.json")), "keys.json")); err != nil {
		log.Fatal(err)
	}
	router := core.New()
	router.Register(buildinfo.Service{})
	timers := &timer.Service{Store: store, Catalog: cat, Config: timer.Config{Guild: guild, Zone: zone, KeyHours: hours("KEY_HOURS", 120), MagicHours: hours("MAGIC_HOURS", 120), MagicOverrides: over, ArchiveDays: &days}, Now: time.Now}
	router.Register(timers)
	var board, magicBoard, calendarBoard, clockBoard *discord.Board
	var calendarService *calendar.Service
	var radarService *radar.Service
	mux := http.NewServeMux()
	radarEnabled, e := strconv.ParseBool(strings.ToLower(strings.TrimSpace(env("RADAR_ENABLED", "false"))))
	if e != nil {
		log.Fatal("RADAR_ENABLED: expected true or false")
	}
	mobEnabled, err := strconv.ParseBool(env("MOB_ENABLED", "true"))
	if err != nil {
		log.Fatal("MOB_ENABLED: true/false")
	}
	calendarEnabled, err := strconv.ParseBool(env("CALENDAR_ENABLED", "true"))
	if err != nil {log.Fatal("CALENDAR_ENABLED: true/false")}
	lgEnabled, err := strconv.ParseBool(env("LG_ENABLED", "true"))
	if err != nil {
		log.Fatal("LG_ENABLED: true/false")
	}
	bpEnabled, err := strconv.ParseBool(env("BP_ENABLED", "true"))
	if err != nil {
		log.Fatal("BP_ENABLED: true/false")
	}
	if lgEnabled || bpEnabled {
		path := env("REGISTRY_FILE", filepath.Join(filepath.Dir(env("DATA_FILE", "data/timers.json")), "registry.json"))
		reg, err := registry.Open(path, zone, lgEnabled, bpEnabled)
		if err != nil {
			log.Fatal(err)
		}
		reg.Register(mux, router)
	}
	accountStore, err := accounts.Open(env("ACCOUNTS_FILE", filepath.Join(filepath.Dir(env("DATA_FILE", "data/timers.json")), "accounts.json")), env("WEB_USER", "admin"), pass, map[string]bool{"timer": true, "map": radarEnabled, "mob": mobEnabled, "calendar": calendarEnabled, "lg": lgEnabled, "bp": bpEnabled}, true)
	if err != nil {
		log.Fatal(err)
	}
	accountStore.Discord = settings
	if calendarEnabled {
		cs, err := calendar.Open(env("CALENDAR_FILE", filepath.Join(filepath.Dir(env("DATA_FILE", "data/timers.json")), "calendar.json")), zone)
		if err != nil {log.Fatal(err)}
		cs.Register(mux); router.Register(cs)
		accountStore.World = cs.PublicStatus
		calendarService = cs
		log.Print("Calendar enabled: /calendar")
		if dc.CalendarChannel != "" && dc.Guild != "" && os.Getenv("DISCORD_BOT_TOKEN") != "" {
			state := env("CALENDAR_BOARD_STATE", env("DATA_FILE", "data/timers.json")+".calendar-board")
			token := os.Getenv("DISCORD_BOT_TOKEN")
			calendarBoard = discord.NewCalendarBoard(router, dc.Guild, dc.CalendarChannel, token, state)
			clockBoard = discord.NewClockBoard(router, dc.Guild, dc.CalendarChannel, token, state)
		}
	}
	if mobEnabled {
		ms, err := mobs.Open(env("MOB_FILE", filepath.Join(filepath.Dir(env("DATA_FILE", "data/timers.json")), "mobs.json")))
		if err != nil {
			log.Fatal(err)
		}
		ms.Register(mux)
		log.Print("Mob Tracker enabled")
	}
	if radarEnabled {
		ttl, err := strconv.Atoi(env("RADAR_TTL_SECONDS", "90"))
		if err != nil || ttl < 20 || ttl > 600 {
			log.Fatal("RADAR_TTL_SECONDS: 20–600")
		}
		auto, err := strconv.ParseBool(strings.TrimSpace(env("RADAR_MAP_AUTO_UPDATE", "true")))
		if err != nil {
			log.Fatal("RADAR_MAP_AUTO_UPDATE: expected true or false")
		}
		rs, err := radar.Open(radar.Config{AccountMode: true, AccountActive: accountStore.NameAllowed, AccountDisplay: accountStore.CharacterName, MapFile: env("RADAR_MAP_FILE", "data/map_master3.dat"), PlayersFile: env("RADAR_PLAYERS_FILE", "data/radar-players.json"), ViewerUser: env("RADAR_VIEW_USER", "radar"), ViewerPassword: os.Getenv("RADAR_VIEW_PASSWORD"), AdminUser: env("WEB_USER", "admin"), AdminPassword: pass, TTL: time.Duration(ttl) * time.Second, AutoUpdate: auto, VendorDir: env("RADAR_VENDOR_DIR", "vendor/radar")})
		if err != nil {
			log.Fatal(err)
		}
		radarService = rs
		rs.Register(mux)
		log.Printf("Radar enabled: /radar; %s", rs.Summary())
	} else {
		log.Print("Radar disabled: set RADAR_ENABLED=true in the service environment")
		radar.RegisterDisabled(mux)
	}
	webui.Handler{RadarEnabled: radarEnabled, Router: router, Catalog: cat, User: env("WEB_USER", "admin"), Password: pass, Accounts: accountStore, Guild: guild, Zone: zone}.Register(mux)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Arkadia-Version", buildinfo.Version())
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "GET required", 405)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintln(w, "Arkadia Bot "+buildinfo.Version())
	})
	if pk := os.Getenv("DISCORD_PUBLIC_KEY"); pk != "" {
		key, e := hex.DecodeString(pk)
		if e != nil || len(key) != ed25519.PublicKeySize {
			log.Fatal("invalid DISCORD_PUBLIC_KEY")
		}
		roles := map[string]bool{}
		for _, r := range strings.Split(dc.Roles, ",") {
			if r = strings.TrimSpace(r); r != "" {
				roles[r] = true
			}
		}
		g := dc.Guild
		ch := dc.KeyChannel
		public := dc.PublicCards
		if len(roles) == 0 || g == "" {
			log.Print("Discord commands denied until guild and roles are configured in /admin/discord")
		}
		if public && ch == "" {
			log.Print("Discord public cards inactive: configure output channel in /admin/discord")
		}
		boardEnabled := env("DISCORD_BOARD_ENABLED", "false") == "true"
		if boardEnabled && (ch == "" || g == "" || os.Getenv("DISCORD_BOT_TOKEN") == "") {
			log.Print("Discord boards inactive: configure guild, channels and bot token")
			boardEnabled = false
		}
		if boardEnabled {
			base := env("DISCORD_BOARD_STATE", env("DATA_FILE", "data/timers.json")+".discord-board.json")
			if dc.MagicChannel != "" {
				board = discord.NewKindBoard(router, g, ch, os.Getenv("DISCORD_BOT_TOKEN"), base, "key")
				magicBoard = discord.NewKindBoard(router, g, dc.MagicChannel, os.Getenv("DISCORD_BOT_TOKEN"), base, "magic")
			} else {
				board = discord.NewKindBoard(router, g, ch, os.Getenv("DISCORD_BOT_TOKEN"), base, "")
			}
			log.Printf("Discord boards: keys=%s magic=%s", ch, dc.MagicChannel)
		}
		handler := discord.Handler{Board: board, MagicBoard: magicBoard, MagicChannel: dc.MagicChannel, Router: router, PublicKey: ed25519.PublicKey(key), Guild: g, Channel: ch, Roles: roles, Zone: zone, PublicCards: public}
		handler.ConnectAnnouncements(timers)
		mux.Handle("/discord/interactions", handler)
	}
	var reminders *discord.ReminderWorker
	if ch := dc.ReminderChannel; ch != "" && env("REMINDER_ENABLED", "true") == "true" {
		if n, e := strconv.ParseUint(ch, 10, 64); e != nil || n == 0 || os.Getenv("DISCORD_BOT_TOKEN") == "" {
			log.Fatal("Reminders require a valid DISCORD_REMINDER_CHANNEL_ID and DISCORD_BOT_TOKEN")
		}
		hs, e := discord.ParseReminderHours(env("REMINDER_HOURS", "1,6,12,24,48"))
		if e != nil {
			log.Fatal(e)
		}
		qs, e := discord.ParseQuietTime(env("REMINDER_QUIET_START", "23:00"))
		if e != nil {
			log.Fatal(e)
		}
		qe, e := discord.ParseQuietTime(env("REMINDER_QUIET_END", "06:00"))
		if e != nil {
			log.Fatal(e)
		}
		kinds := map[string]bool{}
		for _, k := range strings.Split(env("REMINDER_KINDS", "key"), ",") {
			k = strings.TrimSpace(k)
			if k != "key" && k != "magic" {
				log.Fatal("REMINDER_KINDS: key,magic")
			}
			kinds[k] = true
		}
		reminders = discord.NewReminderWorker(store, discord.ReminderConfig{
			Channel: ch, Token: os.Getenv("DISCORD_BOT_TOKEN"),
			Path: env("REMINDER_STATE_FILE", env("DATA_FILE", "data/timers.json")+".reminders.json"),
			Hours: hs, Kinds: kinds, Zone: zone, QuietStart: qs, QuietEnd: qe, Calendar: calendarService,
		})
	}
	srv := &http.Server{Addr: env("LISTEN_ADDR", "127.0.0.1:8080"), Handler: accountStore.Wrap(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if radarService != nil && radarService.AutoUpdateEnabled() {
		radarService.StartUpdate()
	}
	if board != nil {
		go board.Run(ctx)
	}
	if magicBoard != nil {
		go magicBoard.Run(ctx)
	}
	if calendarBoard != nil {
		go calendarBoard.Run(ctx)
		go clockBoard.Run(ctx)
	}
	if reminders != nil {
		go reminders.Run(ctx)
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, e := store.Prune(time.Now()); e != nil {
					log.Printf("timer prune: %v", e)
				}
			}
		}
	}()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	log.Printf("Arkadia listening on %s", srv.Addr)
	if e := srv.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		log.Fatal(e)
	}
}
