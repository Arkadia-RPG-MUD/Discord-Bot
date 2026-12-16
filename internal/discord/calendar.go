package discord

import (
 "arkadia-bot/internal/calendar"
 "fmt"
 "strings"
 "unicode/utf8"
)

// Discord formats timestamps in the viewer's time zone. Keep the two solar
// forecasts even with many holidays, and leave room below the 2000-char limit.
func calendarText(views []calendar.View)string {
 var b strings.Builder
 b.WriteString("**Kalendarz Arkadii**\n")
 if len(views)==0{return b.String()}
 budget:=(1900-utf8.RuneCountInString(b.String()))/len(views)
 for _,v:=range views{
  var section strings.Builder
  title:="Ishtar";if v.Domain=="imperium"{title="Imperium"}
  fmt.Fprintf(&section,"\n**%s · %s**",title,calendar.StatusLabel(v.Status))
  if v.Checked>0{fmt.Fprintf(&section," · pomiar <t:%d:R>",v.Checked)}
  if v.Status=="approximate"&&v.Uncertainty>0{fmt.Fprintf(&section," · do %d s RL",v.Uncertainty)}
  if v.Season!=""{fmt.Fprintf(&section," · %s",v.Season)}
  if v.Daylight=="day"||v.Daylight=="night"{
   light:="ciemno";if v.Daylight=="day"{light="jasno"}
   source:="prognoza";if v.DaylightSource=="gmcp"{source="GMCP"}
   if v.Part!=""{fmt.Fprintf(&section," · %s",v.Part)}
   fmt.Fprintf(&section," · **%s** (%s)",light,source)
  }else{section.WriteString(" · Brak danych o jasności")}
  section.WriteString("\n")
  if v.Solar!=nil {
   for _,x:=range []struct{name string; event calendar.SolarEvent}{{"Jasno od",v.Solar.Light},{"Ciemno od",v.Solar.Dark},{"Wschód",v.Solar.Dawn},{"Zmierzch",v.Solar.Dusk}}{
    fmt.Fprintf(&section,"- %s %s IG · <t:%d:T> · <t:%d:R>\n",x.name,x.event.Hour,x.event.At,x.event.At)
   }
  }else{section.WriteString("Wschód / zmierzch: brak synchronizacji.\n")}
  if v.Note!=""{section.WriteString(v.Note+"\n")}
  events:=v.Events;if len(views)>1&&len(events)>6{events=events[:6]}
  for _,e:=range events{
   var line string
   if e.Active{line=fmt.Sprintf("- **%s** (%s) · trwa do <t:%d:t>\n",e.Name,e.Date,e.End)
   }else{line=fmt.Sprintf("- %s (%s) · <t:%d:f> · <t:%d:R>\n",e.Name,e.Date,e.Start,e.Start)}
   if utf8.RuneCountInString(section.String())+utf8.RuneCountInString(line)>budget{break}
   section.WriteString(line)
  }
  b.WriteString(section.String())
 }
 return b.String()
}
