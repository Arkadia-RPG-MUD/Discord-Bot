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
 DateAt int64 `json:"date_observed_at,omitempty"`
 HourAt int64 `json:"hour_observed_at,omitempty"`
 DateUncertain bool `json:"date_uncertain,omitempty"`
 LockSince int64 `json:"lock_since,omitempty"`
 // In hour-floor mode Phase is the lower bound and Radius is half the width.
 HourFloor bool `json:"hour_floor,omitempty"`
 ResetAt int64 `json:"recalibrated_at,omitempty"`
 PriorEdgeAt int64 `json:"invalidated_gmcp_at,omitempty"`
 PriorEdgeKind string `json:"invalidated_gmcp_kind,omitempty"`
 Conflict int64 `json:"conflict_at,omitempty"`
 EdgeAt int64 `json:"gmcp_at,omitempty"`
 EdgeKind string `json:"gmcp_kind,omitempty"`
 Source string `json:"source,omitempty"`
 Diagnostic string `json:"diagnostic,omitempty"`
}
// Legacy interval intersections with small radius are NOT a measured lock.
func (a Anchor) hasLock() bool {return !a.DateUncertain&&a.EdgeAt>0&&a.Source=="gmcp"&&(a.EdgeKind=="dawn"||a.EdgeKind=="dusk")}
func (a Anchor) phase(now,cycle int64) int64 {return mod(a.Phase+now-a.At,cycle)}
type transition struct {At int64; Kind string}
// This short-lived observation is intentionally independent of the clock.
type skySample struct {At int64; Daylight string; Edge bool}
const skyTTL int64 = 180
func(s *Service) recordSky(d,daylight string,at int64,edge bool){
 old:=s.sky[d]
 if at>old.At||(at==old.At&&(edge||!old.Edge)){s.sky[d]=skySample{at,daylight,edge}}
}
type Service struct {
 mu sync.Mutex
 path string
 zone *time.Location
 clocks map[string]Anchor
 world worldState
 worldClaimUntil int64
 holidayRules holidayRules
 delivery holidayDelivery
 stats map[string]SyncStats
 table schedule
 sky map[string]skySample
 pending map[string]transition
 last map[string]time.Time
 now func() time.Time
}
func Open(path string, zone *time.Location) (*Service,error) {
 if zone==nil{zone=time.UTC}
 s:=&Service{path:path,zone:zone,clocks:map[string]Anchor{},stats:map[string]SyncStats{},sky:map[string]skySample{},pending:map[string]transition{},last:map[string]time.Time{},now:time.Now}
 b,e:=os.ReadFile(path)
 if e==nil {if e=json.Unmarshal(b,&s.clocks);e!=nil{return nil,e};if s.clocks==nil{return nil,fmt.Errorf("invalid calendar state")}
  for d,a:=range s.clocks {c:=yearSeconds(d);if c==0||a.Phase<0||a.Phase>=c||a.Radius<0||a.Radius>90||a.At<=0||a.Checked<=0||a.DateChecked<=0||a.Checked<a.DateChecked||a.DateAt<0||a.DateAt>a.DateChecked||a.HourAt<0||a.HourAt>a.Checked||a.LockSince<0||a.LockSince>a.EdgeAt||a.ResetAt<0||a.ResetAt>a.Checked||a.PriorEdgeAt<0||a.PriorEdgeAt>a.Checked||a.At>a.Checked||a.Conflict<0||a.EdgeAt<0||a.EdgeAt>a.Checked{return nil,fmt.Errorf("invalid calendar anchor: %s",d)}}
 } else if !os.IsNotExist(e){return nil,e}
 if err:=s.loadSchedule();err!=nil{return nil,err}
 if err:=s.loadWorld();err!=nil{return nil,err}
 if err:=s.loadHolidayRules();err!=nil{return nil,err}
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
 World *WorldView `json:"world,omitempty"`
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
 Daylight string `json:"daylight,omitempty"`
 DaylightSource string `json:"daylight_source,omitempty"`
 DaylightAt int64 `json:"daylight_at,omitempty"`
 Schedule [][2]int `json:"schedule,omitempty"`
 Seasons map[int]string `json:"seasons,omitempty"`
 Season string `json:"season,omitempty"`
 Part string `json:"part,omitempty"`
 Solar *SolarView `json:"solar,omitempty"`
 Stats SyncStats `json:"stats"`
 LockUptime int64 `json:"lock_uptime_seconds"`
 DateUncertain bool `json:"date_uncertain,omitempty"`
 Events []Event `json:"events"`
 Note string `json:"note,omitempty"`
}
func remaining(sec int64) string {if sec<=0{return "teraz"};m:=(sec+59)/60;if m>=1440{return fmt.Sprintf("%dd %dh %02dm",m/1440,m%1440/60,m%60)};return fmt.Sprintf("%dh %02dm",m/60,m%60)}
// Clock-only view avoids calculating holidays and a full year of solar
// schedules on every request for the public header.
func (s *Service) clockView(d string, now int64) View {
 v:=View{Domain:d,Status:"waiting",Now:now,NowMS:now*1000,Cycle:yearSeconds(d),Periods:calendars[d],Stats:s.stats[d],Events:[]Event{}}
 if sky:=s.sky[d];sky.At>0&&now>=sky.At&&now-sky.At<=skyTTL{v.Daylight=sky.Daylight;v.DaylightSource="gmcp";v.DaylightAt=sky.At}
 a,ok:=s.clocks[d];if !ok{v.Note="Brak kotwicy. W grze wpisz czas.";return v}
 cycle:=yearSeconds(d)
 phase:=a.phase(now,cycle)
 v.Phase=phase;v.Source=a.Source;v.EdgeAt=a.EdgeAt;v.EdgeKind=a.EdgeKind;v.DateUncertain=a.DateUncertain
 if a.hasLock(){since:=a.LockSince;if since<=0||since>a.EdgeAt{since=a.EdgeAt};v.LockUptime=max(0,now-since)}
 day:=int(phase/daySeconds)+1; minute:=(phase%daySeconds)/2
 v.Date=dateLabel(d,day);v.Hour=fmt.Sprintf("%02d:%02d",minute/60,minute%60)
 v.Checked=a.Checked;v.DateChecked=a.DateChecked;v.Uncertainty=max(1,a.Radius)
 v.Status="approximate"
 if a.HourFloor{v.Uncertainty=min(hourSeconds,max(1,2*a.Radius))}
 if a.hasLock()&&now>=a.EdgeAt&&now-a.EdgeAt<=staleAfter{v.Status="locked";v.Uncertainty=0}
 if a.Diagnostic!=""{v.Note=a.Diagnostic}
 if a.hasLock()&&now-a.EdgeAt>staleAfter{v.Status="holdover";v.Uncertainty=0;v.Note="Zegar od ostatniego przejscia GMCP. Oczekiwanie na kolejna zmiane jasnosci."}
 if a.ResetAt>0||a.Conflict>0{v.Status="desync";v.Note="Godzina z czas. Minuty przyblizone do nastepnego przejscia GMCP."}
 if a.DateUncertain{v.Note="Data orientacyjna; potrzebny jednoznaczny odczyt czas przed ponownym LOCK."}
 if (!a.hasLock()&&a.ResetAt==0&&now-a.Checked>staleAfter)||now<a.Checked{v.Status="stale";v.Note="Potrzebna nowa obserwacja daty."}
 v.Season=season(d,day)
 if v.Daylight==""{v.DaylightSource="forecast"}
 v.Daylight,v.Part=s.forecast(d,day,int(minute/60),v.Daylight)
 return v
}
func (s *Service) view(d string, now int64) View {
 v:=s.clockView(d,now)
 if v.Checked==0{return v}
 cycle,phase:=v.Cycle,v.Phase
 v.Seasons=map[int]string{}
 for i:=1;i<=int(cycle/daySeconds);i++{
  l,r:=s.hours(d,i)
  v.Schedule=append(v.Schedule,[2]int{l,r})
  if i==1||season(d,i)!=season(d,i-1){v.Seasons[i]=season(d,i)}
 }
 v.Solar=s.solar(d,phase,now)
 v.Events=s.events(d,phase,now)
 return v
}
// Both the game phase and wall-clock sample describe the same server instant.
func(s *Service) viewAt(d string, now time.Time) View {
 v:=s.view(d,now.Unix());v.NowMS=now.UnixMilli();return v
}
func (s *Service) Views() []View { return s.views(false) }

