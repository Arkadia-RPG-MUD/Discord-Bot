package discord

import (
	"arkadia-bot/internal/calendar"
	"fmt"
	"strings"
	"unicode/utf16"
)

// The two public messages and the private slash replies share a renderer.
// Keep the clock out of the agenda so its ticks do not invalidate the agenda.
func calendarData(views []calendar.View, clock bool) M {
	title := "📅  Kalendarz świąt"
	if clock {
		title = "🕰️  Zegar Arkadii"
	}
	embeds := make([]M, 0, 2)
	for _, v := range views {
		if len(embeds) == 2 {
			break
		}
		name := "Ishtar"
		if v.Domain == "imperium" {
			name = "Imperium"
		}
		if clock {
			embeds = append(embeds, clockEmbed(name, v))
		} else {
			embeds = append(embeds, agendaEmbed(name, v, len(views) == 1))
		}
	}
	if clock && len(views) > 0 && views[0].World != nil {
		embeds = append(embeds, worldEmbed(views[0].World))
	}
	return M{"content": "## " + title, "embeds": embeds, "allowed_mentions": M{"parse": []string{}}}
}

// Keep the clock and the agenda in their existing board messages. Discord
// advances relative timestamps itself. Show the real age to minute precision
// so an unsynchronised game clock does not cause an edit on every poll.
func worldAge(seconds int64) string {
	days := seconds / 86400
	prefix := ""
	if days == 1 {
		prefix = "1 dzień "
	} else if days > 1 {
		prefix = fmt.Sprintf("%d dni ", days)
	}
	return fmt.Sprintf("%s%d godz. %02d min", prefix, seconds/3600%24, seconds/60%60)
}

func worldEmbed(w *calendar.WorldView) M {
	if w.BornAt == 0 {
		return M{"title": "🌘  Ciemność", "color": 0x788496, "description": "Brak pomiarów. W Mudlecie wpisz `system`."}
	}
	color := 0xAD94EC
	icon := "🌘"
	switch {
	case w.Stale:
		color = 0x788496
	case w.Percent >= 94:
		icon, color = "🌑", 0xED7974
	case w.Percent >= 90:
		color = 0xE5A94F
	}
	description := fmt.Sprintf("Ostatnia Apokalipsa  <t:%d:f>  ·  <t:%d:R>\nŚwiat istnieje **%s**", w.BornAt, w.BornAt, worldAge(w.UptimeSeconds))
	description += fmt.Sprintf("\nPomiar <t:%d:R>", w.MeasuredAt)
	if w.Peak > w.Percent {
		description += fmt.Sprintf("  ·  maksimum **%d%%**", w.Peak)
	}
	if w.Rate != nil {
		description += "  ·  **" + w.RateLabel() + "**"
	}
	card := M{"title": fmt.Sprintf("%s  Ciemność opanowała %d%% świata", icon, w.Percent), "color": color, "description": description}
	var lines []string
	var full string
	for _, target := range w.Targets {
		text := target.Label
		if target.At > 0 {
			text = fmt.Sprintf("<t:%d:f>  ·  <t:%d:R>", target.At, target.At)
		} else if !w.Estimated && w.Note != "" && target.Percent > w.Percent {
			continue
		}
		if target.Percent == 100 {
			full = text
			continue
		}
		lines = append(lines, fmt.Sprintf("**%d%%**  %s", target.Percent, text))
	}
	if w.Note != "" {
		lines = append(lines, w.Note)
	}
	if len(lines) == 0 {
		lines = append(lines, "Oczekiwanie na pomiar.")
	}
	fields := []M{{"name": "⏳  Apokalipsa · zwykle przy 94–95%", "value": strings.Join(lines, "\n")}}
	if full != "" {
		fields = append(fields, M{"name": "100% · teoretycznie", "value": full, "inline": true})
	}
	fields = append(fields, M{"name": "14–15 dni od odrodzenia", "value": fmt.Sprintf("<t:%d:d> – <t:%d:d>", w.TypicalFrom, w.TypicalTo), "inline": true})
	card["fields"] = fields
	if w.Rate != nil && !w.Estimated && !w.Stale {
		card["footer"] = M{"text": fmt.Sprintf("Trend z pomiarów  •  %d próbek  •  %d godz. %02d min", w.TrendCount, w.Span/3600, w.Span/60%60)}
	}
	return card
}

func calendarReply(views []calendar.View, clock bool) M {
	data := calendarData(views, clock)
	data["flags"] = 64
	return M{"type": 4, "data": data}
}

