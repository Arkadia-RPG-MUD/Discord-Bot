package discord

import (
	"arkadia-bot/internal/timer"
	"context"
	"fmt"
)

// Only a signed slash interaction can supply a channel for a direct, public
// response. API parameters and the actor's name cannot override the route.
type slashChannel struct{}

func (h Handler) boardFor(kind string) *Board {
	if kind == "magic" && h.MagicBoard != nil {
		return h.MagicBoard
	}
	return h.Board
}

// ConnectAnnouncements runs before serving requests or starting workers.
func (h Handler) ConnectAnnouncements(s *timer.Service) {
	if h.Board == nil {
		return
	}
	s.Announcements = h
	h.Board.store = s.Store
	if h.MagicBoard != nil {
		h.MagicBoard.store = s.Store
	}
}

// Target is evaluated after the catalog has resolved the actual item type.
// A local slash response is itself the announcement. Other origins use REST.
func (h Handler) Target(ctx context.Context, kind string) string {
	b := h.boardFor(kind)
	if b == nil || ctx.Value(slashChannel{}) == b.channel {
		return ""
	}
	return b.channel
}

func (h Handler) Wake(kind string) {
	select {
	case h.boardFor(kind).wake <- struct{}{}:
	default: // A pending sync already covers this item.
	}
}

func (h Handler) addedCard(v timer.View) M {
	reply := h.card(v, false, true)
	label := "Dodano klucz"
	if v.Kind == "magic" {
		label = "Dodano przedmiot magiczny"
	}
	reply["data"].(M)["content"] = label + "."
	return reply
}

func addedReceipt(item timer.View, channel string) string {
	return fmt.Sprintf("Dodano **%s**. Karta pojawi się na <#%s>.", md(item.Name), channel)
}

// Acknowledge only successful POSTs, without changing the user-visible version
// or overwriting a concurrent edit. The record ID is stable across retries.
func (b *Board) announce(ctx context.Context, items []timer.View) (bool, error) {
	sent := false
	for _, v := range items {
		if v.AnnouncementTarget != b.channel || b.store == nil {
			continue
		}
		// An edit or removal may have happened while posting an earlier card.
		// Let the next snapshot supply the current version in that case.
		current, err := b.store.Get(v.ID)
		if err != nil || current.Version != v.Version || current.PendingAnnouncement != b.channel {
			continue
		}
		data := (Handler{}).addedCard(v)["data"].(M)
		if _, err := b.post(ctx, data, "add/"+v.ID); err != nil {
			return sent, err
		}
		sent = true
		if _, err := b.store.Update(v.ID, func(item timer.Item) (timer.Item, error) {
			if item.PendingAnnouncement == b.channel {
				item.PendingAnnouncement = ""
			}
			return item, nil
		}); err != nil {
			return sent, err
		}
	}
	return sent, nil
}
