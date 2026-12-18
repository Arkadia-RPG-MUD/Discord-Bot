// Package discord implements Discord's signed HTTP interactions, without a gateway or external SDK.
package discord

import (
	"arkadia-bot/internal/calendar"
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type M = map[string]any
type Option struct {
	Name    string   `json:"name"`
	Focused bool     `json:"focused"`
	Value   any      `json:"value"`
	Options []Option `json:"options"`
}
type Component struct {
	CustomID   string      `json:"custom_id"`
	Value      string      `json:"value"`
	Components []Component `json:"components"`
	Component  *Component  `json:"component"`
}
type Interaction struct {
	ID      string `json:"id"`
	Type    int    `json:"type"`
	Guild   string `json:"guild_id"`
	Channel string `json:"channel_id"`
	Message struct {
		ID string `json:"id"`
	} `json:"message"`
	Member struct {
		Roles []string `json:"roles"`
		User  struct {
			ID string `json:"id"`
		} `json:"user"`
	} `json:"member"`
	Data struct {
		Name       string      `json:"name"`
		Options    []Option    `json:"options"`
		CustomID   string      `json:"custom_id"`
		Values     []string    `json:"values"`
		Components []Component `json:"components"`
	} `json:"data"`
}
type Handler struct {
	Board          *Board
	MagicBoard     *Board
	MagicChannel   string
	Router         *core.Router
	PublicKey      ed25519.PublicKey
	Guild, Channel string
	Roles          map[string]bool
	Zone           *time.Location
	PublicCards    bool
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 65536))
	if e != nil {
		http.Error(w, "bad body", 400)
		return
	}
	sig, e := hex.DecodeString(r.Header.Get("X-Signature-Ed25519"))
	ts := r.Header.Get("X-Signature-Timestamp")
	sec, te := strconv.ParseInt(ts, 10, 64)
	age := time.Since(time.Unix(sec, 0))
	if e != nil || te != nil || age > 5*time.Minute || age < -time.Minute || len(h.PublicKey) != ed25519.PublicKeySize || !ed25519.Verify(h.PublicKey, append([]byte(ts), body...), sig) {
		http.Error(w, "invalid signature", 401)
		return
	}
	var i Interaction
	if json.Unmarshal(body, &i) != nil {
		http.Error(w, "invalid JSON", 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(h.handle(r.Context(), i))
}
func msg(s string) M {
	return M{"type": 4, "data": M{"content": s, "flags": 64, "allowed_mentions": M{"parse": []string{}}}}
}

// Command authorization is guild-wide. Channel is only a publication destination.
func (h Handler) authorized(i Interaction) bool {
	if i.Guild != h.Guild || h.Guild == "" || i.Member.User.ID == "" {
		return false
	}
	for _, role := range i.Member.Roles {
		if h.Roles[role] {
			return true
		}
	}
	return false
}
func (h Handler) handle(ctx context.Context, i Interaction) M {
	if i.Type == 1 {
		return M{"type": 1}
	}
	if !h.authorized(i) && !h.boardReadOnly(i) {
		if i.Type == 4 {
			return M{"type": 8, "data": M{"choices": []M{}}}
		}
		return msg("Brak uprawnień do rejestru gildii.")
	}
	p := map[string]string{}
	cmd := ""
	module := "timer"
	update := false
	listPage := -1
	listKind := ""
	switch i.Type {
	case 2, 4:
		if i.Type == 2 && (i.Data.Name == "lg" || i.Data.Name == "bp") {
			return h.registryCommand(ctx, i.Data.Name, i.Data.Options)
		}
		if i.Data.Name != "bot" || len(i.Data.Options) != 1 || len(i.Data.Options[0].Options) != 1 {
			return msg("Nieznana komenda")
		}
		module = i.Data.Options[0].Name
		sub := i.Data.Options[0].Options[0]
		cmd = sub.Name
		if module == "lg" || module == "bp" {
			if i.Type == 2 && (module == "lg" && cmd == "list" || module == "bp" && cmd == "search") {
				return h.registryCommand(ctx, module, sub.Options)
			}
			return msg("Nieznana komenda")
		}
		for _, o := range sub.Options {
			p[o.Name] = fmt.Sprint(o.Value)
		}
		if i.Type == 4 {
			choices := []M{}
			if module == "timer" && (cmd == "add" || cmd == "check") {
				v, e := h.Router.Execute(ctx, core.Request{Module: module, Command: "check", Params: map[string]string{"name": p["name"], "kind": p["kind"]}})
				if e == nil {
					if entries, ok := v.([]catalog.Entry); ok {
						for _, entry := range entries {
							if len(choices) >= 25 {
								break
							}
							if utf8.RuneCountInString(entry.Name) > 100 {
								continue
							}
							choices = append(choices, M{"name": entry.Name, "value": entry.Name})
						}
					}
				}
			}
			return M{"type": 8, "data": M{"choices": choices}}
		}
	case 3:
		if parts := strings.SplitN(i.Data.CustomID, ":", 4); len(parts) == 4 && parts[0] == "reg" {
			return h.registryPage(ctx, parts[1], parts[3], parts[2], true)
		}
		if i.Data.CustomID == "timer:finish" {
			if len(i.Data.Values) != 1 {
				return msg("Wybierz jeden klucz.")
			}
			id, version, ok := strings.Cut(i.Data.Values[0], ":")
			if !ok || version == "" {
				return msg("Nieprawidłowy wybór klucza.")
			}
			v, err := h.Router.Execute(ctx, core.Request{Module: "timer", Command: "show", Params: map[string]string{"id": id}})
			if err != nil {
				return msg(err.Error())
			}
			item := v.(timer.View)
			if item.Kind != "key" || version != strconv.Itoa(item.Version) {
				return msg("Wybierz aktualny klucz po odświeżeniu listy.")
			}
			// Confirm privately so the shared board is never replaced by a receipt.
			reply := msg(fmt.Sprintf("Przenieść **%s** (ID %s) do archiwum jako **Zrobiony**?", escape(item.Name), item.ID))
			reply["data"].(M)["components"] = []M{{"type": 1, "components": []M{{
				"type": 2, "style": 3, "label": "Zrobiony", "custom_id": "timer:done:" + item.ID + ":" + version,
			}}}}
			return reply
		}
		if i.Data.CustomID == "timer:add-search" {
			return addSearchModal()
		}
		if id, ok := strings.CutPrefix(i.Data.CustomID, "timer:add-open:"); ok {
			entry, err := h.addEntry(ctx, id)
			if err != nil {
				return msg(err.Error())
			}
			return addDetailsModal(entry)
		}
		if i.Data.CustomID == "timer:add-pick" {
			if len(i.Data.Values) != 1 {
				return msg("Wybierz jeden przedmiot.")
			}
			entry, err := h.addEntry(ctx, i.Data.Values[0])
			if err != nil {
				return msg(err.Error())
			}
			return addDetailsModal(entry)
		}
		parts := strings.Split(i.Data.CustomID, ":")
		if len(parts) == 4 && parts[0] == "timer" && parts[1] == "keys" {
			page, e := strconv.Atoi(parts[2])
			if e != nil || page < 0 {
				return msg("Nieznana strona")
			}
			return h.keysPage(ctx, page, true)
		}
		if len(parts) == 5 && parts[0] == "timer" && parts[1] == "nav" {
			parts = parts[:4]
			parts[1] = "list"
		}
		if len(parts) == 4 && parts[0] == "timer" && (parts[1] == "list" || parts[1] == "pick") {
			page, err := strconv.Atoi(parts[3])
			if err != nil || page < 0 {
				return msg("Nieznana strona")
			}
			kind := parts[2]
			if kind == "all" {
				kind = ""
			}
			if kind != "" && kind != "key" && kind != "magic" && kind != "archive" {
				return msg("Nieznany typ")
			}
			if parts[1] == "list" {
				return h.list(ctx, kind, page, true)
			}
			if len(i.Data.Values) != 1 {
				return msg("Wybierz przedmiot")
			}
			id, version, ok := strings.Cut(i.Data.Values[0], ":")
			if !ok {
				return msg("Nieznany przedmiot")
			}
			v, e := h.Router.Execute(ctx, core.Request{Module: module, Command: "show", Params: map[string]string{"id": id}})
			if e != nil {
				return msg(e.Error())
			}
			item := v.(timer.View)
			if strconv.Itoa(item.Version) != version {
				return msg("Rekord zmieniony; odśwież listę")
			}
			m := h.modal(item)
			m["data"].(M)["custom_id"] = fmt.Sprintf("timer:save-list:%s:%d:%s:%d", id, item.Version, parts[2], page)
			return m
		}
		if len(parts) != 4 || parts[0] != "timer" {
			return msg("Nieznana akcja")
		}
		p["id"] = parts[2]
		p["version"] = parts[3]
		if parts[1] == "edit" {
			v, e := h.Router.Execute(ctx, core.Request{Module: module, Command: "show", Params: p})
			if e != nil {
				return msg(e.Error())
			}
			item := v.(timer.View)
			if strconv.Itoa(item.Version) != p["version"] {
				return msg("Rekord zmieniony; odśwież kartę")
			}
			return h.modal(item)
		}
		if parts[1] != "delete" && parts[1] != "done" && parts[1] != "refresh" {
			return msg("Nieznana akcja")
		}
		cmd = parts[1]
		if cmd == "done" && p["version"] == "" {
			return msg("Odśwież kartę klucza.")
		}
		if cmd == "refresh" {
			cmd = "show"
		}
		update = true
	case 5:
		if i.Data.CustomID == "timer:add-query" {
			return h.addResults(ctx, modalValues(i)["query"])
		}
		if id, ok := strings.CutPrefix(i.Data.CustomID, "timer:add-save:"); ok {
			return h.saveAdded(ctx, i, id)
		}
		parts := strings.Split(i.Data.CustomID, ":")
		if (len(parts) != 4 || parts[1] != "save") && (len(parts) != 6 || parts[1] != "save-list") {
			return msg("Nieznany formularz")
		}
		if parts[0] != "timer" {
			return msg("Nieznany formularz")
		}
		p["id"] = parts[2]
		p["version"] = parts[3]
		for _, c := range i.Data.Components {
			for _, f := range c.Components {
				p[f.CustomID] = f.Value
			}
			if c.Component != nil {
				p[c.Component.CustomID] = c.Component.Value
			}
		}
		if len(parts) == 6 {
			var err error
			listPage, err = strconv.Atoi(parts[5])
			if err != nil || listPage < 0 {
				return msg("Nieznana strona")
			}
			listKind = parts[4]
			if listKind == "all" {
				listKind = ""
			}
		}
		cmd = "edit"
		update = true
	default:
		return msg("Nieznana interakcja")
	}
	if module == "timer" && cmd == "keys" {
		return h.keysPage(ctx, 0, false)
	}
	if module == "timer" && cmd == "archive" {
		return h.list(ctx, "archive", 0, false)
	}
	if module == "timer" && cmd == "list" && h.Board != nil && (p["kind"] == "" || p["kind"] == "all" || (h.MagicBoard != nil && (p["kind"] == "key" || p["kind"] == "magic"))) {
		links := []string{}
		kind := p["kind"]
		if h.MagicBoard == nil {
			if u := h.Board.Link(); u != "" {
				links = append(links, "[Otwórz aktualny rejestr gildii]("+u+")")
			}
		} else {
			if kind != "magic" {
				if u := h.Board.Link(); u != "" {
					links = append(links, "[Rejestr kluczy]("+u+")")
				}
			}
			if kind != "key" {
				if u := h.MagicBoard.Link(); u != "" {
					links = append(links, "[Rejestr magii]("+u+")")
				}
			}
		}
		if len(links) > 0 {
			return msg(strings.Join(links, "\n"))
		}
		return msg("Rejestr jest inicjalizowany; sprawdź kanał i logi serwera.")
	}

	clock := module == "calendar" && cmd == "clock"
	if clock {
		cmd = "status"
	}
	if i.Type == 2 && module == "timer" && cmd == "add" {
		ctx = context.WithValue(ctx, slashChannel{}, i.Channel)
	}
	v, e := h.Router.Execute(ctx, core.Request{Module: module, Command: cmd, Params: p, Actor: "discord/" + i.Member.User.ID})
	if e != nil {
		return msg(e.Error())
	}
	if listPage >= 0 {
		return h.list(ctx, listKind, listPage, true)
	}
	switch x := v.(type) {
	case calendar.View:
		return calendarReply([]calendar.View{x}, clock)
	case []calendar.View:
		return calendarReply(x, clock)
	case timer.View:
		if b := h.boardFor(x.Kind); b != nil && cmd == "add" && i.Type == 2 {
			if i.Channel == b.channel {
				return h.addedCard(x)
			}
			return msg(addedReceipt(x, b.channel))
		}
		// Without a board, keep the optional channel-only public card mode.
		channel := h.Channel
		if x.Kind == "magic" && h.MagicChannel != "" {
			channel = h.MagicChannel
		}
		return h.card(x, update, h.Board == nil && h.PublicCards && channel != "" && i.Channel == channel)
	case []catalog.Entry:
		if len(x) == 0 {
			return msg("Brak dopasowań w katalogu.")
		}
		var b strings.Builder
		for _, entry := range x {
			line := fmt.Sprintf("%s · %s %s\n", entry.Kind, link(entry.Name, entry.MapURL()), escape(entry.Region))
			if utf8.RuneCountInString(b.String()+line) > 1750 {
				b.WriteString("… zawęź wyszukiwanie")
				break
			}
			b.WriteString(line)
		}
		return msg(b.String())
	case []timer.View:
		return h.listData(x, p["kind"], 0, false)
	case string:
		if update {
			return M{"type": 7, "data": M{"content": x, "embeds": []M{}, "components": []M{}, "allowed_mentions": M{"parse": []string{}}}}
		}
		return msg(x)
	default:
		return msg("OK")
	}
}
func escape(s string) string {
	return strings.NewReplacer("\\", "\\\\", "*", "\\*", "_", "\\_", "`", "\\`", "~", "\\~", "<", "‹", ">", "›", "\n", " ").Replace(s)
}
func (h Handler) card(v timer.View, update, public bool) M {
	scope := "Tylko nasz · " + v.Owner
	if len(v.Allies) > 0 {
		scope = "Wspólny · " + v.Owner + ", " + strings.Join(v.Allies, ", ")
	}
	title := "🔑 "
	if v.Kind == "magic" {
		title = "🔮 "
	}
	color := 0x46a36a
	if v.Status != "active" {
		color = 0xc94a52
	}
	desc := escape(scope)
	if v.Kind == "key" {
		desc = keyDescription(v.Description, 800) + "\n" + desc
	}
	if v.Location != "" {
		desc += "\n📍 " + escape(v.Location)
	}
	desc += fmt.Sprintf("\nWyjęto: <t:%d:F>\n⏰ Wygasa: <t:%d:F> (<t:%d:R>)\nWażność: %d h", v.TakenAt.Unix(), v.ExpiresAt.Unix(), v.ExpiresAt.Unix(), v.Hours)
	embed := M{"title": title + v.Name, "description": desc, "color": color, "footer": M{"text": "ID: " + v.ID}}
	if v.MapURL != "" {
		embed["url"] = v.MapURL
	}
	data := M{"content": "", "embeds": []M{embed}, "allowed_mentions": M{"parse": []string{}}, "components": []M{}}
	if v.Status == "active" {
		buttons := []M{}
		for _, b := range []struct {
			cmd, label string
			style      int
		}{{"edit", "Edytuj", 1}, {"refresh", "Odśwież", 2}, {"done", "Zrobiony", 3}, {"delete", "Usuń", 4}} {
			if b.cmd == "done" && v.Kind != "key" {
				continue
			}
			buttons = append(buttons, M{"type": 2, "style": b.style, "label": b.label, "custom_id": fmt.Sprintf("timer:%s:%s:%d", b.cmd, v.ID, v.Version)})
		}
		data["components"] = []M{{"type": 1, "components": buttons}}
	}
	typ := 4
	if update {
		typ = 7
	} else if !public {
		data["flags"] = 64
	}
	return M{"type": typ, "data": data}
}
func (h Handler) modal(v timer.View) M {
	fields := []M{}
	for _, f := range []struct {
		id, label, value string
		required         bool
		max              int
	}{{"taken_at", "Data wyjęcia (RRRR-MM-DD GG:MM)", v.TakenAt.In(h.Zone).Format(time.RFC3339), true, 35}, {"hours", "Ważność (godziny)", strconv.Itoa(v.Hours), true, 5}, {"allies", "Sojusznicy (po przecinku)", strings.Join(v.Allies, ", "), false, 800}, {"location", "Lokalizacja", v.Location, false, 150}, {"name", "Nazwa", v.Name, true, 150}} {
		fields = append(fields, M{"type": 18, "label": f.label, "component": M{"type": 4, "style": 1, "custom_id": f.id, "value": f.value, "required": f.required, "max_length": f.max}})
	}
	return M{"type": 9, "data": M{"custom_id": fmt.Sprintf("timer:save:%s:%d", v.ID, v.Version), "title": "Edytuj timer", "components": fields}}
}
func option(name, desc string, required bool, typ int, choices ...string) M {
	m := M{"type": typ, "name": name, "description": desc, "required": required}
	if len(choices) > 0 {
		a := []M{}
		for _, c := range choices {
			a = append(a, M{"name": c, "value": c})
		}
		m["choices"] = a
	}
	return m
}
func sub(name, desc string, opts ...M) M {
	m := M{"type": 1, "name": name, "description": desc}
	if len(opts) > 0 {
		m["options"] = opts
	}
	return m
}
func nameOption() M {
	m := option("name", "Nazwa klucza lub magii", true, 3)
	m["autocomplete"] = true
	return m
}
func Command() M {
	id := option("id", "ID przedmiotu", true, 3)
	cmd := M{"name": "bot", "description": "Framework gildii Arkadii", "type": 1, "options": []M{{"type": 2, "name": "timer", "description": "Klucze i magia", "options": []M{sub("add", "Dodaj klucz lub magię", nameOption(), option("allies", "Gildie po przecinku; puste = własny", false, 3), option("taken_at", "Data wyjęcia; puste = teraz", false, 3), option("location", "Miejsce wyjęcia", false, 3)), sub("check", "Wyszukaj przedmiot w katalogu", option("name", "Fragment nazwy", true, 3)), sub("list", "Lista przedmiotów", option("kind", "Typ", false, 3, "key", "magic")), sub("show", "Karta przedmiotu", id), sub("edit", "Edytuj datę, ważność lub sojuszników", id, option("taken_at", "Data wyjęcia", false, 3), option("hours", "Ważność w godzinach", false, 4), option("allies", "Sojusznicy; puste = własny (lub formularz)", false, 3), option("location", "Lokalizacja", false, 3)), sub("done", "Oznacz klucz jako zrobiony i przenieś do archiwum", id), sub("delete", "Usuń przedmiot z aktywnego rejestru", id), sub("archive", "Zrobione klucze, usunięte i wygasłe przedmioty"), sub("keys", "Katalog kluczy i lokacje użycia")}}, {"type": 2, "name": "calendar", "description": "Kalendarz Arkadii", "options": []M{sub("list", "Nadchodzące święta", option("domain", "Domena", false, 3, "ishtar", "imperium", "all")), sub("clock", "Czas, jasność i pora roku", option("domain", "Domena", false, 3, "ishtar", "imperium", "all"))}}, {"type": 2, "name": "info", "description": "Informacje o aplikacji", "options": []M{sub("version", "Aktualna wersja bota")}}}}
	cmd["options"] = append(cmd["options"].([]M), registryGroups()...)
	return cmd
}

// Register upserts only the three commands owned by ArkadiaBot.
func Register(ctx context.Context, app, guild, token string) error {
	if app == "" || guild == "" || token == "" {
		return fmt.Errorf("DISCORD_APP_ID, DISCORD_GUILD_ID i DISCORD_BOT_TOKEN są wymagane")
	}
	for _, s := range []string{app, guild} {
		if _, e := strconv.ParseUint(s, 10, 64); e != nil {
			return fmt.Errorf("invalid Discord ID")
		}
	}
	for _, command := range append([]M{Command()}, registryCommands()...) {
		if err := registerCommand(ctx, app, guild, token, command); err != nil {
			return fmt.Errorf("/%s: %w", command["name"], err)
		}
	}
	return nil
}

func registerCommand(ctx context.Context, app, guild, token string, command M) error {
	b, _ := json.Marshal(command)
	url := "https://discord.com/api/v10/applications/" + app + "/guilds/" + guild + "/commands"
	req, e := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(b))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bot "+token)
	req.Header.Set("Content-Type", "application/json")
	res, e := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("Discord %s: %s", res.Status, b)
	}
	return nil
}

// Everyone who can see the shared channel message may navigate its active pages;
// mutations and all other commands still require the configured roles.
func (h Handler) boardReadOnly(i Interaction) bool {
	if i.Guild != h.Guild || i.Member.User.ID == "" || i.Type != 3 || i.Message.ID == "" {
		return false
	}
	parts := strings.Split(i.Data.CustomID, ":")
	if len(parts) != 5 || parts[0] != "timer" || parts[1] != "nav" {
		return false
	}
	for _, b := range []*Board{h.Board, h.MagicBoard} {
		if b == nil {
			continue
		}
		kind := b.kind
		if kind == "" {
			kind = "all"
		}
		if parts[2] == kind && b.Link() == "https://discord.com/channels/"+i.Guild+"/"+i.Channel+"/"+i.Message.ID {
			return true
		}
	}
	return false
}