func clockEmbed(name string, v calendar.View) M {
	icon, color := "🕓", 0x788496
	switch v.Part {
	case "Wschód":
		icon, color = "🌅", 0xF09A52
	case "Dzień":
		icon, color = "☀️", 0x43B5DF
	case "Zmierzch":
		icon, color = "🌇", 0xB279DA
	case "Noc":
		icon, color = "🌙", 0x6774D9
	}
	title := icon + "  " + name
	if v.Hour != "" {
		title += "   ·   " + v.Hour + " IG"
	}
	var description []string
	if v.Date != "" {
		date := v.Date
		if v.DateUncertain {
			date += " (orientacyjna)"
		}
		if v.Season != "" {
			date += "   ·   " + v.Season
		}
		description = append(description, date)
	}
	if v.Daylight == "day" || v.Daylight == "night" {
		light, source := "ciemno", "prognoza"
		if v.Daylight == "day" {
			light = "jasno"
		}
		if v.DaylightSource == "gmcp" {
			source = "GMCP"
		}
		phase := "**" + light + "** (" + source + ")"
		if v.Part != "" {
			phase = v.Part + "   ·   " + phase
		}
		description = append(description, phase)
	}
	if v.Checked == 0 {
		description = append(description, "Brak synchronizacji. W Mudlecie wpisz `/kal sync`.")
		return M{"title": title, "description": strings.Join(description, "\n"), "color": color}
	}
	dot := "🟡"
	switch v.Status {
	case "locked":
		dot = "🟢"
	case "holdover":
		dot = "🔵"
	case "desync", "conflict", "stale":
		dot, color = "🔴", 0xE66B64
	}
	status := dot + " **" + calendar.StatusLabel(v.Status) + "**"
	if v.Status == "approximate" && v.Uncertainty > 0 {
		status += fmt.Sprintf("   ·   do %d s RL", v.Uncertainty)
	}
	if v.Status == "holdover" && v.EdgeAt > 0 {
		status += fmt.Sprintf("   ·   ostatnie przejście GMCP <t:%d:R>", v.EdgeAt)
	} else {
		status += fmt.Sprintf("   ·   pomiar <t:%d:R>", v.Checked)
	}
	switch v.Status {
	case "desync", "conflict":
		if v.DateUncertain {
			status += "\nPotrzebna jednoznaczna data z `czas` przed ponownym LOCK."
		} else {
			status += "\nMinuty przybliżone do kolejnej zmiany jasności."
		}
	case "stale":
		status += "\nOdśwież czas w Mudlecie przez `/kal sync`."
	}
	description = append(description, status)
	card := M{"title": title, "color": color, "description": strings.Join(description, "\n")}
	if s := v.Solar; s != nil {
		transition := func(name, phase string, at, edge calendar.SolarEvent) M {
			return M{"name": fmt.Sprintf("%s %s IG", name, at.Hour),
				"value":  fmt.Sprintf("**<t:%d:T>**  ·  <t:%d:R>\n%s %s IG  ·  <t:%d:t>", at.At, at.At, phase, edge.Hour, edge.At),
				"inline": true}
		}
		first := transition("☀️ Jasno od", "Wschód", s.Light, s.Dawn)
		second := transition("🌙 Ciemno od", "Zmierzch", s.Dark, s.Dusk)
		if s.Dark.At < s.Light.At {
			first, second = second, first
		}
		card["fields"] = []M{first, second}
	}
	return card
}

var eventPolish = strings.NewReplacer(
	"Pelnia ksiezyca", "Pełnia księżyca", "Pelnia Mannslieb", "Pełnia Mannslieb",
	"Now Mannslieb", "Nów Mannslieb", "bezksiezycowa", "bezksiężycowa",
	"Blogoslawienstwo", "Błogosławieństwo", "Pierwszy Lyk", "Pierwszy Łyk",
	"Pierwszy dzien", "Pierwszy dzień",
)

func agendaEmbed(name string, v calendar.View, single bool) M {
	icon, color := "🌿", 0x48BAA3
	if v.Domain == "imperium" {
		icon, color = "🏰", 0xE5A94F
	}
	card := M{"title": icon + "  " + name, "color": color}
	if v.Checked == 0 {
		card["description"] = "Terminy pojawią się po synchronizacji czasu."
		card["color"] = 0x788496
		return card
	}
	var rows []string
	used := 0
	for i, e := range v.Events {
		if i >= 8 || (!single && i >= 6) {
			break
		}
		label := eventPolish.Replace(e.Name)
		icon := "✦"
		switch {
		case strings.HasPrefix(label, "Pełnia"):
			icon = "🌕"
		case strings.HasPrefix(label, "Nów"), strings.HasPrefix(label, "Noc bez"):
			icon = "🌑"
		case strings.HasPrefix(label, "Festyn"):
			icon = "🎪"
		}
		when := fmt.Sprintf("<t:%d:f>  ·  <t:%d:R>", e.Start, e.Start)
		if e.Active {
			icon = "🟢"
			when = fmt.Sprintf("**Trwa** do <t:%d:f>  ·  koniec <t:%d:R>", e.End, e.End)
		}
		date := ""
		if e.Date != "" {
			date = "  ·  " + e.Date + " IG"
		}
		row := fmt.Sprintf("%s  **%s**%s\n%s", icon, label, date, when)
		if i == 0 && !e.Active {
			row = "**Najbliższe**  ·  " + row
		}
		// Include separators in a per-domain budget, even for astral emoji.
		size := len(utf16.Encode([]rune(row))) + 2
		if used+size > 2800 {
			break
		}
		used += size
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		rows = append(rows, "Brak nadchodzących wydarzeń.")
	}
	card["description"] = rows[0]
	if len(rows) > 1 {
		card["description"] = rows[0] + "\n\n" + strings.Join(rows[1:], "\n")
	}
	return card
}
