package discord

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"arkadia-bot/internal/core"
	"arkadia-bot/internal/registry"
)

// Short commands and /bot groups share one read-only implementation.
func registryCommands() []M {
	query := option("szukaj", "Imię, opis, gildia, tytuł lub lokacja", false, 3)
	query["max_length"] = 40
	page := option("strona", "Numer strony", false, 4)
	page["min_value"] = 1
	return []M{
		{"type": 1, "name": "lg", "description": "Listy gończe i nagrody", "options": []M{query, page}},
		{"type": 1, "name": "bp", "description": "Szukaj w bazie postaci", "options": []M{query, page}},
	}
}
func registryGroups() []M {
	groups := []M{}
	for _, cmd := range registryCommands() {
		action := "list"
		if cmd["name"] == "bp" {
			action = "search"
		}
		groups = append(groups, M{"type": 2, "name": cmd["name"], "description": cmd["description"], "options": []M{sub(action, cmd["description"].(string), cmd["options"].([]M)...)}})
	}
	return groups
}
func (h Handler) registryCommand(ctx context.Context, module string, opts []Option) M {
	q, page := "", "1"
	for _, o := range opts {
		switch o.Name {
		case "szukaj":
			q = fmt.Sprint(o.Value)
		case "strona":
			page = fmt.Sprint(o.Value)
		default:
			return msg("Nieznany parametr.")
		}
	}
	return h.registryPage(ctx, module, q, page, false)
}
func (h Handler) registryPage(ctx context.Context, module, q, page string, update bool) M {
	n, err := strconv.Atoi(page)
	if err != nil || n < 1 || (module != "lg" && module != "bp") || utf8.RuneCountInString(q) > 40 {
		return msg("Nieprawidłowe wyszukiwanie.")
	}
	// Never pass a Discord-supplied action or arbitrary parameters to the API.
	v, err := h.Router.Execute(ctx, core.Request{Module: module, Command: "search", Params: map[string]string{"q": q, "page": page}})
	if err != nil {
		return msg("Moduł jest niedostępny.")
	}
	result, ok := v.(registry.Result)
	if !ok {
		return msg("Nieprawidłowa odpowiedź rejestru.")
	}
	title, color := "Baza postaci", 0x81deb1
	if module == "lg" {
		title, color = "Listy gończe", 0xf2c56e
	}
	fields := []M{}
	for _, p := range result.People {
		name := p.Name
		if p.Guild != "" {
			name += " · " + p.Guild
		}
		desc := md(p.Short)
		if p.Title != "" {
			desc += "\n" + md(short(p.Title, 160))
		}
		fields = append(fields, M{"name": md(name), "value": desc})
	}
	for _, w := range result.Wanted {
		who := w.Name
		if who == "" {
			who = "Imię nieznane"
			if len(w.Suggestions) > 0 {
				who = "Sugestie · " + short(strings.Join(w.Suggestions, " / "), 128)
			}
		} else if w.Guild != "" {
			who += " · " + w.Guild
		}
		line := fmt.Sprintf("%s\n**%s** · %s · [#%d](https://delwing.github.io/arkadia-mapa/?loc=%d) · <t:%d:R>", md(who), w.Reward.String(), md(short(w.Area, 55)), w.Room, w.Room, w.ScannedAt.Unix())
		fields = append(fields, M{"name": md(w.Description), "value": line})
	}
	embed := M{"title": title, "color": color, "fields": fields, "footer": M{"text": fmt.Sprintf("Wyniki %d  ·  Strona %d/%d", result.Count, result.Page, result.Pages)}}
	if q != "" {
		embed["description"] = "Szukasz **" + md(q) + "**"
	}
	if result.Count == 0 {
		embed["description"] = "Brak wyników."
	}
	buttons := []M{}
	for _, b := range []struct {
		label string
		to    int
	}{{"Poprzednia", result.Page - 1}, {"Odśwież", result.Page}, {"Następna", result.Page + 1}} {
		if b.to < 1 || b.to > result.Pages {
			continue
		}
		buttons = append(buttons, M{"type": 2, "style": 2, "label": b.label, "custom_id": fmt.Sprintf("reg:%s:%d:%s", module, b.to, q)})
	}
	data := M{"embeds": []M{embed}, "allowed_mentions": M{"parse": []string{}}, "components": []M{{"type": 1, "components": buttons}}}
	if update {
		return M{"type": 7, "data": data}
	}
	data["flags"] = 64
	return M{"type": 4, "data": data}
}