func (s *Service) views(details bool, domains ...string) []View {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(domains) == 0 {
		domains = []string{"ishtar", "imperium"}
	}
	n := s.now()
	views := make([]View, len(domains))
	for i, d := range domains {
		views[i] = s.viewAt(d, n)
	}
	// One shared LPMud process. Keep the existing array response for Mudlet.
	views[0].World = s.world.view(n.Unix(), details)
	return views
}
func(s *Service) Execute(_ context.Context,r core.Request)(any,error){
 d:=strings.ToLower(strings.TrimSpace(r.Params["domain"]))
 switch r.Command {
 case "list","status","stats":
  if d==""||d=="all"{return s.Views(),nil}
  if yearSeconds(d)==0{return nil,fmt.Errorf("Nieznana domena. Wybierz ishtar albo imperium.")}
  return s.views(false,d)[0],nil
 case "observe","system","system-claim":
  // Only authenticated API clients may supply direct observations, never a Discord command.
  if !strings.HasPrefix(r.Actor,"api/")||len(r.Actor)<=4{return nil,fmt.Errorf("Obserwacje wymagaja autoryzacji Mudleta.")}
  if r.Command=="system-claim"{return s.claimSystem(),nil}
  if r.Command=="system"{return s.observeSystem(r.Params)}
  return s.observe(d,r.Actor,r.Params)
 default:return nil,fmt.Errorf("Nieznana komenda kalendarza.")
 }
}
func(s *Service) write(d string,a Anchor) error {
 next:=make(map[string]Anchor,len(s.clocks)+1);for k,v:=range s.clocks{next[k]=v};next[d]=a
 if e:=accounts.AtomicJSON(s.path,next);e!=nil{return fmt.Errorf("Nie mozna zapisac kotwicy kalendarza")}
 s.clocks=next;return nil
}
// A fresh "czas" observation supplies the authoritative date and hour.
// On an approximate clock the next real edge is normally the next hour
// (our reference begins at :00). With an established LOCK, small delivery
// jitter must not advance the clock an entire hour: snap to the nearest hour.
// The season table is diagnostic only; it is not a measurement.
func (s *Service) edgePhase(d,kind string,predicted int64,precise bool)(int64,string) {
 cycle:=yearSeconds(d)
 phase:=predicted-predicted%hourSeconds
 if (precise&&predicted%hourSeconds>=hourSeconds/2)||(!precise&&predicted%hourSeconds>=2){phase+=hourSeconds}
 phase=mod(phase,cycle)
 day:=int(phase/daySeconds)+1
 h,dark:=s.hours(d,day);if kind=="dusk"{h=dark}
 actual:=phase%daySeconds/hourSeconds
 if actual==int64(h){return phase,""}
 return phase,fmt.Sprintf("GMCP: %s o %02d:00 IG; wedlug tabeli %02d:00. Uzyto obserwacji.",kind,actual,h)
}
// An observed edge less than an hour before the first date establishes
// the beginning of the reported hour, regardless of the season table.
func pendingAnchor(d string, edge transition, day,h int, sec,now int64)(Anchor,bool){
 elapsed:=sec-edge.At
 if edge.At==0||elapsed<0||elapsed>=hourSeconds{return Anchor{},false}
 phase:=int64(day-1)*daySeconds+int64(h)*hourSeconds
 return Anchor{Phase:phase,At:edge.At,Radius:2,Checked:now,DateChecked:now,DateAt:sec,HourAt:sec,EdgeAt:edge.At,EdgeKind:edge.Kind,Source:"gmcp",LockSince:edge.At},true
}

