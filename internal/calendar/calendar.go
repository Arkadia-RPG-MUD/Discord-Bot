// Package calendar maintains independent, server-authoritative game clocks.
// Time is represented as real seconds within a game-year cycle (2 RL s = 1 IG min).
package calendar

import (
 "context"
 "encoding/json"
 "fmt"
 "log"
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

type period struct {
 Name string `json:"name"`
 Days int `json:"days"`
 Dawn int `json:"dawn"`
 Dusk int `json:"dusk"`
}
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
 EdgeAt int64 `json:"gmcp_at,omitempty"`
 EdgeKind string `json:"gmcp_kind,omitempty"`
 Source string `json:"source,omitempty"`
 Diagnostic string `json:"diagnostic,omitempty"`
}
// Legacy interval intersections with small radius are NOT a measured lock.
func (a Anchor) hasLock() bool {return a.EdgeAt>0&&a.Source=="gmcp"&&(a.EdgeKind=="dawn"||a.EdgeKind=="dusk")}
func (a Anchor) phase(now,cycle int64) int64 {return mod(a.Phase+now-a.At,cycle)}
type candidate struct {Anchor; Actor string}
type transition struct {At int64; Kind string}
type Service struct {
 mu sync.Mutex
 path string
 zone *time.Location
 clocks map[string]Anchor
 stats map[string]SyncStats
 candidates map[string]candidate
 pending map[string]transition
 last map[string]time.Time
 now func() time.Time
}
func Open(path string, zone *time.Location) (*Service,error) {
 if zone==nil{zone=time.UTC}
 s:=&Service{path:path,zone:zone,clocks:map[string]Anchor{},stats:map[string]SyncStats{},candidates:map[string]candidate{},pending:map[string]transition{},last:map[string]time.Time{},now:time.Now}
 b,e:=os.ReadFile(path)
 if e==nil {if e=json.Unmarshal(b,&s.clocks);e!=nil{return nil,e};if s.clocks==nil{return nil,fmt.Errorf("invalid calendar state")}
  for d,a:=range s.clocks {c:=yearSeconds(d);if c==0||a.Phase<0||a.Phase>=c||a.Radius<0||a.Radius>90||a.At<=0||a.Checked<=0||a.DateChecked<=0||a.Checked<a.DateChecked||a.At>a.Checked||a.Conflict<0||a.EdgeAt<0||a.EdgeAt>a.Checked{return nil,fmt.Errorf("invalid calendar anchor: %s",d)}}
 } else if !os.IsNotExist(e){return nil,e}
 s.loadStats()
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
 NowMS int64 `json:"server_now_ms"`
 Phase int64 `json:"phase_seconds"`
 Cycle int64 `json:"year_seconds"`
 Periods []period `json:"periods"`
 Source string `json:"sync_source,omitempty"`
 EdgeAt int64 `json:"gmcp_at,omitempty"`
 EdgeKind string `json:"gmcp_kind,omitempty"`
 Solar *SolarView `json:"solar,omitempty"`
 Stats SyncStats `json:"stats"`
 Events []Event `json:"events"`
 Note string `json:"note,omitempty"`
}
func remaining(sec int64) string {if sec<=0{return "teraz"};m:=(sec+59)/60;if m>=1440{return fmt.Sprintf("%dd %dh %02dm",m/1440,m%1440/60,m%60)};return fmt.Sprintf("%dh %02dm",m/60,m%60)}
func (s *Service) view(d string, now int64) View {
 v:=View{Domain:d,Status:"waiting",Now:now,NowMS:now*1000,Cycle:yearSeconds(d),Periods:calendars[d],Stats:s.stats[d],Events:[]Event{}}
 a,ok:=s.clocks[d];if !ok{v.Note="Brak kotwicy. W grze wpisz czas.";return v}
 cycle:=yearSeconds(d)
 phase:=a.phase(now,cycle)
 v.Phase=phase;v.Source=a.Source;v.EdgeAt=a.EdgeAt;v.EdgeKind=a.EdgeKind
 day:=int(phase/daySeconds)+1; minute:=(phase%daySeconds)/2
 v.Date=dateLabel(d,day);v.Hour=fmt.Sprintf("%02d:%02d",minute/60,minute%60)
 v.Checked=a.Checked;v.DateChecked=a.DateChecked;v.Uncertainty=max(1,a.Radius)
 v.Status="approximate"
 if a.hasLock()&&now>=a.EdgeAt&&now-a.EdgeAt<=staleAfter{v.Status="locked";v.Uncertainty=0}
 if a.hasLock()&&now-a.EdgeAt>staleAfter{v.Uncertainty=0;v.Note="Brak swiezego przejscia GMCP. Oczekiwanie na wschod lub zachod."}
 if a.Diagnostic!=""{v.Note=a.Diagnostic}
 if a.Conflict!=0&&a.Conflict>=a.Checked {v.Status="conflict";v.Uncertainty=a.Radius;v.Note="Rozbieznosc obserwacji. Oczekiwanie na potwierdzenie czasu."}
 if now-a.Checked>staleAfter||(a.EdgeAt==0&&now-a.DateChecked>dateStaleAfter)||now<a.Checked {v.Status="stale";v.Uncertainty=a.Radius;v.Note="Prognoza z nieaktualnej kotwicy. Potrzebna nowa obserwacja daty."}
 v.Solar=s.solar(d,phase,now)
 v.Events=s.events(d,phase,now)
 return v
}
// Both the game phase and wall-clock sample describe the same server instant.
func(s *Service) viewAt(d string, now time.Time) View {
 v:=s.view(d,now.Unix());v.NowMS=now.UnixMilli();return v
}
func(s *Service) Views() []View {s.mu.Lock();defer s.mu.Unlock();n:=s.now();return []View{s.viewAt("ishtar",n),s.viewAt("imperium",n)}}
func(s *Service) Execute(_ context.Context,r core.Request)(any,error){
 d:=strings.ToLower(strings.TrimSpace(r.Params["domain"]))
 switch r.Command {
 case "list","status","stats":
  if d==""||d=="all"{return s.Views(),nil}
  if yearSeconds(d)==0{return nil,fmt.Errorf("Nieznana domena. Wybierz ishtar albo imperium.")}
  s.mu.Lock();defer s.mu.Unlock();return s.viewAt(d,s.now()),nil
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
 merged:=Anchor{Phase:mod((lo+hi)/2,cycle),At:now,Radius:(hi-lo+1)/2,Checked:now,DateChecked:max(a.DateChecked,b.DateChecked),Source:"czas"}
 if a.EdgeAt>b.EdgeAt {merged.EdgeAt=a.EdgeAt;merged.EdgeKind=a.EdgeKind;merged.Diagnostic=a.Diagnostic}else if b.EdgeAt>0{merged.EdgeAt=b.EdgeAt;merged.EdgeKind=b.EdgeKind;merged.Diagnostic=b.Diagnostic}
 return merged,true
}
// A GMCP edge is an observed full hour, not a coarse "czas" measurement.
// Use the seasonal table to disambiguate an approximate first clock.
// After a precise edge, the next boundary is the full hour closest to the
// extrapolated clock. A table mismatch is diagnostic, as in the time bar;
// it must not override a measured transition or reject clock correction.
func edgePhase(d,kind string,predicted,radius int64,precise bool)(int64,string) {
 cycle:=yearSeconds(d)
 nearest,dist:=int64(0),cycle
 for i:=-1;i<=1;i++ {
  day:=mod(predicted/daySeconds+int64(i),cycle/daySeconds)
  per,_:=locate(d,int(day)+1)
  h:=per.Dawn;if kind=="dusk"{h=per.Dusk}
  phase:=day*daySeconds+int64(h)*hourSeconds
  if diff:=abs(delta(phase,predicted,cycle));diff<dist{nearest,dist=phase,diff}
 }
 phase:=mod(((predicted+hourSeconds/2)/hourSeconds)*hourSeconds,cycle)
 if !precise&&dist<=max(hourSeconds,radius+10){return nearest,""}
 if phase==nearest{return phase,""}
 return phase,"Godzina przejscia GMCP rozni sie od tabeli sezonowej; wykorzystano pelna godzine zegara."
}

// A pending sunrise/sunset received before a first date (or after a long gap)
// may establish a precise anchor once a compatible "czas" response arrives.
func pendingAnchor(d string, edge transition, day,h int, sec,now int64)(Anchor,bool){
 elapsed:=sec-edge.At
 if edge.At==0||elapsed<0||elapsed>hourSeconds{return Anchor{},false}
 cycle:=yearSeconds(d)
 reported:=int64(day-1)*daySeconds+int64(h)*hourSeconds
 for i:=-1;i<=1;i++{
  n:=mod(int64(day-1+i),cycle/daySeconds)
  p,_:=locate(d,int(n)+1);eh:=p.Dawn;if edge.Kind=="dusk"{eh=p.Dusk}
  edgePhase:=n*daySeconds+int64(eh)*hourSeconds
  difference:=delta(edgePhase+elapsed,reported,cycle)
  if difference>=-2&&difference<hourSeconds+2 {
   return Anchor{Phase:edgePhase,At:edge.At,Radius:2,Checked:now,DateChecked:now,EdgeAt:edge.At,EdgeKind:edge.Kind,Source:"gmcp"},true
  }
 }
 return Anchor{},false
}

type Result struct {Message string `json:"message"`; Accepted bool `json:"accepted"`; View View `json:"view"`}
func(s *Service) observe(d,actor string,p map[string]string)(out any, err error){
 cycle:=yearSeconds(d);if cycle==0{return nil,fmt.Errorf("Nieznana domena.")}
 s.mu.Lock();defer s.mu.Unlock()
 now:=s.now();n:=now.Unix()
 // An edge and a date can legitimately arrive in the same second.
 kind:=p["kind"];if kind!="date"&&kind!="dawn"&&kind!="dusk"{return nil,fmt.Errorf("Nieznany rodzaj obserwacji.")}
 if len(s.last)>10000{for k,t:=range s.last{if now.Sub(t)>time.Minute{delete(s.last,k)}};if len(s.last)>10000{return nil,fmt.Errorf("Limit obserwacji. Sprobuj ponownie pozniej.")}}
 key:=actor+"/"+d+"/"+kind
 if t,ok:=s.last[key];ok&&now.Sub(t)<time.Second{return nil,fmt.Errorf("Za szybka kolejna obserwacja.")}
 s.last[key]=now
 st:=s.stats[d]
 if st.Since==0{st.Since=n}
 st.LastObservation=n;st.Observations++
 if kind=="date"{st.Dates++}else{st.GMCP++}
 outcome:="rejected"
 // Persist only small aggregates; failure to save telemetry cannot block clock sync.
 defer func(){
  switch outcome {
  case "accepted":st.Accepted++
  case "duplicate":st.Duplicates++
  case "pending":st.Pending++
  case "conflict":st.Rejected++;st.Conflicts++
  default:st.Rejected++
  }
  s.stats[d]=st
  if e:=accounts.AtomicJSON(s.path+".stats.json",s.stats);e!=nil{log.Printf("calendar stats: %v",e)}
  if r,ok:=out.(Result);ok{r.View.Stats=st;out=r}
 }()
 sec,e:=strconv.ParseInt(p["observed_at"],10,64);if e!=nil{return nil,fmt.Errorf("Brak czasu obserwacji.")}
 if sec<n-15||sec>n+3{return nil,fmt.Errorf("Obserwacja opozniona lub zegar klienta rozni sie od serwera (ponad 15 s).")}
 sec=min(sec,n)
 a,exists:=s.clocks[d]
 result:=func(msg string,accepted bool) (any,error){
  if accepted&&outcome=="rejected"{outcome="accepted"}
  return Result{msg,accepted,s.viewAt(d,now)},nil
 }
 var b Anchor
 if kind!="date" {
  // GMCP is the correction signal. No intersection with the old interval:
  // a drifted clock must be allowed to move to the observed boundary.
  if exists&&a.EdgeAt>0 {
   if sec<=a.EdgeAt||(kind==a.EdgeKind&&sec-a.EdgeAt<=30){outcome="duplicate";return result("GMCP: przejscie juz zapisane.",true)}
   if sec-a.EdgeAt<2*hourSeconds||(kind==a.EdgeKind&&sec-a.EdgeAt<daySeconds-2*hourSeconds){return result("GMCP: zbyt szybka kolejna zmiana dnia/nocy; pominieto.",false)}
  }
  if !exists||n-a.Checked>dateStaleAfter {
   old:=s.pending[d];if old.At==0||sec-old.At>30||old.Kind!=kind{s.pending[d]=transition{sec,kind}}
   outcome="pending";return result("GMCP: zapisano przejscie. Wpisz czas w ciagu 2 minut RL, aby ustalic date.",false)
  }
  phase,diagnostic:=edgePhase(d,kind,a.phase(sec,cycle),a.Radius,a.hasLock())
  b=Anchor{Phase:phase,At:sec,Radius:2,Checked:n,DateChecked:a.DateChecked,EdgeAt:sec,EdgeKind:kind,Source:"gmcp",Diagnostic:diagnostic}
  if err:=s.write(d,b);err!=nil{return nil,err}
  st.recordLock(b,a,exists,cycle)
  delete(s.candidates,d);delete(s.pending,d)
  msg:="GMCP: dokladna kotwica pelnej godziny zapisana."
  if diagnostic!=""{msg+=" "+diagnostic}
  return result(msg,true)
 }
 day,h,err:=parseDate(d,p["line"]);if err!=nil{return nil,err}
 if edge,ok:=s.pending[d];ok {
  if precise,ok:=pendingAnchor(d,edge,day,h,sec,n);ok {
   if err:=s.write(d,precise);err!=nil{return nil,err}
   st.recordLock(precise,a,exists,cycle)
   delete(s.pending,d);delete(s.candidates,d)
   return result("Czas + GMCP: dokladna kotwica zapisana.",true)
  }
  if sec-edge.At>hourSeconds{delete(s.pending,d)}
 }
 // The actual minute is not known. Use the full hour interval around
 // the client observation timestamp, rather than adding HTTP round-trip delay.
 b=Anchor{Phase:mod(int64(day-1)*daySeconds+int64(h)*hourSeconds+59,cycle),At:sec,Radius:62,Checked:n,DateChecked:n,Source:"czas"}
 if !exists||n-a.Checked>dateStaleAfter {
  if err:=s.write(d,b);err!=nil{return nil,err}
  delete(s.candidates,d);delete(s.pending,d)
  return result("Nowa przyblizona kotwica daty zapisana. Oczekiwanie na GMCP.",true)
 }
 // A matching approximate date validates the calendar without moving an
 // already precise edge anchor. In particular it must not reset the minutes.
 if a.hasLock()&&abs(delta(b.phase(n,cycle),a.phase(n,cycle),cycle))<=a.Radius+b.Radius {
  a.Checked=n;a.DateChecked=n;a.Conflict=0
  if err:=s.write(d,a);err!=nil{return nil,err}
  delete(s.candidates,d);return result("Data potwierdzona; zachowano dokladna kotwice.",true)
 }
 if merged,ok:=intersect(a,b,n,cycle);ok {
  if err:=s.write(d,merged);err!=nil{return nil,err}
  delete(s.candidates,d);return result("Obserwacja zgodna z zegarem.",true)
 }
 // A contradictory DATE must be corroborated by a different account.
 c,ok:=s.candidates[d]
 if ok&&n-c.Checked<=600&&c.Actor!=actor {
  if merged,ok:=intersect(c.Anchor,b,n,cycle);ok {if err:=s.write(d,merged);err!=nil{return nil,err};delete(s.candidates,d);return result("Rozbieznosc potwierdzona; nowa kotwica.",true)}
 }
 if !ok||n-c.Checked>600||c.Actor==actor{s.candidates[d]=candidate{b,actor}}
 a.Conflict=n;if err:=s.write(d,a);err!=nil{return nil,err}
 outcome="conflict"
 return result("Rozbieznosc: zachowano poprzednia kotwice, potrzebne niezalezne potwierdzenie.",false)
}
