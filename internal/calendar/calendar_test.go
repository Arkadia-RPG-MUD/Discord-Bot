package calendar
import("context";"fmt";"net/http";"net/http/httptest";"path/filepath";"strings";"testing";"time";"arkadia-bot/internal/core")
func TestCalendarsAndParser(t *testing.T){
 if yearSeconds("ishtar")!=360*daySeconds||yearSeconds("imperium")!=400*daySeconds{t.Fatal("year length")}
 for _,x:=range []struct{d,line string;day,hour int}{
 {"ishtar","Jest w przyblizeniu siodma poznym wieczorem, po zachodzie slonca, trzydziesty dzien pory Velen (wczesna jesien) wedlug rachuby czasu Starszego Ludu.",345,19},
 {"ishtar","Jest w przyblizeniu piata rano, dwudziesty drugi dzien pory Blathe wedlug rachuby czasu Starszego Ludu.",202,5},
 {"ishtar","Jest w przyblizeniu osma wieczorem, dzien Belleteyn wedlug rachuby czasu Starszego Ludu.",181,20},
 {"imperium","Jest w przyblizeniu polnoc, dzien Hexenstag wedlug Kalendarza Imperialnego.",1,0},
 {"imperium","Jest w przyblizeniu druga po poludniu, trzydziesty trzeci dzien miesiaca Sigmarzeit wedlug Kalendarza Imperialnego.",133,14},
 {"imperium","Jest w przybliżeniu szósta rano, trzeci dzien miesiaca Nachhexen wedlug Kalendarza Imperialnego.",4,6},
 }{d,h,e:=parseDate(x.d,x.line);if e!=nil||d!=x.day||h!=x.hour{t.Fatalf("%s: got %d,%d %v want %d,%d",x.line,d,h,e,x.day,x.hour)}}
 for _,line:=range []string{"Jest w przyblizeniu osma wieczorem, noc Geheimnisnacht wedlug Kalendarza Imperialnego.","Jest w przyblizeniu osma wieczorem, trzydziesty czwarty dzien miesiaca Nachhexen wedlug Kalendarza Imperialnego.","Jest w przyblizeniu osma wieczorem, noc Geheimnisnacht."}{if _,_,e:=parseDate("imperium",line);e==nil{t.Fatalf("accepted ambiguous/invalid date: %s",line)}}
}
func TestObservationLockPersistenceConflictAndStale(t *testing.T){
 path:=filepath.Join(t.TempDir(),"calendar.json");s,e:=Open(path,time.UTC);if e!=nil{t.Fatal(e)}
 now:=time.Unix(1800000000,0);s.now=func()time.Time{return now}
 call:=func(actor,domain,kind,line string)(Result,error){
  v,e:=s.Execute(context.Background(),core.Request{Module:"calendar",Command:"observe",Actor:actor,Params:map[string]string{"domain":domain,"kind":kind,"line":line,"observed_at":fmt.Sprint(now.Unix())}});if e!=nil{return Result{},e};return v.(Result),nil
 }
 line:="Jest w przyblizeniu piata rano, pierwszy dzien pory Saovine wedlug rachuby czasu Starszego Ludu."
 if _,e:=call("discord/a","ishtar","date",line);e==nil{t.Fatal("unauthorized observation")}
 result,e:=call("api/a","ishtar","date",line);if e!=nil||!result.Accepted||result.View.Status!="approximate"||result.View.Hour!="05:00"{t.Fatal(result,e)}
 now=now.Add(60*time.Second)
 result,e=call("api/b","ishtar","dawn","");if e!=nil||!result.Accepted||result.View.Status!="locked"||result.View.Hour!="06:00"{t.Fatal(result,e)}
 if s.Views()[1].Status!="waiting"{t.Fatal("domain clocks not independent")}
 // A single valid hour from the game always re-anchors the clock.
 now=now.Add(4*time.Second)
 wrong:="Jest w przyblizeniu piata rano, pierwszy dzien pory Blathe wedlug rachuby czasu Starszego Ludu."
 result,e=call("api/a","ishtar","date",wrong);if e!=nil||!result.Accepted||result.View.Status!="desync"||result.View.Hour!="05:00"||result.View.EdgeAt!=0||result.View.Stats.Recalibrations!=1{t.Fatal(result,e)}
 now=now.Add(4*time.Second)
 result,e=call("api/a","ishtar","date",wrong);if e!=nil||!result.Accepted||result.View.Status!="desync"||result.View.Hour!="05:02"{t.Fatal("same hour must retain minutes",result,e)}
 s2,e:=Open(path,time.UTC);if e!=nil{t.Fatal(e)};s2.now=func()time.Time{return now}
 if s2.Views()[0].Date!=result.View.Date{t.Fatal("anchor not persistent")}
 now=now.Add(7*time.Hour);if s2.Views()[0].Status!="desync"{t.Fatal("lost desync status")}
}
func TestCircularIntervalAndEventWindows(t *testing.T){
 cycle:=yearSeconds("ishtar");a:=Anchor{Phase:cycle-1,At:100,Radius:10,DateChecked:100};if a.phase(104,cycle)!=3||delta(3,cycle-1,cycle)!=4{t.Fatal("year wrap")}
 s,_:=Open(filepath.Join(t.TempDir(),"empty.json"),time.UTC)
 phase:=int64(179)*daySeconds+19*hourSeconds // Belleteyn starts at dusk of 180th day.
 es:=s.events("ishtar",phase,1800000000)
 found:=false;for _,e:=range es{if e.Name=="Belleteyn"&&e.Active&&e.End-e.Start==daySeconds{found=true}};if !found{t.Fatal(es)}
 es=s.events("imperium",18*hourSeconds,1800000000)
 found=false;for _,e:=range es{if e.Name=="Hexennacht"&&e.Active&&e.End-e.Start==15*hourSeconds{found=true}};if !found{t.Fatal(es)}
}
func TestWebRendersCalendar(t *testing.T){
 s,e:=Open(filepath.Join(t.TempDir(),"empty.json"),time.UTC);if e!=nil{t.Fatal(e)}
 m:=http.NewServeMux();s.Register(m)
 for _,path:=range []string{"/calendar","/calendar/status","/calendar/calendar.js"}{
  w:=httptest.NewRecorder();m.ServeHTTP(w,httptest.NewRequest("GET",path,nil))
  if w.Code!=200{t.Fatal(path,w.Code,w.Body.String())};if path=="/calendar"&&(!strings.Contains(w.Body.String(),"Wschód słońca")||!strings.Contains(w.Body.String(),"Statystyki synchronizacji")){t.Fatal("missing calendar sections")};if path=="/calendar/calendar.js"{if !strings.Contains(w.Body.String(),"performance.now")||!strings.Contains(w.Header().Get("Content-Type"),"javascript"){t.Fatal("script route")}}else if !strings.Contains(strings.ToLower(w.Body.String()),"imperium"){t.Fatal(path,w.Body.String())}
 }
}

