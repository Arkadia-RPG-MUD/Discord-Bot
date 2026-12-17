package discord

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

const pageSize = 5

func short(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '`' {
			return ' '
		}
		return r
	}, s)
	rr := []rune(s)
	if len(rr) > n {
		return string(rr[:n-1]) + "…"
	}
	return s
}
func md(s string) string {
	return strings.NewReplacer("\\", "\\\\", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "(", "\\(", ")", "\\)", "~", "\\~", "<", "‹", ">", "›", "|", "¦", "`", "’").Replace(s)
}
func link(name, url string) string {
	if url != "" {
		return "[" + md(name) + "](" + url + ")"
	}
	return md(name)
}

func keyDescription(description string, limit int) string {
	if desc := strings.TrimSpace(description); desc != "" {
		return md(short(desc, limit))
	}
	return "🔴 **Brak opisu — uzupełnij w katalogu kluczy (WWW).**"
}

func (h Handler) list(ctx context.Context, kind string, page int, update bool) M {
	p := map[string]string{"kind": kind}
	if kind == "archive" {
		p = map[string]string{"status": "archive"}
	}
	v, e := h.Router.Execute(ctx, core.Request{Module: "timer", Command: "list", Params: p})
	if e != nil {
		return msg(e.Error())
	}
	reply := h.listData(v.([]timer.View), kind, page, update)
	if b := h.boardFor(kind); update && b != nil && b.kind == kind {
		reply["data"].(M)["content"] = boardHeading(time.Now())
	}
	return reply
}
func (h Handler) listData(items []timer.View, kind string, page int, update bool) M {
	if kind == "" {
		kind = "all"
	}
	title := "Timery — aktywne"
	if kind == "archive" {
		title = "Archiwum"
	} else if kind == "key" {
		title = "Klucze — aktywne"
	} else if kind == "magic" {
		title = "Magia — aktywna"
	}
	// Limit both the number of items and the embed length.
	type listRow struct {
		text   string
		option M
		key    bool
	}
	chunks := [][]listRow{{}}
	used := 0
	for _, v := range items {
		k, symbol := "K", "🔑 K"
		if v.Kind == "magic" {
			k, symbol = "M", "🔮 M"
		}
		shared := "—"
		if len(v.Allies) > 0 {
			shared = strings.Join(v.Allies, ", ")
		}
		loc := v.Location
		if loc == "" {
			loc = "—"
		}
		var row strings.Builder
		fmt.Fprintf(&row, "\n**%s · %s**\n", symbol, link(short(v.Name, 100), v.MapURL))
		if v.Kind == "key" {
			row.WriteString(keyDescription(v.Description, 1024) + "\n")
		}
		fmt.Fprintf(&row, "**%.1f h** · Wygasa: %s\n", v.RemainingHours, v.ExpiresLocal)
		fmt.Fprintf(&row, "Wspólny: %s · Wyjęcie: %s\n", md(short(shared, 80)), md(short(loc, 110)))
		fmt.Fprintf(&row, "ID: `%s`\n", v.ID)
		if kind == "archive" {
			if v.Status == "done" {
				row.WriteString("✅ **Zrobiony**\n")
			} else {
				fmt.Fprintf(&row, "↳ %s\n", v.Status)
			}
		}
		text := row.String()
		size := len(utf16.Encode([]rune(text)))
		n := len(chunks) - 1
		if len(chunks[n]) >= pageSize || (len(chunks[n]) > 0 && used+size > 3800) {
			chunks = append(chunks, []listRow{})
			n++
			used = 0
		}
		chunks[n] = append(chunks[n], listRow{text: text, key: v.Kind == "key" && v.Status == "active", option: M{"label": short(k+" | "+v.Name, 100), "value": fmt.Sprintf("%s:%d", v.ID, v.Version), "description": short(v.ID+" | "+v.ExpiresLocal, 100)}})
		used += size
	}
	pages := len(chunks)
	page = max(0, min(page, pages-1))
	var b strings.Builder
	fmt.Fprintf(&b, "**%s · %d przedmiotów · %d/%d**\nNajbliższe wygaśnięcie na górze · czas serwera\n", title, len(items), page+1, pages)
	opts := []M{}
	keys := []M{}
	for _, row := range chunks[page] {
		b.WriteString(row.text)
		if kind != "archive" {
			opts = append(opts, row.option)
			if row.key {
				keys = append(keys, row.option)
			}
		}
	}
	if len(items) == 0 {
		b.WriteString("Brak przedmiotów.\n")
	}
	rows := []M{}
	if len(opts) > 0 {
		rows = append(rows, M{"type": 1, "components": []M{{"type": 3, "custom_id": fmt.Sprintf("timer:pick:%s:%d", kind, page), "placeholder": "Edytuj przedmiot…", "options": opts}}})
	}
	if len(keys) > 0 {
		rows = append(rows, M{"type": 1, "components": []M{{
			"type": 3, "custom_id": "timer:finish", "placeholder": "Oznacz klucz jako zrobiony…", "options": keys,
		}}})
	}
	buttons := []M{}
	for _, x := range []struct {
		label    string
		page     int
		disabled bool
	}{{"Poprzednia", max(0, page-1), page == 0}, {"Odśwież", page, false}, {"Następna", min(pages-1, page+1), page == pages-1}} {
		buttons = append(buttons, M{"type": 2, "style": 2, "label": x.label, "custom_id": fmt.Sprintf("timer:nav:%s:%d:%d", kind, x.page, len(buttons)), "disabled": x.disabled})
	}
	if kind != "archive" {
		buttons = append(buttons, M{"type": 2, "style": 1, "label": "Dodaj", "custom_id": "timer:add-search"})
	}
	rows = append(rows, M{"type": 1, "components": buttons})
	// Embed permits 4096 characters and keeps Markdown links clickable. No code block.
	data := M{"content": "Ostatnie odświeżenie <t:" + fmt.Sprint(time.Now().Unix()) + ":R>", "embeds": []M{{"description": b.String()}}, "components": rows, "allowed_mentions": M{"parse": []string{}}}
	typ := 4
	if update {
		typ = 7
	} else {
		data["flags"] = 64
	}
	return M{"type": typ, "data": data}
}
func (h Handler) keysPage(ctx context.Context, page int, update bool) M {
	v, e := h.Router.Execute(ctx, core.Request{Module: "timer", Command: "keys"})
	if e != nil {
		return msg(e.Error())
	}
	items := v.([]catalog.Entry)
	const n = 6
	pages := max(1, (len(items)+n-1)/n)
	page = max(0, min(page, pages-1))
	var b strings.Builder
	fmt.Fprintf(&b, "**Katalog kluczy (%d) | %d/%d**\n", len(items), page+1, pages)
	for _, entry := range items[page*n : min(len(items), (page+1)*n)] {
		id := entry.LocationID
		if id == "" {
			id = "brak ID"
		}
		desc := entry.Description
		if desc == "" {
			desc = "brak opisu"
		}
		fmt.Fprintf(&b, "%s | %s | %s\n", link(short(entry.Name, 100), entry.MapURL()), md(id), md(short(desc, 100)))
	}
	data := M{"content": "", "embeds": []M{{"description": b.String()}}, "allowed_mentions": M{"parse": []string{}}, "components": []M{{"type": 1, "components": []M{{"type": 2, "style": 2, "label": "Poprzednia", "custom_id": fmt.Sprintf("timer:keys:%d:prev", max(0, page-1)), "disabled": page == 0}, {"type": 2, "style": 2, "label": "Następna", "custom_id": fmt.Sprintf("timer:keys:%d:next", min(pages-1, page+1)), "disabled": page == pages-1}}}}}
	typ := 4
	if update {
		typ = 7
	} else {
		data["flags"] = 64
	}
	return M{"type": typ, "data": data}
}
