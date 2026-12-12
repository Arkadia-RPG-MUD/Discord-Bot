package main

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/discord"
	"arkadia-bot/internal/timer"
	"arkadia-bot/internal/webui"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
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
	if len(os.Args) > 1 && os.Args[1] == "register-discord" {
		if e := discord.Register(context.Background(), os.Getenv("DISCORD_APP_ID"), os.Getenv("DISCORD_GUILD_ID"), os.Getenv("DISCORD_BOT_TOKEN")); e != nil {
			log.Fatal(e)
		}
		log.Println("Zarejestrowano /bot")
		return
	}
	zone, e := time.LoadLocation(env("APP_TZ", "Europe/Warsaw"))
	if e != nil {
		log.Fatal(e)
	}
	pass, token := os.Getenv("WEB_PASSWORD"), os.Getenv("API_TOKEN")
	if len(pass) < 16 || len(token) < 24 || pass == token {
		log.Fatal("Ustaw różne WEB_PASSWORD (min. 16) i API_TOKEN (min. 24 znaki)")
	}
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
	router.Register(&timer.Service{Store: store, Catalog: cat, Config: timer.Config{Guild: guild, Zone: zone, KeyHours: hours("KEY_HOURS", 120), MagicHours: hours("MAGIC_HOURS", 120), MagicOverrides: over, ArchiveDays: &days}, Now: time.Now})
	var board *discord.Board
	mux := http.NewServeMux()
	webui.Handler{Router: router, Catalog: cat, User: env("WEB_USER", "admin"), Password: pass, Token: token, Guild: guild, Zone: zone}.Register(mux)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok\n")) })
	if pk := os.Getenv("DISCORD_PUBLIC_KEY"); pk != "" {
		key, e := hex.DecodeString(pk)
		if e != nil || len(key) != ed25519.PublicKeySize {
			log.Fatal("invalid DISCORD_PUBLIC_KEY")
		}
		roles := map[string]bool{}
		for _, r := range strings.Split(os.Getenv("DISCORD_ROLE_IDS"), ",") {
			if r = strings.TrimSpace(r); r != "" {
				roles[r] = true
			}
		}
		g := os.Getenv("DISCORD_GUILD_ID")
		ch := os.Getenv("DISCORD_CHANNEL_ID")
		public := os.Getenv("DISCORD_PUBLIC_CARDS") == "true"
		if len(roles) == 0 || g == "" || (public && ch == "") {
			log.Fatal("Discord requires guild, role IDs; public cards require a channel")
		}
		if env("DISCORD_BOARD_ENABLED", "false") == "true" {
			if ch == "" || os.Getenv("DISCORD_BOT_TOKEN") == "" {
				log.Fatal("Discord board requires channel and token")
			}
			board = discord.NewBoard(router, g, ch, os.Getenv("DISCORD_BOT_TOKEN"), env("DISCORD_BOARD_STATE", env("DATA_FILE", "data/timers.json")+".discord-board.json"))
		}
		mux.Handle("/discord/interactions", discord.Handler{Board: board, Router: router, PublicKey: ed25519.PublicKey(key), Guild: g, Channel: ch, Roles: roles, Zone: zone, PublicCards: public})
	}
	var reminders *discord.ReminderWorker
	if ch := strings.TrimSpace(os.Getenv("DISCORD_REMINDER_CHANNEL_ID")); ch != "" && env("REMINDER_ENABLED", "true") == "true" {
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
		reminders = discord.NewReminderWorker(store, discord.ReminderConfig{Channel: ch, Token: os.Getenv("DISCORD_BOT_TOKEN"), Path: env("REMINDER_STATE_FILE", env("DATA_FILE", "data/timers.json")+".reminders.json"), Hours: hs, Kinds: kinds, Zone: zone, QuietStart: qs, QuietEnd: qe})
	}
	srv := &http.Server{Addr: env("LISTEN_ADDR", "127.0.0.1:8080"), Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if board != nil {
		go board.Run(ctx)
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