func TestGMCPReanchorsAtObservationNotHTTPArrival(t *testing.T) {
 s,e:=Open(filepath.Join(t.TempDir(),"calendar.json"),time.UTC);if e!=nil{t.Fatal(e)}
 now:=time.Unix(1800000000,250000000);s.now=func()time.Time{return now}
 call:=func(actor,kind,line string,observed int64)Result{
  t.Helper()
  v,e:=s.Execute(context.Background(),core.Request{Module:"calendar",Command:"observe",Actor:actor,Params:map[string]string{"domain":"ishtar","kind":kind,"line":line,"observed_at":fmt.Sprint(observed)}})
  if e!=nil{t.Fatal(e)};return v.(Result)
 }
 // First date says 05:00. By sunrise the prior estimate is about 05:30,
 // outside a previously narrow interval. GMCP must replace it, not intersect it.
 line:="Jest w przyblizeniu piata rano, pierwszy dzien pory Saovine wedlug rachuby czasu Starszego Ludu."
 call("api/a","date",line,now.Unix())
 a:=s.clocks["ishtar"];a.Radius=3;s.clocks["ishtar"]=a
 now=now.Add(64*time.Second);observed:=now.Unix()-3
 r:=call("api/a","dawn","",observed)
 if !r.Accepted||r.View.Status!="locked"||r.View.Phase!=6*hourSeconds+3||r.View.EdgeAt!=observed||r.View.NowMS!=now.UnixMilli(){t.Fatal(r)}
 before:=s.clocks["ishtar"]
 now=now.Add(time.Second)
 r=call("api/b","dawn","",now.Unix())
 if !r.Accepted||s.clocks["ishtar"]!=before{t.Fatal("duplicate moved exact anchor",r)}
 // An approximate time read must not move the measured boundary.
 line="Jest w przyblizeniu szosta rano, pierwszy dzien pory Saovine wedlug rachuby czasu Starszego Ludu."
 r=call("api/a","date",line,now.Unix())
 if !r.Accepted||s.clocks["ishtar"].Phase!=before.Phase||s.clocks["ishtar"].At!=before.At{t.Fatal("date moved precise anchor",r)}
 // A table mismatch by one game hour must not override a precise GMCP lock.
 now=now.Add(10*time.Duration(hourSeconds)*time.Second-4*time.Second)
 r=call("api/a","dusk","",now.Unix())
 if !r.Accepted||r.View.Hour!="16:00"||!strings.Contains(r.View.Note,"tabeli"){t.Fatal("table mismatch must be diagnostic",r)}
}

