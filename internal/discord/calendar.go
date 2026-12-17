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

// Discord advances relative timestamps itself, without edits on every tick.
func worldEmbed(w *calendar.WorldView) M {
	if w.BornAt == 0 {
		return M{"title": "🌘  Ciemność", "color": 0x788496, "description": "Brak pomiarów. W Mudlecie wpisz `system`."}
	}
	color := 0xA08DE9
	switch {
	case w.Stale:
		color = 0x788496
	case w.Percent >= 94:
		color = 0xE66B64
	case w.Percent >= 90:
		color = 0xE5A94F
	}
	lines := []string{
		fmt.Sprintf("Ostatnia Apokalipsa   **<t:%d:f>**   ·   <t:%d:R>", w.BornAt, w.BornAt),
		fmt.Sprintf("Wiek świata   **%s**   ·   pomiar <t:%d:R>", w.MeasuredUptime(), w.MeasuredAt),
		fmt.Sprintf("Zajętość pamięci LPMud   ·   maksimum **%d%%**", w.Peak),
	}
	if w.Rate != nil {
		lines = append(lines, fmt.Sprintf("Tempo **%s**   ·   próbki **%d**   ·   okres %d h %02d min", w.RateLabel(), w.TrendCount, w.Span/3600, w.Span/60%60))
	}
	lines = append(lines, "", "**Prognoza**   ·   Apokalipsa zwykle przy 94–95%")
	if w.Note != "" {
		lines = append(lines, w.Note)
	}
	for _, target := range w.Targets {
		text := target.Label
		if target.At > 0 {
			text = fmt.Sprintf("<t:%d:f>   ·   <t:%d:R>", target.At, target.At)
		} else if w.Note != "" && target.Percent > w.Percent {
			continue
		}
		if target.Percent == 100 {
			text += " (teoretycznie)"
		}
		lines = append(lines, fmt.Sprintf("**%d%%**   %s", target.Percent, text))
	}
	lines = append(lines, fmt.Sprintf("Typowe 14–15 dób od restartu   ·   <t:%d:d> – <t:%d:d>", w.TypicalFrom, w.TypicalTo))
	return M{"title": fmt.Sprintf("🌘  Ciemność   ·   %d%%", w.Percent), "color": color, "description": strings.Join(lines, "\n")}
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
	if s := v.Solar; s != nil {
		line := func(label string, e calendar.SolarEvent) string {
			return fmt.Sprintf("%s **%s IG**   ·   <t:%d:T>   ·   <t:%d:R>", label, e.Hour, e.At, e.At)
		}
		first, second := line("☀️ Jasno od", s.Light), line("🌙 Ciemno od", s.Dark)
		if s.Dark.At < s.Light.At {
			first, second = second, first
		}
		description = append(description, "", first, second,
			fmt.Sprintf("🌅 Wschód %s IG  <t:%d:t>   ·   🌇 Zmierzch %s IG  <t:%d:t>", s.Dawn.Hour, s.Dawn.At, s.Dusk.Hour, s.Dusk.At))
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
	description = append(description, "", status)
	return M{"title": title, "color": color, "description": strings.Join(description, "\n")}
}

var eventPolish = strings.NewReplacer(
	"Pelnia ksiezyca", "Pełnia księżyca", "Pelnia Mannslieb", "Pełnia Mannslieb",
	"Now Mannslieb", "Nów Mannslieb", "bezksiezycowa", "bezksiężycowa",
	"Blogoslawienstwo", "Błogosławieństwo", "Pierwszy Lyk", "Pierwszy Łyk",
	"Pierwszy dzien", "Pierwszy dzień",
)

func agendaEmbed(name string, v calendar.View, single bool) M {
	color := 0x29B89B
	if v.Domain == "imperium" {
		color = 0xE5A94F
	}
	card := M{"title": name, "color": color}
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
		row := fmt.Sprintf("%s  **%s**  ·  %s IG\n%s", icon, label, e.Date, when)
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
	card["description"] = strings.Join(rows, "\n\n")
	return card
}
