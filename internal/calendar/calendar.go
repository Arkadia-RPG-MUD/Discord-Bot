// Package calendar maintains independent, server-authoritative game clocks.
// Time is represented as real seconds within a game-year cycle (2 RL s = 1 IG min).
package calendar

import (
 "context"
 "encoding/json"
 "fmt"
 "os"
 "strconv"
 "strings"
 "sync"
 "time"

 "arkadia-bot/internal/accounts"
 "arkadia-bot/internal/core"
)

const daySeconds int64 = 2880
const hourSeconds int64 = 120
const staleAfter int64 = 6*3600
const dateStaleAfter int64 = 24*3600

type period struct { Name string; Days, Dawn, Dusk int }
var calendars = map[string][]period{
 "ishtar": {{"Saovine",45,6,17},{"Yule",45,8,16},{"Imbaelk",45,7,18},{"Birke",45,6,19},{"Blathe",45,5,21},{"Feainn",45,4,20},{"Lammas",45,5,20},{"Velen",45,7,18}},
 "imperium": {{"Hexenstag",1,8,17},{"Nachexen",32,8,17},{"Jahrdrung",33,7,18},{"Mitterfruhl",1,7,18},{"Pflugzeit",33,6,19},{"Sigmarzeit",33,5,20},{"Sommerzeit",33,5,21},{"Sonnstill",1,5,22},{"Vorgeheim",33,4,22},{"Nachgeheim",33,5,21},{"Erntezeit",33,5,20},{"Mittherbst",1,5,20},{"Brauzeit",33,6,19},{"Kaldezeit",33,6,18},{"Ulriczeit",33,7,17},{"Mondstille",1,8,16},{"Vorhexen",33,8,16}},
}
func yearSeconds(d string) int64 { var n int64; for _,p:=range calendars[d] {n+=int64(p.Days)*daySeconds}; return n }
func mod(v,m int64) int64 {v%=m;if v<0 {v+=m};return v}
func delta(a,b,m int64) int64 {return mod(a-b+m/2,m)-m/2}
func abs(n int64) int64 {if n<0{return -n};return n}
func locate(d string, day int) (period,int) {for _,p:=range calendars[d]{if day<=p.Days{return p,day};day-=p.Days};return period{},0}
func dayOf(d,name string,day int) (int,bool) {offset:=0;for _,p:=range calendars[d]{if strings.EqualFold(name,p.Name){return offset+day,day>=1&&day<=p.Days};offset+=p.Days};return 0,false}
func dateLabel(d string, day int) string {p,n:=locate(d,day);if p.Days==1{return p.Name};return fmt.Sprintf("%d %s",n,p.Name)}
type holiday struct {Name string; Day, Days int}
func holidays(d string) []holiday {
 if d=="ishtar" {return []holiday{{"Midinvaerne",45,1},{"Imbaelk",90,1},{"Birke",135,1},{"Belleteyn",180,1},{"Midaete",225,1},{"Lammas",270,1},{"Velen",315,1},{"Saovine",360,1}}}
 return []holiday{{"Hexenstag",1,1},{"Blogoslawienstwo Nowego Roku",2,1},{"Mitterfruhl",67,1},{"Pierwszy Lyk",100,1},{"Sigmarfest",118,1},{"Sonnstill",167,1},{"Saga",200,1},{"Tydzien Ciast",234,8},{"Mittherbst",267,1},{"Drugie Warzenie",300,1},{"Mondstille",367,1},{"Koniec Beczki",400,1}}
}