func TestGMCPBeforeDateAndContinuousLock(t *testing.T){
 s,e:=Open(filepath.Join(t.TempDir(),"calendar.json"),time.UTC);if e!=nil{t.Fatal(e)}
 now:=time.Unix(1800000000,0);s.now=func()time.Time{return now}
 call:=func(kind,line string)Result{
  t.Helper()
  v,e:=s.Execute(context.Background(),core.Request{Module:"calendar",Command:"observe",Actor:"api/a",Params:map[string]string{"domain":"imperium","kind":kind,"line":line,"observed_at":fmt.Sprint(now.Unix())}})
  if e!=nil{t.Fatal(e)};return v.(Result)
 }
 if r:=call("dawn","");r.Accepted||r.View.Status!="waiting"{t.Fatal(r)}
 r:=call("date","Jest w przyblizeniu osma rano, trzeci dzien miesiaca Nachhexen wedlug Kalendarza Imperialnego.")
 if !r.Accepted||r.View.Status!="locked"||r.View.Hour!="08:00"{t.Fatal("same-second date with pending GMCP",r)}
 // Verified GMCP keeps the clock fresh even after the initial date is old.
 for i:=0;i<60;i++{
  now=now.Add(9*time.Duration(hourSeconds)*time.Second)
  if r:=call("dusk","");!r.Accepted||r.View.Status!="locked"{t.Fatal(r)}
  now=now.Add(15*time.Duration(hourSeconds)*time.Second)
  if r:=call("dawn","");!r.Accepted||r.View.Status!="locked"{t.Fatal(r)}
 }
 if now.Unix()-r.View.DateChecked<=dateStaleAfter||s.Views()[1].Status!="locked"{t.Fatal("continuous lock became stale")}
}

