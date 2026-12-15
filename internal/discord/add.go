package discord

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"fmt"
	"strings"
)

func addField(id, label, placeholder string, maxLength int, required bool) M {
	return M{"type": 18, "label": label, "component": M{"type": 4, "style": 1, "custom_id": id, "placeholder": placeholder, "max_length": maxLength, "required": required}}
}

func addSearchModal() M {
	return M{"type": 9, "data": M{"custom_id": "timer:add-query", "title": "Dodaj klucz lub magię", "components": []M{
		addField("query", "Początek lub fragment nazwy", "np. azurowy, zloty klucz (puste = lista)", 150, false),
	}}}
}

func modalValues(i Interaction) map[string]string {
	p := map[string]string{}
	for _, c := range i.Data.Components {
		for _, f := range c.Components {
			p[f.CustomID] = f.Value
		}
		if c.Component != nil {
			p[c.Component.CustomID] = c.Component.Value
		}
	}
	return p
}

func (h Handler) addResults(ctx context.Context, query string) M {
	v, err := h.Router.Execute(ctx, core.Request{Module: "timer", Command: "catalog-search", Params: map[string]string{"name": query}})
	if err != nil {
		return msg(err.Error())
	}
	entries := v.([]catalog.Entry)
	rows := []M{}
	content := "**Wybierz klucz lub magię**"
	if strings.TrimSpace(query) != "" {
		content += "\nSzukano: " + md(short(query, 150))
	}
	if len(entries) == 0 {
		content += "\nBrak dopasowań. Zmień fragment nazwy."
	} else if len(entries) == 1 {
		e := entries[0]
		kind := "Klucz"
		if e.Kind == "magic" {
			kind = "Magia"
		}
		content = "**Znaleziono jeden przedmiot**\n" + kind + " · **" + md(e.Name) + "**"
		rows = append(rows, M{"type": 1, "components": []M{{"type": 2, "style": 1, "label": "Dodaj", "custom_id": "timer:add-open:" + e.ID()}}})
	} else {
		opts := []M{}
		for _, e := range entries[:min(25, len(entries))] {
			kind := "Klucz"
			if e.Kind == "magic" {
				kind = "Magia"
			}
			opts = append(opts, M{"label": short(e.Name, 100), "value": e.ID(), "description": kind})
		}
		if len(entries) > 25 {
			content += "\nPonad 25 wyników; zawęź wyszukiwanie, jeśli nie widzisz przedmiotu."
		}
		rows = append(rows, M{"type": 1, "components": []M{{"type": 3, "custom_id": "timer:add-pick", "placeholder": "Wybierz przedmiot…", "min_values": 1, "max_values": 1, "options": opts}}})
	}
	rows = append(rows, M{"type": 1, "components": []M{{"type": 2, "style": 2, "label": "Szukaj ponownie", "custom_id": "timer:add-search"}}})
	// Modal submissions cannot open another modal directly. Respond with a private button or menu.
	return M{"type": 4, "data": M{"content": content, "flags": 64, "components": rows, "allowed_mentions": M{"parse": []string{}}}}
}

func (h Handler) addEntry(ctx context.Context, id string) (catalog.Entry, error) {
	v, err := h.Router.Execute(ctx, core.Request{Module: "timer", Command: "catalog-entry", Params: map[string]string{"id": id}})
	if err != nil {
		return catalog.Entry{}, err
	}
	return v.(catalog.Entry), nil
}

func addDetailsModal(e catalog.Entry) M {
	kind := "K"
	if e.Kind == "magic" {
		kind = "M"
	}
	// A read-only text display preserves the full selected name (modal titles are limited to 45 chars).
	return M{"type": 9, "data": M{"custom_id": "timer:add-save:" + e.ID(), "title": "Dodaj przedmiot · " + kind, "components": []M{
		{"type": 10, "content": "**" + md(e.Name) + "**"},
		addField("taken_at", "Data wyjęcia (RRRR-MM-DD GG:MM)", "Puste = teraz; czas serwera", 35, false),
		addField("hours", "Ważność (godziny)", "Puste = domyślna ważność przedmiotu", 5, false),
		addField("allies", "Sojusznicy (po przecinku)", "Puste = tylko nasz", 800, false),
		addField("location", "Lokalizacja wyjęcia", "np. Brokilon - Rusalka", 150, false),
	}}}
}

func (h Handler) saveAdded(ctx context.Context, i Interaction, id string) M {
	e, err := h.addEntry(ctx, id)
	if err != nil {
		return msg(err.Error())
	}
	input := modalValues(i)
	// Only the chosen catalog entry is authoritative; accept the four editable fields.
	p := map[string]string{"name": e.Name, "kind": e.Kind}
	for _, k := range []string{"taken_at", "hours", "allies", "location"} {
		p[k] = input[k]
	}
	v, err := h.Router.Execute(ctx, core.Request{Module: "timer", Command: "add", Params: p, Actor: "discord/" + i.Member.User.ID})
	if err != nil {
		return msg(err.Error())
	}
	item := v.(timer.View)
	// Update the private search response; the board worker updates the public board separately.
	content := fmt.Sprintf("Dodano **%s** · wygasa %s.", md(item.Name), item.ExpiresLocal)
	board := h.Board
	if item.Kind == "magic" && h.MagicBoard != nil {
		board = h.MagicBoard
	}
	if board != nil && board.Link() != "" {
		content += "\n[Otwórz rejestr gildii](" + board.Link() + ")"
	}
	return M{"type": 7, "data": M{"content": content, "components": []M{}, "embeds": []M{}, "allowed_mentions": M{"parse": []string{}}}}
}