type Result struct {Message string `json:"message"`; Accepted bool `json:"accepted"`; View View `json:"view"`}
func(s *Service) observe(d,actor string,p map[string]string)(out any, err error){
 cycle:=yearSeconds(d);if cycle==0{return nil,fmt.Errorf("Nieznana domena.")}
 s.mu.Lock();defer s.mu.Unlock()
 now:=s.now();n:=now.Unix()
 // An edge and a date can legitimately arrive in the same second.
 kind:=p["kind"];if kind!="date"&&kind!="dawn"&&kind!="dusk"&&kind!="daylight"{return nil,fmt.Errorf("Nieznany rodzaj obserwacji.")}
 if len(s.last)>10000{for k,t:=range s.last{if now.Sub(t)>time.Minute{delete(s.last,k)}};if len(s.last)>10000{return nil,fmt.Errorf("Limit obserwacji. Sprobuj ponownie pozniej.")}}
 key:=actor+"/"+d+"/"+kind
 if t,ok:=s.last[key];ok&&now.Sub(t)<time.Second{return nil,fmt.Errorf("Za szybka kolejna obserwacja.")}
 s.last[key]=now
 if kind=="daylight"{
  sec,e:=strconv.ParseInt(p["observed_at"],10,64)
  if e!=nil||sec<n-15||sec>n+3{return nil,fmt.Errorf("Nieaktualna obserwacja GMCP.")}
  light:=p["daylight"];if light!="day"&&light!="night"{return nil,fmt.Errorf("Nieznany stan dnia/nocy.")}
  s.recordSky(d,light,min(sec,n),false)
  return Result{"GMCP: stan dnia/nocy zapisany.",true,s.viewAt(d,now)},nil
 }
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
  // Ignore delayed edges from before the latest authoritative re-anchor.
  if exists&&a.HourFloor&&(sec<a.At||(a.ResetAt>0&&sec<=a.ResetAt)){outcome="duplicate";return result("GMCP: przejscie sprzed rekalibracji; pominieto.",true)}
  if exists&&a.PriorEdgeAt>0&&(sec<=a.PriorEdgeAt||(kind==a.PriorEdgeKind&&sec-a.PriorEdgeAt<=30)){
   outcome="duplicate";return result("GMCP: duplikat uniewaznionego przejscia; oczekiwanie na kolejny GMCP.",true)
  }
  // GMCP is the correction signal. No intersection with the old interval:
  // a drifted clock must be allowed to move to the observed boundary.
  if exists&&a.EdgeAt>0 {
   if sec<=a.EdgeAt||(kind==a.EdgeKind&&sec-a.EdgeAt<=30){outcome="duplicate";return result("GMCP: przejscie juz zapisane.",true)}
   if sec-a.EdgeAt<2*hourSeconds||(kind==a.EdgeKind&&sec-a.EdgeAt<daySeconds-2*hourSeconds){return result("GMCP: zbyt szybka kolejna zmiana dnia/nocy; pominieto.",false)}
  }
  light:="night";if kind=="dawn"{light="day"};s.recordSky(d,light,sec,true)
  if !exists||a.DateUncertain||(!a.hasLock()&&n-a.Checked>dateStaleAfter)||(a.Conflict>0&&a.Conflict>=a.Checked) {
   old:=s.pending[d];if old.At==0||sec-old.At>30||old.Kind!=kind{s.pending[d]=transition{sec,kind}}
   outcome="pending";return result("GMCP: zapisano przejscie. Wpisz czas w ciagu 2 minut RL, aby ustalic date.",false)
  }
  phase,diagnostic:=s.edgePhase(d,kind,a.phase(sec,cycle),a.hasLock())
  b=Anchor{Phase:phase,At:sec,Radius:2,Checked:n,DateChecked:a.DateChecked,DateAt:a.DateAt,HourAt:a.HourAt,EdgeAt:sec,EdgeKind:kind,Source:"gmcp",Diagnostic:diagnostic,LockSince:sec}
  if a.hasLock(){b.LockSince=a.LockSince;if b.LockSince<=0||b.LockSince>a.EdgeAt{b.LockSince=a.EdgeAt}}
  if err:=s.write(d,b);err!=nil{return nil,err}
  s.learn(d,b,false)
  st.recordLock(b,a,exists,cycle)
  delete(s.pending,d)
  msg:="GMCP: dokladna kotwica pelnej godziny zapisana."
  if diagnostic!=""{msg+=" "+diagnostic}
  return result(msg,true)
 }
 day,h,err:=parseDate(d,p["line"])
 // A reordered response must not reverse a newer authoritative reading.
 if exists&&sec<max(a.DateAt,a.HourAt){outcome="duplicate";return result("Czas: starszy pomiar; pominieto.",true)}
 predicted:=int64(0)
 if exists{predicted=a.phase(sec,cycle)}
 if err!=nil{
  ambiguous,ok:=err.(*holidayAmbiguity);if !ok{return nil,err}
  st.HolidayAmbiguity++
  if !exists{outcome="pending";return result(ambiguous.Error()+" Wpisz czas po swiecie; brak daty do ustanowienia kotwicy.",false)}
  if predicted%daySeconds/hourSeconds==int64(ambiguous.Hour){
   // This reading confirms the hour only, never the annual date or minutes.
   a.Checked=n;a.HourAt=sec
   if err:=s.write(d,a);err!=nil{return nil,err}
   return result(ambiguous.Error()+" Godzina zgodna; zachowano kotwice i status.",true)
  }
  // Honor the authoritative hour, without claiming to know the date.
  // Use the nearest matching hour (including midnight); its date is provisional. Wait for a clear date
  // before allowing another GMCP edge to establish a dated LOCK.
  b=Anchor{Phase:mod(predicted+delta(int64(ambiguous.Hour)*hourSeconds,predicted%daySeconds,daySeconds),cycle),At:sec,Radius:hourSeconds/2,Checked:n,DateChecked:a.DateChecked,DateAt:a.DateAt,HourAt:sec,Source:"czas",HourFloor:true,ResetAt:sec,DateUncertain:true,PriorEdgeAt:a.PriorEdgeAt,PriorEdgeKind:a.PriorEdgeKind}
  if a.EdgeAt>b.PriorEdgeAt{b.PriorEdgeAt=a.EdgeAt;b.PriorEdgeKind=a.EdgeKind}
  if err:=s.write(d,b);err!=nil{return nil,err}
  delete(s.pending,d)
  st.HourMismatch++;st.Conflicts++;st.Recalibrations++
  st.recordCorrection(delta(b.Phase,predicted,daySeconds))
  return result(ambiguous.Error()+" Godzina rozna: LOCK anulowany, data orientacyjna. Potrzebny jednoznaczny czas.",true)
 }
 reported:=int64(day-1)*daySeconds+int64(h)*hourSeconds
 hourMismatch:=exists&&predicted%daySeconds/hourSeconds!=int64(h)
 dateMismatch:=exists&&predicted/daySeconds!=int64(day-1)
 mismatch:=hourMismatch||dateMismatch
 legacyConflict:=exists&&a.Conflict>0&&a.Conflict>=a.Checked
 // Pending edges can bootstrap a missing clock, but cannot repair a
 // known disagreement. After a reset only a subsequent edge may lock.
 if edge,ok:=s.pending[d];ok {
  if (!mismatch||a.DateUncertain)&&!legacyConflict {
   if precise,ok:=pendingAnchor(d,edge,day,h,sec,n);ok {
    if err:=s.write(d,precise);err!=nil{return nil,err}
    s.learn(d,precise,false)
    if hourMismatch{st.HourMismatch++};if dateMismatch{st.DateMismatch++}
    if mismatch{st.Conflicts++;st.Recalibrations++}
    st.recordLock(precise,a,exists,cycle)
    delete(s.pending,d)
    return result("Czas + GMCP: dokladna kotwica zapisana.",true)
   }
  }
  delete(s.pending,d)
 }
 if !exists||(!a.hasLock()&&n-a.Checked>dateStaleAfter)||mismatch||legacyConflict||(!a.hasLock()&&!a.HourFloor) {
  // Start at the reported hour, never at its midpoint or the old hour.
  // The actual minute is still unknown (up to one IG hour / 120 s RL).
  b=Anchor{Phase:reported,At:sec,Radius:hourSeconds/2,Checked:n,DateChecked:n,DateAt:sec,HourAt:sec,Source:"czas",HourFloor:true}
  if mismatch||legacyConflict{
   b.ResetAt=sec
   b.PriorEdgeAt=a.PriorEdgeAt;b.PriorEdgeKind=a.PriorEdgeKind
   if a.EdgeAt>b.PriorEdgeAt{b.PriorEdgeAt=a.EdgeAt;b.PriorEdgeKind=a.EdgeKind}
  }
  if err:=s.write(d,b);err!=nil{return nil,err}
  delete(s.pending,d)
  if mismatch||legacyConflict {
   if a.hasLock()&&sec>=a.EdgeAt&&sec-a.EdgeAt<hourSeconds{s.learn(d,a,true)}
   if hourMismatch{st.HourMismatch++};if dateMismatch{st.DateMismatch++}
   st.Conflicts++;st.Recalibrations++;if exists{st.recordCorrection(delta(b.Phase,predicted,cycle))}
   return result(fmt.Sprintf("Desynchronizacja: %s -> %s %02d:00 IG. LOCK anulowany; oczekiwanie na kolejny GMCP.",fmt.Sprintf("%s %02d:xx",dateLabel(d,int(predicted/daySeconds)+1),predicted%daySeconds/hourSeconds),dateLabel(d,day),h),true)
  }
  return result("Nowa kotwica z czas: pelna godzina, minuty przyblizone. Oczekiwanie na GMCP.",true)
 }
 // Same date and full hour: preserve the existing minutes/phase, including LOCK.
 a.Checked=n;a.DateChecked=n;a.DateAt=sec;a.HourAt=sec;a.Conflict=0;a.DateUncertain=false
 if a.HourFloor&&!a.hasLock(){a.Radius=max(1,min(a.Radius,(hourSeconds-predicted%hourSeconds+1)/2))}
 if err:=s.write(d,a);err!=nil{return nil,err}
 if a.hasLock()&&n-a.EdgeAt>staleAfter{return result("HOLDOVER: godzina zgodna, czekam na przejscie GMCP.",true)}
 if a.hasLock(){return result("Data i godzina potwierdzone; zachowano dokladna kotwice.",true)}
 return result("Data i godzina zgodne; zachowano minuty. Oczekiwanie na GMCP.",true)
}
