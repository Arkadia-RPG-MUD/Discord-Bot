package calendar

import (
 "encoding/json"
 "fmt"
 "log"
 "os"
 "arkadia-bot/internal/accounts"
)

// Each annual day is independent. A manual pin never stops collection.
type boundary struct {
 Pin int
 Samples [24]int
 Last int64
 LastHour int
}
type record struct { Light,Dark boundary }
type schedule map[string]map[int]record

func (s *Service) loadSchedule() error {
 s.table=schedule{}
 data,err:=os.ReadFile(s.path+".solar.json")
 if err!=nil && !os.IsNotExist(err){return err}
 if err==nil{if err=json.Unmarshal(data,&s.table);err!=nil{return err}}
 if s.table==nil{return fmt.Errorf("invalid solar schedule")}
 for _,d:=range []string{"ishtar","imperium"}{
  if s.table[d]==nil{s.table[d]=map[int]record{}}
 }
 return nil
}
func (s *Service) putRecord(d string,day int,r record) error {
 old,exists:=s.table[d][day]
 s.table[d][day]=r
 if err:=accounts.AtomicJSON(s.path+".solar.json",s.table);err!=nil{
  if exists{s.table[d][day]=old}else{delete(s.table[d],day)}
  return err
 }
 return nil
}
func (b boundary) best()(int,int){
 hour,count:=0,0
 for h,n:=range b.Samples{if n>count || (n==count&&h==b.LastHour&&n>0){hour,count=h,n}}
 return hour,count
}
func (b boundary) value(fallback int)int{
 if b.Pin>0{return b.Pin}
 if h,n:=b.best();n>0{return h}
 return fallback
}
func validHours(l,r int)bool{return l>=1&&r<=23&&l+1<r}
func (s *Service) hours(d string,day int)(int,int){
 p,_:=locate(d,day)
 r:=s.table[d][day]
 l,h:=r.Light.value(p.Dawn+1),r.Dark.value(p.Dusk+1)
 if validHours(l,h){return l,h}
 return p.Dawn+1,p.Dusk+1
}
func (s *Service) learn(d string,a Anchor,undo bool){
 if !a.hasLock(){return}
 day,h:=int(a.Phase/daySeconds)+1,int(a.Phase%daySeconds/hourSeconds)
 if h<1||h>23{return}
 r:=s.table[d][day]
 b:=&r.Light;if a.EdgeKind=="dusk"{b=&r.Dark}
 if undo {
  if b.Last!=a.EdgeAt||b.LastHour!=h||b.Samples[h]==0{return}
  b.Samples[h]--;b.Last=0;b.LastHour=0
 }else{
  if b.Last>=a.EdgeAt{return}
  b.Samples[h]++;b.Last=a.EdgeAt;b.LastHour=h
 }
 p,_:=locate(d,day)
 if !validHours(r.Light.value(p.Dawn+1),r.Dark.value(p.Dusk+1))&&!undo{return}
 if err:=s.putRecord(d,day,r);err!=nil{log.Printf("calendar solar: %v",err)}
}
func season(d string,day int)string{
 if d=="ishtar"{return []string{"Jesień","Zima","Przedwiośnie","Wiosna","Wiosna","Lato","Lato","Jesień"}[(day-1)/45]}
 switch {case day<18||day>=319:return "Zima";case day<118:return "Wiosna";case day<218:return "Lato";default:return "Jesień"}
}
func (s *Service) forecast(d string,day,h int,sky string)(string,string){
 l,r:=s.hours(d,day)
 if sky==""{sky="night";if h>=l&&h<r{sky="day"}}
 if sky=="day"{if h==r-1{return sky,"Zmierzch"};return sky,"Dzień"}
 if h==l-1{return sky,"Wschód"}
 return sky,"Noc"
}