func TestMeasuredLockAndStats(t *testing.T) {
 path:=filepath.Join(t.TempDir(),"calendar.json")
 s,e:=Open(path,time.UTC);if e!=nil{t.Fatal(e)}
 now:=time.Unix(1800000000,0);s.now=func()time.Time{return now}
 // Legacy small radius is a refined approximation, not a measured lock.
 a:=Anchor{Phase:6*hourSeconds-5,At:now.Unix(),Radius:6,Checked:now.Unix(),DateChecked:now.Unix(),Source:"czas"}
 if e:=s.write("ishtar",a);e!=nil{t.Fatal(e)}
 if v:=s.Views()[0];v.Status!="approximate"||v.Uncertainty!=6{t.Fatal(v)}
 call:=func(d,actor,kind,observed string)(Result,error){
  v,e:=s.Execute(context.Background(),core.Request{Module:"calendar",Command:"observe",Actor:actor,Params:map[string]string{"domain":d,"kind":kind,"observed_at":observed}})
  if e!=nil{return Result{},e};return v.(Result),nil
 }
 r,e:=call("ishtar","api/a","dawn",fmt.Sprint(now.Unix()))
 if e!=nil||r.View.Status!="locked"||r.View.Uncertainty!=0||r.View.Stats.DawnLocks!=1||r.View.Stats.LastCorrection!=5{t.Fatal(r,e)}
 now=now.Add(time.Second)
 r,e=call("ishtar","api/b","dawn",fmt.Sprint(now.Unix()))
 if e!=nil||r.View.Stats.Duplicates!=1||r.View.Stats.DawnLocks!=1{t.Fatal(r,e)}
 if _,e:=call("ishtar","api/a","date","bad");e==nil{t.Fatal("invalid observation accepted")}
 r,e=call("imperium","api/a","dawn",fmt.Sprint(now.Unix()))
 if e!=nil||r.View.Stats.Pending!=1||r.View.Stats.Accepted!=0{t.Fatal(r,e)}
 s2,e:=Open(path,time.UTC);if e!=nil{t.Fatal(e)}
 s2.now=func()time.Time{return now}
 st:=s2.Views()[0].Stats
 if st.Observations!=3||st.Accepted!=1||st.Rejected!=1||st.Duplicates!=1||st.MeanAbsCorrection!=5||st.MaxAbsCorrection!=5{t.Fatal(st)}
 if s2.Views()[1].Stats.Observations!=1{t.Fatal("stats domains mixed")}
 now=now.Add(7*time.Hour)
 a=s2.clocks["ishtar"];a.Checked=now.Unix();a.DateChecked=now.Unix();s2.clocks["ishtar"]=a
 if v:=s2.Views()[0];v.Status!="holdover"||v.Uncertainty!=0{t.Fatal("old GMCP lock retained",v)}
}

func TestSolarNextSeasonAndYear(t *testing.T) {
 s,e:=Open(filepath.Join(t.TempDir(),"calendar.json"),time.UTC);if e!=nil{t.Fatal(e)}
 now:=int64(1800000000)
 // Exactly at sunset on the final day of Saovine, next events use Yule.
 v:=s.solar("ishtar",44*daySeconds+17*hourSeconds,now)
 if v.Dawn.Date!="1 Yule"||v.Dawn.Hour!="08:00"||v.Dawn.At!=now+15*hourSeconds||
    v.Dusk.Date!="1 Yule"||v.Dusk.Hour!="16:00"||v.Dusk.At!=now+23*hourSeconds||v.Dawn.Remaining!="30m 00s"{t.Fatal(v)}
 v=s.solar("ishtar",yearSeconds("ishtar")-1,now)
 if v.Dawn.Date!="1 Saovine"||v.Dawn.Hour!="06:00"||v.Dawn.At!=now+6*hourSeconds+1{t.Fatal(v)}
 v=s.solar("imperium",yearSeconds("imperium")-1,now)
 if v.Dawn.Date!="Hexenstag"||v.Dawn.Hour!="08:00"||v.Dusk.At!=now+17*hourSeconds+1{t.Fatal(v)}
 v=s.solar("ishtar",6*hourSeconds,now)
 if v.Dawn.Date!="2 Saovine"||v.Dusk.Date!="1 Saovine"||v.Dusk.At!=now+11*hourSeconds{t.Fatal(v)}
}