type Anchor struct {
 Phase int64 `json:"phase"`
 At int64 `json:"at"`
 Radius int64 `json:"uncertainty_seconds"`
 Checked int64 `json:"checked_at"`
 DateChecked int64 `json:"date_checked_at"`
 Conflict int64 `json:"conflict_at,omitempty"`
}
func (a Anchor) phase(now,cycle int64) int64 {return mod(a.Phase+now-a.At,cycle)}
type candidate struct {Anchor; Actor string}
type Service struct {
 mu sync.Mutex
 path string
 zone *time.Location
 clocks map[string]Anchor
 candidates map[string]candidate
 last map[string]time.Time
 now func() time.Time
}
func Open(path string, zone *time.Location) (*Service,error) {
 if zone==nil{zone=time.UTC}
 s:=&Service{path:path,zone:zone,clocks:map[string]Anchor{},candidates:map[string]candidate{},last:map[string]time.Time{},now:time.Now}
 b,e:=os.ReadFile(path)
 if e==nil {if e=json.Unmarshal(b,&s.clocks);e!=nil{return nil,e};if s.clocks==nil{return nil,fmt.Errorf("invalid calendar state")}
  for d,a:=range s.clocks {c:=yearSeconds(d);if c==0||a.Phase<0||a.Phase>=c||a.Radius<0||a.Radius>90||a.At<=0||a.Checked<=0||a.DateChecked<=0||a.Checked<a.DateChecked||a.At>a.Checked||a.Conflict<0{return nil,fmt.Errorf("invalid calendar anchor: %s",d)}}
 } else if !os.IsNotExist(e){return nil,e}
 return s,nil
}
func (s *Service) Name() string{return "calendar"}
type Event struct {
 Name string `json:"name"`
 Date string `json:"date"`
 Start int64 `json:"start"`
 End int64 `json:"end"`
 Local string `json:"local"`
 Remaining string `json:"remaining"`
 Active bool `json:"active"`
}
type View struct {
 Domain string `json:"domain"`
 Status string `json:"status"`
 Date string `json:"date"`
 Hour string `json:"hour"`
 Checked int64 `json:"checked_at"`
 DateChecked int64 `json:"date_checked_at"`
 Uncertainty int64 `json:"uncertainty_seconds"`
 Now int64 `json:"server_now"`
 Events []Event `json:"events"`
 Note string `json:"note,omitempty"`
}
func remaining(sec int64) string {if sec<=0{return "teraz"};m:=(sec+59)/60;if m>=1440{return fmt.Sprintf("%dd %dh %02dm",m/1440,m%1440/60,m%60)};return fmt.Sprintf("%dh %02dm",m/60,m%60)}
func (s *Service) view(d string, now int64) View {
 v:=View{Domain:d,Status:"waiting",Now:now,Events:[]Event{}}
 a,ok:=s.clocks[d];if !ok{v.Note="Brak kotwicy. W grze wpisz czas.";return v}
 cycle:=yearSeconds(d)
 phase:=a.phase(now,cycle)
 day:=int(phase/daySeconds)+1; minute:=(phase%daySeconds)/2
 v.Date=dateLabel(d,day);v.Hour=fmt.Sprintf("%02d:%02d",minute/60,minute%60)
 v.Checked=a.Checked;v.DateChecked=a.DateChecked;v.Uncertainty=a.Radius
 v.Status="approximate"
 if a.Radius<=10{v.Status="locked"}
 if a.Conflict!=0&&a.Conflict>=a.Checked {v.Status="conflict";v.Note="Rozbieznosc obserwacji. Oczekiwanie na potwierdzenie czasu."}
 if now-a.Checked>staleAfter||now-a.DateChecked>dateStaleAfter||now<a.Checked {v.Status="stale";v.Note="Prognoza z nieaktualnej kotwicy. Potrzebna nowa obserwacja daty."}
 v.Events=s.events(d,phase,now)
 return v
}
func(s *Service) Views() []View {s.mu.Lock();defer s.mu.Unlock();n:=s.now().Unix();return []View{s.view("ishtar",n),s.view("imperium",n)}}
func(s *Service) Execute(_ context.Context,r core.Request)(any,error){
 d:=strings.ToLower(strings.TrimSpace(r.Params["domain"]))
 switch r.Command {
 case "list","status":
  if d==""||d=="all"{return s.Views(),nil}
  if yearSeconds(d)==0{return nil,fmt.Errorf("Nieznana domena. Wybierz ishtar albo imperium.")}
  s.mu.Lock();defer s.mu.Unlock();return s.view(d,s.now().Unix()),nil
 case "observe":
  // Only authenticated API clients may supply direct observations, never a Discord command.
  if !strings.HasPrefix(r.Actor,"api/")||len(r.Actor)<=4{return nil,fmt.Errorf("Obserwacje wymagaja autoryzacji Mudleta.")}
  return s.observe(d,r.Actor,r.Params)
 default:return nil,fmt.Errorf("Nieznana komenda kalendarza.")
 }
}
func(s *Service) write(d string,a Anchor) error {
 next:=make(map[string]Anchor,len(s.clocks)+1);for k,v:=range s.clocks{next[k]=v};next[d]=a
 if e:=accounts.AtomicJSON(s.path,next);e!=nil{return fmt.Errorf("Nie mozna zapisac kotwicy kalendarza")}
 s.clocks=next;return nil
}
// intersection narrows two independently observed intervals around the current prediction.
// The intervals are aligned across year rollover before intersecting.
func intersect(a,b Anchor,now,cycle int64)(Anchor,bool){
 p:=a.phase(now,cycle);q:=p+delta(b.phase(now,cycle),p,cycle)
 lo,hi:=max(p-a.Radius,q-b.Radius),min(p+a.Radius,q+b.Radius)
 if hi<lo{return Anchor{},false}
 return Anchor{Phase:mod((lo+hi)/2,cycle),At:now,Radius:(hi-lo+1)/2,Checked:now,DateChecked:max(a.DateChecked,b.DateChecked)},true
}
type Result struct {Message string `json:"message"`; Accepted bool `json:"accepted"`; View View `json:"view"`}
func(s *Service) observe(d,actor string,p map[string]string)(any,error){
 cycle:=yearSeconds(d);if cycle==0{return nil,fmt.Errorf("Nieznana domena.")}
 sec,e:=strconv.ParseInt(p["observed_at"],10,64);if e!=nil{return nil,fmt.Errorf("Brak czasu obserwacji.")}
 s.mu.Lock();defer s.mu.Unlock()
 now:=s.now();n:=now.Unix()
 if sec<n-15||sec>n+3{return nil,fmt.Errorf("Obserwacja opozniona lub zegar klienta rozni sie od serwera (ponad 15 s).")}
 if len(s.last)>10000{for k,t:=range s.last{if now.Sub(t)>time.Minute{delete(s.last,k)}};if len(s.last)>10000{return nil,fmt.Errorf("Limit obserwacji. Sprobuj ponownie pozniej.")}}
 key:=actor+"/"+d;if t,ok:=s.last[key];ok&&now.Sub(t)<time.Second{return nil,fmt.Errorf("Za szybka kolejna obserwacja.")}
 s.last[key]=now
 a,exists:=s.clocks[d]
 result:=func(msg string,accepted bool) (any,error){return Result{msg,accepted,s.view(d,n)},nil}
 var b Anchor
 switch p["kind"] {
 case "date":
  day,h,err:=parseDate(d,p["line"]);if err!=nil{return nil,err}
  // The actual minute is not known. Use the complete hour interval;
  // server receipt and bounded client timestamp uncertainty add a margin.
  b=Anchor{Phase:mod(int64(day-1)*daySeconds+int64(h)*hourSeconds+67,cycle),At:n,Radius:75,Checked:n,DateChecked:n}
 case "dawn","dusk":
  if !exists||n-a.DateChecked>dateStaleAfter{return result("Potrzebna swieza data z komendy czas.",false)}
  predicted:=a.phase(n,cycle)
  nearest:=int64(0);dist:=cycle
  // Only check the nearest plausible transition, including adjacent game days.
  for i:=-1;i<=1;i++{day:=mod(predicted/daySeconds+int64(i),cycle/daySeconds);per,_:=locate(d,int(day)+1);hour:=per.Dawn;if p["kind"]=="dusk"{hour=per.Dusk};candidate:=day*daySeconds+int64(hour)*hourSeconds+7
   diff:=abs(delta(candidate,predicted,cycle));if diff<dist{dist=diff;nearest=mod(candidate,cycle)}}
  // Do not infer the date from a daylight flag or jump to an unrelated day.
  b=Anchor{Phase:nearest,At:n,Radius:10,Checked:n,DateChecked:a.DateChecked}
  if dist>a.Radius+b.Radius {if a.Conflict==0||n-a.Conflict>30{a.Conflict=n;if err:=s.write(d,a);err!=nil{return nil,err}};return result("Zmiana dnia/nocy nie zgadza sie z zegarem; wpisz czas.",false)}
 default:return nil,fmt.Errorf("Nieznany rodzaj obserwacji.")
 }
 if !exists {if err:=s.write(d,b);err!=nil{return nil,err};return result("Pierwsza kotwica czasu zapisana.",true)}
 if merged,ok:=intersect(a,b,n,cycle);ok {
  if err:=s.write(d,merged);err!=nil{return nil,err}
  delete(s.candidates,d);return result("Obserwacja zgodna z zegarem.",true)
 }
 // A contradictory date must be corroborated by a different account. Never
 // silently let a stale or misread single client replace the common clock.
 if p["kind"]=="date" {
  c,ok:=s.candidates[d]
  if ok&&n-c.Checked<=600&&c.Actor!=actor {
   if merged,ok:=intersect(c.Anchor,b,n,cycle);ok {if err:=s.write(d,merged);err!=nil{return nil,err};delete(s.candidates,d);return result("Rozbieznosc potwierdzona; nowa kotwica.",true)}
  }
  if !ok||n-c.Checked>600||c.Actor==actor{s.candidates[d]=candidate{b,actor}}
 }
 a.Conflict=n;if err:=s.write(d,a);err!=nil{return nil,err}
 return result("Rozbieznosc: zachowano poprzednia kotwice, potrzebne niezalezne potwierdzenie.",false)
}
