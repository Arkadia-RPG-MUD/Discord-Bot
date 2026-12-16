package discord

import (
	"arkadia-bot/internal/calendar"
	"arkadia-bot/internal/core"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
)

func sampleCalendar() calendar.View {
	return calendar.View{
		Domain: "ishtar", Status: "locked", Checked: 1800000000, Uncertainty: 6,
		Hour: "19:07", Date: "33 Velen", Season: "Jesień", Part: "Noc",
		Daylight: "night", DaylightSource: "gmcp",
		Solar: &calendar.SolarView{
			Light: calendar.SolarEvent{Hour: "07:00", At: 1800000240},
			Dark: calendar.SolarEvent{Hour: "19:00", At: 1800001320},
			Dawn: calendar.SolarEvent{Hour: "06:00", At: 1800000120},
			Dusk: calendar.SolarEvent{Hour: "18:00", At: 1800001200},
		},
		Events: []calendar.Event{
			{Name: "Saovine", Date: "45 Velen", Active: true, End: 1800000350},
			{Name: "Pelnia ksiezyca", Date: "1 Saovine", Start: 1800000400},
		},
	}
}

func TestSeparateClockAndAgenda(t *testing.T) {
	v := sampleCalendar()
	c := clockEmbed("Ishtar", v)
	a := agendaEmbed("Ishtar", v, false)
	clock, agenda := fmt.Sprint(c), fmt.Sprint(a)
	for _, want := range []string{"19:07 IG", "Jesień", "LOCK", "ciemno", "GMCP", "Jasno od", "Ciemno od", "Wschód", "Zmierzch", "<t:1800000240:R>"} {
		if !strings.Contains(clock, want) || strings.Contains(agenda, want) {
			t.Fatal(want, clock, agenda)
		}
	}
	for _, want := range []string{"Saovine", "Pełnia księżyca", "Trwa", "<t:1800000350:f>", "<t:1800000400:R>"} {
		if strings.Contains(clock, want) || !strings.Contains(agenda, want) {
			t.Fatal(want, clock, agenda)
		}
	}
	if strings.Contains(clock, "do 6 s RL") { t.Fatal(clock) }
	v.Status, v.DaylightSource = "approximate", "forecast"
	clock = fmt.Sprint(clockEmbed("Ishtar", v))
	if !strings.Contains(clock, "do 6 s RL") || !strings.Contains(clock, "prognoza") { t.Fatal(clock) }
	v.Status, v.EdgeAt = "holdover", 1799900000
	if !strings.Contains(fmt.Sprint(clockEmbed("Ishtar", v)), "<t:1799900000:R>") { t.Fatal("missing last lock") }
	v.Status = "locked"
	colors := map[int]bool{}
	for _, part := range []string{"Wschód", "Dzień", "Zmierzch", "Noc"} {
		v.Part = part
		colors[clockEmbed("Ishtar", v)["color"].(int)] = true
	}
	if len(colors) != 4 { t.Fatal(colors) }
}

func TestCalendarLimitsAndMissingDomain(t *testing.T) {
	v := sampleCalendar()
	for i := 0; i < 10; i++ {
		v.Events = append(v.Events, calendar.Event{Name: strings.Repeat("🎪", 220), Start: 1800000400})
	}
	data := calendarData([]calendar.View{v,v}, false)
	size := 0
	for _, card := range data["embeds"].([]M) {
		size += len(utf16.Encode([]rune(card["title"].(string)+card["description"].(string))))
	}
	if size > 6000 { t.Fatal(size) }
	for _, clock := range []bool{false,true} {
		cards := calendarData([]calendar.View{v, {Domain:"imperium", Status:"waiting"}}, clock)["embeds"].([]M)
		if len(cards)!=2 || !strings.Contains(fmt.Sprint(cards[1]), "synchronizacji") || strings.Contains(fmt.Sprint(cards[1]), "<t:0:") { t.Fatal(cards) }
	}
}

type discordCalendarFixture struct{ v calendar.View }
func (f *discordCalendarFixture) Name() string { return "calendar" }
func (f *discordCalendarFixture) Execute(_ context.Context, req core.Request) (any,error) {
	if req.Command!="list" && req.Command!="status" { return nil,fmt.Errorf("unexpected command") }
	if req.Params["domain"]=="ishtar" { return f.v,nil }
	return []calendar.View{f.v},nil
}

func TestCalendarInteraction(t *testing.T) {
	r := core.New()
	r.Register(&discordCalendarFixture{sampleCalendar()})
	h := Handler{Router:r, Guild:"1", Roles:map[string]bool{"42":true}}
	var i Interaction
	i.Type, i.Guild, i.Member.User.ID, i.Member.Roles, i.Data.Name = 2, "1", "2", []string{"42"}, "bot"
	for cmd, title := range map[string]string{"clock":"Zegar Arkadii","list":"Kalendarz świąt"} {
		i.Data.Options = []Option{{Name:"calendar", Options:[]Option{{Name:cmd, Options:[]Option{{Name:"domain",Value:"ishtar"}}}}}}
		d := h.handle(context.Background(), i)["data"].(M)
		if d["flags"]!=64 || !strings.Contains(d["content"].(string),title) || d["allowed_mentions"]==nil { t.Fatal(d) }
	}
}

func TestCalendarBoardStateAndTicks(t *testing.T) {
	r := core.New()
	fixture := &discordCalendarFixture{sampleCalendar()}
	r.Register(fixture)
	path := filepath.Join(t.TempDir(),"calendar")
	var mu sync.Mutex
	var calls []string
	nonces := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,req *http.Request){
		mu.Lock()
		defer mu.Unlock()
		var body M
		if err:=json.NewDecoder(req.Body).Decode(&body);err!=nil { t.Error(err);return }
		if body["embeds"]==nil || body["allowed_mentions"]==nil || body["flags"]!=nil { t.Error(body) }
		calls=append(calls,req.Method+" "+req.URL.Path)
		if req.Method=="POST" {
			nonce,_:=body["nonce"].(string)
			if nonce=="" || nonces[nonce] { t.Error("missing or duplicate nonce") }
			nonces[nonce]=true
			fmt.Fprintf(w,`{"id":"%d"}`,len(nonces))
		}
	}))
	defer server.Close()
	now:=time.Unix(1800000000,0)
	run:=func(b *Board) {
		t.Helper()
		b.base=server.URL
		if err:=b.Sync(context.Background(),now);err!=nil { t.Fatal(err) }
	}
	agenda:=NewCalendarBoard(r,"1","2","test",path)
	clock:=NewClockBoard(r,"1","2","test",path)
	run(agenda)
	run(clock)
	fixture.v.Hour="19:10"
	now=now.Add(5*time.Second)
	run(agenda)
	run(clock)
	run(NewCalendarBoard(r,"1","2","test",path))
	run(NewClockBoard(r,"1","2","test",path))
	mu.Lock()
	defer mu.Unlock()
	const route="/channels/2/messages"
	want:=[]string{"POST "+route,"POST "+route,"PATCH "+route+"/2","PATCH "+route+"/1","PATCH "+route+"/2"}
	if strings.Join(calls,",")!=strings.Join(want,",") { t.Fatal(calls) }
}
