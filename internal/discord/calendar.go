package discord
import("arkadia-bot/internal/calendar";"fmt";"strings")
// Relative timestamps are rendered by Discord in each viewer's time zone;
// the board doesn't have to edit every minute just to update countdowns.
func calendarText(views []calendar.View)string {
 var b strings.Builder
 b.WriteString("**Kalendarz Arkadii — nadchodzące święta**\n")
 for _,v:=range views{
  title:="Ishtar";if v.Domain=="imperium"{title="Imperium"}
  fmt.Fprintf(&b,"\n**%s · %s**",title,calendar.StatusLabel(v.Status))
  if v.Checked>0{fmt.Fprintf(&b," · pomiar <t:%d:R> · ±%d s RL",v.Checked,v.Uncertainty)}
  b.WriteString("\n")
  if v.Note!=""{b.WriteString(v.Note+"\n")}
  events:=v.Events;if len(views)>1&&len(events)>6{events=events[:6]}
  for _,e:=range events{
   if e.Active{fmt.Fprintf(&b,"- **%s** (%s) · trwa do <t:%d:t>\n",e.Name,e.Date,e.End)
   }else{fmt.Fprintf(&b,"- %s (%s) · <t:%d:f> · <t:%d:R>\n",e.Name,e.Date,e.Start,e.Start)}
  }
 }
 return b.String()
}
