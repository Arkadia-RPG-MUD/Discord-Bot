package discord

import (
 "strings"
 "testing"
 "arkadia-bot/internal/calendar"
)
func TestCalendarTextSolarAndLock(t *testing.T) {
 var views []calendar.View
 for _,d:=range []string{"ishtar","imperium"} {
  v:=calendar.View{Domain:d, Status:"locked", Daylight:"night", DaylightSource:"gmcp", Uncertainty:6,Checked:1800000000,
   Solar:&calendar.SolarView{Light:calendar.SolarEvent{Hour:"07:00",At:1800000240},Dark:calendar.SolarEvent{Hour:"19:00",At:1800001320},Dawn:calendar.SolarEvent{Hour:"06:00",At:1800000120},Dusk:calendar.SolarEvent{Hour:"18:00",At:1800001200}}}
  for i:=0;i<8;i++ {v.Events=append(v.Events,calendar.Event{Name:strings.Repeat("X",100),Date:"30 Velen",Start:1800000400})}
  views=append(views,v)
 }
 msg:=calendarText(views)
 if strings.Contains(msg,"±")||strings.Count(msg,"Wschód")!=2||strings.Count(msg,"Zmierzch")!=2||strings.Count(msg,"LOCK")!=2||strings.Count(msg,"**ciemno** (GMCP)")!=2||
    !strings.Contains(msg,"<t:1800000120:R>")||len([]rune(msg))>2000 {t.Fatal(msg)}
 views[0].Status="approximate"
 if !strings.Contains(calendarText(views),"do 6 s RL"){t.Fatal("missing approximate range")}
}

func TestCalendarDaylightForecast(t *testing.T) {
 v:=calendar.View{Domain:"ishtar",Status:"approximate",Daylight:"day",DaylightSource:"forecast"}
 msg:=calendarText([]calendar.View{v})
 if strings.Contains(msg,"Dzień")||!strings.Contains(msg,"**jasno** (prognoza)"){t.Fatal(msg)}
}
