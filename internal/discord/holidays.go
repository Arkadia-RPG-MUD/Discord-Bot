package discord

import (
	"context"
	"fmt"
	"time"

	"arkadia-bot/internal/calendar"
)

func holidayMessage(h calendar.HolidayReminder) string {
	domain, icon := "Ishtar", "🌿"
	if h.Domain == "imperium" {
		domain, icon = "Imperium", "🏰"
	}
	prefix := ""
	if h.Here {
		prefix = "@here\n"
	}
	when := "Początek"
	if h.Minutes == 0 {
		when = "Właśnie się zaczyna"
	}
	estimate := ""
	if h.Approximate {
		estimate = " · czas przybliżony"
	}
	return fmt.Sprintf("%s%s **%s · %s**\n%s <t:%d:F> (<t:%d:R>)\n%s IG%s", prefix, icon, domain, reminderText(h.Name, 100), when, h.Start, h.Start, reminderText(h.Date, 80), estimate)
}

func (w *ReminderWorker) syncHolidays(ctx context.Context) error {
	if w.cfg.Calendar == nil {
		return nil
	}
	if err := w.prepare(); err != nil {
		return err
	}
	now := w.now()
	// Per-day slots recur every 12 or 13⅓ RL days. Tolerate a correction of
	// the real start time without suppressing a lead for next year's slot.
	const retention = 6 * 24 * 60 * 60
	for id, start := range w.state.Holidays {
		if now.Unix()-start > retention {
			delete(w.state.Holidays, id)
			w.dirty = true
		}
	}
	if w.dirty {
		if err := w.save(); err != nil {
			return err
		}
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		now = w.now()
		if w.cfg.quiet(now) {
			return nil
		}
		// Never hold the game-clock lock across an HTTP request. Re-read the
		// schedule after each successful POST in case settings or time changed.
		var next calendar.HolidayReminder
		for _, h := range w.cfg.Calendar.DueHolidays(now) {
			if prev, ok := w.state.Holidays[h.ID]; ok && h.Start-prev < retention && prev-h.Start < retention {
				continue
			}
			if w.cfg.quiet(time.Unix(h.At(), 0)) {
				continue
			}
			next = h
			break
		}
		if next.ID == "" {
			return nil
		}
		nonceID := fmt.Sprintf("holiday/%s/%d", next.ID, next.Start)
		deadline := time.Unix(next.Deadline(), 0)
		if err := w.postReminder(ctx, holidayMessage(next), nonceID, next.Here, deadline); err == errReminderDeferred {
			return nil
		} else if err != nil {
			return err
		}
		w.state.Holidays[next.ID] = next.Start
		w.dirty = true
		if err := w.save(); err != nil {
			return err
		}
	}
}
