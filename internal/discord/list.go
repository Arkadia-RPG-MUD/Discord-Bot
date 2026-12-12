package discord

import (
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"fmt"
	"strings"
	"unicode"
)

const pageSize = 10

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
func (h Handler) list(ctx context.Context, kind string, page int, update bool) M {
	v, e := h.Router.Execute(ctx, core.Request{Module: "timer", Command: "list", Params: map[string]string{"kind": kind}})
	if e != nil {
		return msg(e.Error())
	}
	return h.listData(v.([]timer.View), kind, page, update)
}
func (h Handler) listData(items []timer.View, kind string, page int, update bool) M {
	if kind == "" {
		kind = "all"
	}
	pages := max(1, (len(items)+pageSize-1)/pageSize)
	page = max(0, min(page, pages-1))
	var b strings.Builder
	fmt.Fprintf(&b, "**Timery — %d aktywnych | %d/%d**\nPozostałe godziny · czas serwera\n```text\n", len(items), page+1, pages)
	fmt.Fprintf(&b, "%-3s | %-38s | %7s | %-16s | %s\n", "M/K", "PRZEDMIOT", "h", "WYGASA", "ID")
	opts := []M{}
	for _, v := range items[page*pageSize : min(len(items), (page+1)*pageSize)] {
		k := "K"
		if v.Kind == "magic" {
			k = "M"
		}
		fmt.Fprintf(&b, "%-3s | %-38s | %7.1f | %-16s | %s\n", k, short(v.Name, 38), v.RemainingHours, v.ExpiresLocal, v.ID)
		opts = append(opts, M{"label": short(k+" | "+v.Name, 100), "value": fmt.Sprintf("%s:%d", v.ID, v.Version), "description": short(v.ID+" | "+v.ExpiresLocal, 100)})
	}
	if len(items) == 0 {
		b.WriteString("Brak aktywnych przedmiotów.\n")
	}
	b.WriteString("```")
	rows := []M{}
	if len(opts) > 0 {
		rows = append(rows, M{"type": 1, "components": []M{{"type": 3, "custom_id": fmt.Sprintf("timer:pick:%s:%d", kind, page), "placeholder": "Edytuj przedmiot…", "options": opts}}})
	}
	buttons := []M{}
	for _, x := range []struct {
		label    string
		page     int
		disabled bool
	}{{"Poprzednia", max(0, page-1), page == 0}, {"Odśwież", page, false}, {"Następna", min(pages-1, page+1), page == pages-1}} {
		// Component IDs must be unique even when navigation buttons are disabled.
		buttons = append(buttons, M{"type": 2, "style": 2, "label": x.label, "custom_id": fmt.Sprintf("timer:nav:%s:%d:%d", kind, x.page, len(buttons)), "disabled": x.disabled})
	}
	rows = append(rows, M{"type": 1, "components": buttons})
	data := M{"content": b.String(), "components": rows, "embeds": []M{}, "allowed_mentions": M{"parse": []string{}}}
	typ := 4
	if update {
		typ = 7
	} else {
		data["flags"] = 64
	}
	return M{"type": typ, "data": data}
}
