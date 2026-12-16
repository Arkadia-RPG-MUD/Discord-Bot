package calendar
import("fmt";"regexp";"strings";"strconv")
var polish=strings.NewReplacer("ą","a","ć","c","ę","e","ł","l","ń","n","ó","o","ś","s","ź","z","ż","z")
var hourPattern=regexp.MustCompile(`^jest w przyblizeniu ([a-z]+)([^,]*),`)
var datePattern=regexp.MustCompile(`([a-z0-9]+)( +([a-z]+))? +dzien +(pory|miesiaca) +([a-z]+)`)
var feastPattern=regexp.MustCompile(`\b(dzien|noc) +([a-z]+(?: +[a-z]+)*)[,.]? +wedlug`)
var ordinalStems=[]struct{stem string;n int}{
 {"czterdziest",40},{"trzydziest",30},{"dwudziest",20},{"dziewietnast",19},{"osiemnast",18},{"siedemnast",17},{"szesnast",16},{"pietnast",15},{"czternast",14},{"trzynast",13},{"dwunast",12},{"jedenast",11},{"dziesiat",10},{"dziewiat",9},{"osm",8},{"siodm",7},{"szost",6},{"piat",5},{"czwart",4},{"trzec",3},{"drug",2},{"pierwsz",1},
}
func ordinal(s string) int {if n,e:=strconv.Atoi(s);e==nil{return n};for _,x:=range ordinalStems{if strings.HasPrefix(s,x.stem){return x.n}};return -1}
func parseDate(d,line string)(int,int,error){
 fail:=func()(int,int,error){return 0,0,fmt.Errorf("Nie rozpoznano jednoznacznej daty z komendy czas; kotwica bez zmian.")}
 if len(line)>512||len(line)<20{return fail()}
 l:=polish.Replace(strings.ToLower(strings.TrimSpace(line)))
 marker:="rachuby czasu starszego ludu";if d=="imperium"{marker="kalendarza imperialnego"};if !strings.Contains(l,marker){return fail()}
 m:=hourPattern.FindStringSubmatch(l);if m==nil{return fail()}
 h:=ordinal(m[1])
 switch m[1]{case "polnoc":h=0;case "poludnie":h=12}
 if h<0||h>12{return fail()}
 if h>0&&h<12{
  seg:=m[2]
  switch {case strings.Contains(seg,"po poludniu")||strings.Contains(seg,"w poludniu")||strings.Contains(seg,"wieczorem")||strings.Contains(seg,"nocy")&&h>=6:h+=12
  case strings.TrimSpace(seg)==""||strings.Contains(seg,"ranem")||strings.Contains(seg,"rano")||strings.Contains(seg,"nocy")||strings.Contains(seg,"dzien")||strings.Contains(seg,"przed poludniem"):
  default:return fail()}
 }else if h==12&&strings.Contains(m[2],"nocy"){h=0}
 if a:=datePattern.FindStringSubmatch(l);a!=nil{
  day:=ordinal(a[1]);if a[3]!=""{unit:=ordinal(a[3]);if day==20||day==30||day==40{if unit<1||unit>9{return fail()};day+=unit}else if day<0{day=unit}else{return fail()}}
  if d=="ishtar"&&a[4]!="pory"||d=="imperium"&&a[4]!="miesiaca"{return fail()}
  name:=canonical(a[5]);if n,ok:=dayOf(d,name,day);ok{return n,h,nil};return fail()
 }
 // The holiday name identifies a celebration, not necessarily its calendar date.
 // Ishtar celebrations begin on the last evening of the preceding savoed;
 // their named day is the first day of the following savoed (including year wrap).
 // Match the explicit feast clause, not a name anywhere in the response.
 if a:=feastPattern.FindStringSubmatch(l);a!=nil{
  name:=canonical(a[2]);night:=a[1]=="noc"
  if d=="ishtar"{
   for _,event:=range holidays(d){
    if !strings.EqualFold(name,event.Name){continue}
    next:=int(mod(int64(event.Day),yearSeconds(d)/daySeconds))+1
    if !night || h<12{return next,h,nil}
    if h>=16{return event.Day,h,nil}
    return 0,h,&holidayAmbiguity{a[2],h}
   }
  }else if d=="imperium"{
   for _,p:=range calendars[d]{
    if p.Days==1&&strings.EqualFold(name,p.Name){
     if night{return 0,h,&holidayAmbiguity{a[2],h}}
     n,_:=dayOf(d,name,1);return n,h,nil
    }
   }
   // Variable or unverified feast wording: the hour is usable, but a
   // calendar date must not be manufactured from the event forecast.
   for _,event:=range holidays(d){
    if !strings.EqualFold(name,event.Name){continue}
    if !night&&event.Days==1{return event.Day,h,nil}
    return 0,h,&holidayAmbiguity{a[2],h}
   }
   switch name{case "geheimnisnacht","hexennacht":return 0,h,&holidayAmbiguity{a[2],h}}
  }
 }
 return fail()
}
// A recognized feast with a reliable hour but no authoritative calendar date.
type holidayAmbiguity struct { Name string; Hour int }
func(e *holidayAmbiguity) Error() string {return fmt.Sprintf("Niejednoznaczna data swiateczna: %s (%02d:xx IG).",e.Name,e.Hour)}

func canonical(s string)string{aliases:=map[string]string{"nachhexen":"nachexen","sigmarszeit":"sigmarzeit","kaltezeit":"kaldezeit","ulrichszeit":"ulriczeit","sonnenstill":"sonnstill","sonnenstil":"sonnstill","sonnenstille":"sonnstill","mondstill":"mondstille","mitterherbst":"mittherbst","hexensnacht":"hexenstag","hexentag":"hexenstag"};if a:=aliases[s];a!=""{return a};return s}