func TestVelenHourMismatchRecalibration(t *testing.T) {
 path:=filepath.Join(t.TempDir(),"calendar.json");s,e:=Open(path,time.UTC);if e!=nil{t.Fatal(e)}
 now:=time.Unix(1800000000,0);s.now=func()time.Time{return now}
 call:=func(kind,line,light string,observed int64)Result{
  t.Helper();r,e:=s.Execute(context.Background(),core.Request{Module:"calendar",Command:"observe",Actor:"api/one",Params:map[string]string{"domain":"ishtar","kind":kind,"line":line,"daylight":light,"observed_at":fmt.Sprint(observed)}})
  if e!=nil{t.Fatal(e)};return r.(Result)
 }
 // Reproduce user's actual case: old table says 18:00; true GMCP changes at 19.
 day:=int64(344)*daySeconds
 a:=Anchor{Phase:day+18*hourSeconds+20,At:now.Unix(),Radius:6,Checked:now.Unix(),DateChecked:now.Unix(),Source:"czas"}
 if e:=s.write("ishtar",a);e!=nil{t.Fatal(e)}
 r:=call("dusk","","",now.Unix())
 if r.View.Hour!="19:00"||r.View.Status!="locked"||r.View.Daylight!="night"||r.View.Schedule[344][1]!=19{t.Fatal("table overridden actual hour",r)}
 // Simulate an existing faulty v0.10.2 lock at 18:00.
 a=s.clocks["ishtar"];a.Phase=day+18*hourSeconds;s.clocks["ishtar"]=a
 now=now.Add(10*time.Second)
 line:="Jest w przyblizeniu siodma poznym wieczorem, po zachodzie slonca, trzydziesty dzien pory Velen (wczesna jesien) wedlug rachuby czasu Starszego Ludu."
 r=call("date",line,"",now.Unix())
 if !r.Accepted||r.View.Status!="desync"||r.View.Hour!="19:00"||r.View.EdgeAt!=0||r.View.Uncertainty!=120||r.View.Stats.Recalibrations!=1{t.Fatal(r)}
 resetAt:=now.Unix()
 if restored,e:=Open(path,time.UTC);e!=nil||restored.view("ishtar",resetAt).Uncertainty!=120{t.Fatal("approximate anchor persistence",e)}
 now=now.Add(4*time.Second)
 r=call("dusk","","",resetAt-1)
 if r.View.Status!="desync"||r.View.EdgeAt!=0{t.Fatal("delayed old edge relocked",r)}
 now=now.Add(time.Second)
 r=call("dusk","","",now.Unix())
 if r.View.Status!="desync"||r.View.EdgeAt!=0{t.Fatal("late duplicate edge relocked",r)}
 r=call("daylight","","night",now.Unix())
 if r.View.Status!="desync"||r.View.DaylightSource!="gmcp"||r.View.Stats.Recalibrations!=1{t.Fatal("snapshot must not lock",r)}
 r=call("date",line,"",now.Unix())
 if r.View.Hour!="19:02"||r.View.Status!="desync"{t.Fatal("same hour moved minutes",r)}
 // Independent sky observation survives table mismatch; then expires.
 now=now.Add(181*time.Second)
 if v:=s.Views()[0];v.DaylightSource!="forecast"||v.Daylight!="night"{t.Fatal("stale sky treated as live")}
 // Next real dawn: approximation 06:40 -> 07:00.
 now=time.Unix(resetAt+11*hourSeconds+80,0)
 r=call("dawn","","",now.Unix())
 if r.View.Status!="locked"||r.View.Date!="31 Velen"||r.View.Hour!="07:00"||r.View.Daylight!="day"{t.Fatal(r)}
 // New approximation format can be opened after restart.
 s2,e:=Open(path,time.UTC);if e!=nil{t.Fatal(e)};s2.now=func()time.Time{return now}
 if s2.Views()[0].Status!="locked"||s2.Views()[0].Stats.Recalibrations!=1{t.Fatal(s2.Views()[0])}
}

