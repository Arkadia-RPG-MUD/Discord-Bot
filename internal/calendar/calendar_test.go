package calendar
import("context";"fmt";"net/http";"net/http/httptest";"path/filepath";"strings";"testing";"time";"arkadia-bot/internal/core")
func TestCalendarsAndParser(t *testing.T){
 if yearSeconds("ishtar")!=360*daySeconds||yearSeconds("imperium")!=400*daySeconds{t.Fatal("year length")}
 for _,x:=range []struct{d,line string;day,hour int}{
 {"ishtar","Jest w przyblizeniu piata rano, dwudziesty drugi dzien pory Blathe wedlug rachuby czasu Starszego Ludu.",202,5},
 {"ishtar","Jest w przyblizeniu osma wieczorem, dzien Belleteyn wedlug rachuby czasu Starszego Ludu.",180,20},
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
 line:="Jest w przyblizeniu szosta rano, pierwszy dzien pory Saovine wedlug rachuby czasu Starszego Ludu."
 if _,e:=call("discord/a","ishtar","date",line);e==nil{t.Fatal("unauthorized observation")}
 result,e:=call("api/a","ishtar","date",line);if e!=nil||!result.Accepted||result.View.Status!="approximate"{t.Fatal(result,e)}
 now=now.Add(2*time.Second)
 result,e=call("api/b","ishtar","dawn","");if e!=nil||!result.Accepted||result.View.Status!="locked"{t.Fatal(result,e)}
 if s.Views()[1].Status!="waiting"{t.Fatal("domain clocks not independent")}
 // No client can replace a contradictory clock alone.
 now=now.Add(2*time.Second)
 wrong:="Jest w przyblizeniu piata rano, pierwszy dzien pory Blathe wedlug rachuby czasu Starszego Ludu."
 result,e=call("api/a","ishtar","date",wrong);if e!=nil||result.Accepted||result.View.Status!="conflict"{t.Fatal(result,e)}
 now=now.Add(3*time.Second)
 result,e=call("api/a","ishtar","date",wrong);if e!=nil||result.Accepted{t.Fatal("single user replaced anchor",result,e)}
 now=now.Add(3*time.Second)
 result,e=call("api/b","ishtar","date",wrong);if e!=nil||!result.Accepted||result.View.Status!="approximate"{t.Fatal("no corroboration",result,e)}
 s2,e:=Open(path,time.UTC);if e!=nil{t.Fatal(e)};s2.now=func()time.Time{return now}
 if s2.Views()[0].Date!=result.View.Date{t.Fatal("anchor not persistent")}
 now=now.Add(7*time.Hour);if s2.Views()[0].Status!="stale"{t.Fatal("stale anchor not marked")}
}
func TestCircularIntervalAndEventWindows(t *testing.T){
 cycle:=yearSeconds("ishtar");a:=Anchor{Phase:cycle-1,At:100,Radius:10,DateChecked:100};b:=Anchor{Phase:3,At:100,Radius:4,DateChecked:100}
 c,ok:=intersect(a,b,100,cycle);if !ok||c.Phase!=3||c.Radius!=4{t.Fatal(c,ok)}
 s,_:=Open(filepath.Join(t.TempDir(),"empty.json"),time.UTC)
 phase:=int64(179)*daySeconds+19*hourSeconds // Belleteyn starts at dusk of 180th day.
 es:=s.events("ishtar",phase,1800000000)
 found:=false;for _,e:=range es{if e.Name=="Belleteyn"&&e.Active&&e.End-e.Start==daySeconds{found=true}};if !found{t.Fatal(es)}
 es=s.events("imperium",17*hourSeconds,1800000000)
 found=false;for _,e:=range es{if e.Name=="Hexennacht"&&e.Active&&e.End-e.Start==15*hourSeconds{found=true}};if !found{t.Fatal(es)}
}
func TestWebRendersCalendar(t *testing.T){
 s,e:=Open(filepath.Join(t.TempDir(),"empty.json"),time.UTC);if e!=nil{t.Fatal(e)}
 m:=http.NewServeMux();s.Register(m)
 for _,path:=range []string{"/calendar","/calendar/status"}{
  w:=httptest.NewRecorder();m.ServeHTTP(w,httptest.NewRequest("GET",path,nil))
  if w.Code!=200||!strings.Contains(strings.ToLower(w.Body.String()),"imperium"){t.Fatal(path,w.Code,w.Body.String())}
 }
}
