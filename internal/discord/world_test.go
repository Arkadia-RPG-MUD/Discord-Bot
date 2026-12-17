package discord

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"arkadia-bot/internal/calendar"
)

func TestWorldInClockOnly(t *testing.T) {
	v := sampleCalendar()
	rate := 8.0
	const born = int64(1796890274)
	v.World = &calendar.WorldView{
		BornAt: born, MeasuredAt: born + 7*86400 + 4*3600 + 38*60 + 32, UptimeSeconds: 7*86400 + 5*3600 + 43*60 + 32,
		TypicalFrom: born + 14*86400, TypicalTo: born + 15*86400,
		Percent: 56, Peak: 57, Rate: &rate, TrendCount: 12, Span: 21600,
		Targets: []calendar.WorldTarget{{Percent: 94, At: 1800000040}, {Percent: 95, At: 1800000050}, {Percent: 100, At: 1800000100}},
	}
	views := []calendar.View{v, v}
	cards := calendarData(views, true)["embeds"].([]M)
	if len(cards) != 3 || strings.Contains(fmt.Sprint(calendarData(views, false)), "Ciemność") {
		t.Fatal("world must be shown once, on the clock")
	}
	text := fmt.Sprint(cards[2])
	for _, want := range []string{"Ciemność opanowała 56% świata", "Apokalipsa", "7 dni 5 godz. 43 min", "57%", "8,00 pkt proc./dobę", "<t:1796890274:R>", "94%", "95%", "100%", "teoretycznie", "<t:1800000040:f>", "<t:1800000050:f>", "<t:1800000100:f>"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	if n := len(utf16.Encode([]rune(fmt.Sprint(cards)))); n > 6000 {
		t.Fatal(n)
	}
	v.World.Percent = 94
	if worldEmbed(v.World)["color"] == cards[2]["color"] {
		t.Fatal("threshold warning color missing")
	}
	if !strings.Contains(fmt.Sprint(calendarReply([]calendar.View{v}, true)), "Ciemność") {
		t.Fatal("missing slash reply")
	}
	v.World = &calendar.WorldView{}
	if txt := fmt.Sprint(worldEmbed(v.World)); !strings.Contains(txt, "system") || strings.Contains(txt, "<t:0:") {
		t.Fatal(txt)
	}
	v.World = &calendar.WorldView{BornAt: born, MeasuredAt: born + 60, TypicalFrom: born + 14*86400, TypicalTo: born + 15*86400, Percent: 56, Stale: true, Note: "Pomiar starszy niż 6 h.", Targets: []calendar.WorldTarget{{Percent: 94, Label: "Brak prognozy"}}}
	if txt := fmt.Sprint(worldEmbed(v.World)); !strings.Contains(txt, "starszy") || strings.Contains(txt, "<t:0:") {
		t.Fatal(txt)
	}
}
