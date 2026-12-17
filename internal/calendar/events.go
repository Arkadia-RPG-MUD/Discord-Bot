package calendar
import("fmt";"sort";"time")
// Calendar facts and event windows independently implemented from the
// documented behavior of the supplied Isithunzi calendars and ArkadiaWiki.
type occurrence struct { name string; day,hour int; span int64 }
func (s *Service) night(d string,day int,name string) occurrence {
 _,dark:=s.hours(d,day);light,_:=s.hours(d,int(mod(int64(day),yearSeconds(d)/daySeconds))+1)
 return occurrence{name,day,dark,int64(24-dark+light)*hourSeconds}
}
const forecastName = "Geheimnisnacht (prognoza)"

func (s *Service) annualOccurrences(d string) []occurrence{
 var defs []occurrence
 for _,h:=range holidays(d){
  hour:=0
  if d=="ishtar"{_,dark:=s.hours(d,h.Day);hour=dark-1}
  defs=append(defs,occurrence{h.Name,h.Day,hour,int64(h.Days)*daySeconds})
 }
 if d=="ishtar" {
  for i:=0;i<8;i++{defs=append(defs,occurrence{"Festyn w Eysenlaan",i*45+6,0,3*daySeconds})}
  for _,day:=range []int{1,25,49,73,97,121,145,169,193,217,241,267,289,313,337}{defs=append(defs,occurrence{"Pelnia ksiezyca",day,0,2*daySeconds})}
 }else{
  defs=append(defs,s.night(d,1,"Hexennacht"))
  for _,h:=range []holiday{{"Pierwszy dzien wiosny",18,1},{"Pierwszy dzien lata",118,1},{"Pierwszy dzien jesieni",218,1},{"Pierwszy dzien zimy",319,1}}{defs=append(defs,occurrence{h.Name,h.Day,0,daySeconds})}
  // Mannslieb: astronomical phase at 21:00 IG. First moonless night starts
  // when darkness falls on the next date and lasts until daylight.
  for _,x:=range []struct{m string;n int}{{"Nachexen",13},{"Jahrdrung",6},{"Jahrdrung",31},{"Pflugzeit",22},{"Sigmarzeit",14},{"Sommerzeit",6},{"Sommerzeit",31},{"Vorgeheim",22},{"Nachgeheim",13},{"Erntezeit",6},{"Erntezeit",31},{"Brauzeit",22},{"Kaldezeit",14},{"Ulriczeit",6},{"Ulriczeit",31},{"Vorhexen",22}}{
   day,_:=dayOf(d,x.m,x.n);defs=append(defs,occurrence{"Now Mannslieb",day,21,0},s.night(d,day+1,"Noc bezksiezycowa"))
  }
  for _,x:=range []struct{m string;n int}{{"Nachexen",25},{"Jahrdrung",18},{"Pflugzeit",9},{"Sigmarzeit",2},{"Sigmarzeit",26},{"Sommerzeit",18},{"Vorgeheim",9},{"Nachgeheim",1},{"Nachgeheim",26},{"Erntezeit",18},{"Brauzeit",9},{"Kaldezeit",1},{"Kaldezeit",26},{"Ulriczeit",18},{"Vorhexen",9}}{
   day,_:=dayOf(d,x.m,x.n);defs=append(defs,occurrence{"Pelnia Mannslieb",day,21,0})
  }
 }
 return defs
}

func (s *Service) events(d string,phase,now int64) []Event{
 out:=s.allEvents(d,phase,now)
 if len(out)>8{out=out[:8]}
 return out
}

// Keep the full set for reminder planning, independent of the short agenda.
func (s *Service) allEvents(d string,phase,now int64) []Event{
 cycle:=yearSeconds(d)
 defs:=s.annualOccurrences(d)
 out:=make([]Event,0,len(defs)+1)
 add:=func(o occurrence,start int64){
  t:=now+start;date:=dateLabel(d,o.day);if o.hour>0{date+=fmt.Sprintf(" %02d:00",o.hour)}
  active:=start<=0&&start+o.span>0
  left:=remaining(start);if active{left="trwa"}
  out=append(out,Event{o.name,date,t,t+o.span,time.Unix(t,0).In(s.zone).Format("02.01 15:04"),left,active})
 }
 for _,o:=range defs {
  p:=int64(o.day-1)*daySeconds+int64(o.hour)*hourSeconds
  diff:=mod(p-phase,cycle)
  if o.span>0&&diff>cycle-o.span{diff-=cycle}
  add(o,diff)
 }
 if d=="imperium"{
  // Geheimnisnacht is a forecast, not an ordinary intercalary date.
  // Game community observations indicate a real-world evening window.
  // Select candidate nights in Warsaw time independently of APP_TZ.
  warsaw,err:=time.LoadLocation("Europe/Warsaw");if err==nil{
   type option struct{o occurrence;start int64;distance int}
   var candidates []option
   for _,x:=range []struct{m string;n int}{{"Nachgeheim",1},{"Nachgeheim",26},{"Erntezeit",18},{"Brauzeit",9},{"Kaldezeit",1}}{
    day,_:=dayOf(d,x.m,x.n);o:=s.night(d,day+1,forecastName)
    diff:=mod(int64(o.day-1)*daySeconds+int64(o.hour)*hourSeconds-phase,cycle)
    if diff>cycle-o.span{diff-=cycle}
    for y:=0;y<4;y++{start:=diff+int64(y)*cycle;t:=time.Unix(now+start,0).In(warsaw);m:=t.Hour()*60+t.Minute();if m>=1200&&m<=1320{distance:=m-1285;if distance<0{distance=-distance};candidates=append(candidates,option{o,start,distance})}}
   }
   if len(candidates)>0{
    sort.Slice(candidates,func(i,j int)bool{return candidates[i].start<candidates[j].start})
    best:=candidates[0];for _,x:=range candidates[1:]{if x.start>candidates[0].start+10800{break};if x.distance<best.distance{best=x}}
    add(best.o,best.start)
   }
  }
 }
 sort.SliceStable(out,func(i,j int)bool{return out[i].Start<out[j].Start})
 return out
}