func TestSolarLearningPinAndRollback(t *testing.T){
 path:=filepath.Join(t.TempDir(),"clock.json")
 s,err:=Open(path,time.UTC);if err!=nil{t.Fatal(err)}
 a:=Anchor{Source:"gmcp",EdgeAt:1800000000,EdgeKind:"dawn",Phase:8*hourSeconds}
 s.learn("ishtar",a,false);s.learn("ishtar",a,false)
 row:=s.table["ishtar"][1]
 if row.Light.Samples[8]!=1{t.Fatal(row)}
 row.Light.Pin=9
 if err:=s.putRecord("ishtar",1,row);err!=nil{t.Fatal(err)}
 a.EdgeAt+=yearSeconds("ishtar");a.Phase=10*hourSeconds
 s.learn("ishtar",a,false)
 s,err=Open(path,time.UTC);if err!=nil{t.Fatal(err)}
 if l,_:=s.hours("ishtar",1);l!=9{t.Fatal(l)}
 row=s.table["ishtar"][1]
 if h,n:=row.Light.best();h!=10||n!=1{t.Fatal(row)}
 s.learn("ishtar",a,true)
 row=s.table["ishtar"][1];row.Light.Pin=0
 if err:=s.putRecord("ishtar",1,row);err!=nil{t.Fatal(err)}
 if l,_:=s.hours("ishtar",1);l!=8{t.Fatal(l)}
 for _,x:=range []struct{hour int;sky,part string}{{7,"night","Wschód"},{8,"day","Dzień"},{17,"day","Zmierzch"},{18,"night","Noc"}}{
  if sky,part:=s.forecast("ishtar",1,x.hour,"");sky!=x.sky||part!=x.part{t.Fatal(sky,part)}
 }
 if sky,_:=s.forecast("ishtar",1,9,"night");sky!="night"{t.Fatal(sky)}
}
func TestHoldoverAfterRestart(t *testing.T){
 path:=filepath.Join(t.TempDir(),"clock.json")
 s,err:=Open(path,time.UTC);if err!=nil{t.Fatal(err)}
 const start int64=1800000000
 a:=Anchor{Source:"gmcp",EdgeAt:start,EdgeKind:"dawn",Phase:7*hourSeconds,Checked:start,DateChecked:start,At:start,Radius:2}
 if err:=s.write("ishtar",a);err!=nil{t.Fatal(err)}
 s,err=Open(path,time.UTC);if err!=nil{t.Fatal(err)}
 now:=start+60*daySeconds
 s.now=func()time.Time{return time.Unix(now,0)}
 v:=s.Views()[0]
 if v.Hour!="07:00"||v.Status!="holdover"||v.DaylightSource!="forecast"||v.Season!="Zima"{t.Fatal(v)}
 now+=10*hourSeconds
 out,err:=s.observe("ishtar","api/a",map[string]string{"kind":"dusk","observed_at":fmt.Sprint(now)})
 if err!=nil||out.(Result).View.Status!="locked"{t.Fatal(out,err)}
}

func TestSolarAdminRow(t *testing.T){
 var buf strings.Builder
 data:=map[string]any{"Domain":"ishtar","Menu":"","CSRF":"test-token","Count":1,"Total":720,
  "Saved":0,"Today":1,"Hours":[]int{7,8,18},"Rows":[]solarRow{{Day:1,Date:"1 Saovine",Season:"Jesień",Light:8,Dark:18,Lpin:8,Linfo:"08:00 · 1/1",Dinfo:"Brak pomiaru"}}}
 if err:=solarPage.Execute(&buf,data);err!=nil{t.Fatal(err)}
 for _,want:=range []string{"1 Saovine","Jesień","test-token","07:00","17:00","08:00 · 1/1","Brak pomiaru","selected"}{
  if !strings.Contains(buf.String(),want){t.Fatal(want)}
 }
}
