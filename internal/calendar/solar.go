package calendar

import (
 "fmt"
 "time"
)

// Both forecasts refer to the NEXT occurrence, including the next day or
// the next year if today's transition has already happened.
type SolarEvent struct {
 Date string `json:"date"`
 Hour string `json:"hour"`
 At int64 `json:"at"`
 Local string `json:"local"`
 Remaining string `json:"remaining"`
}
type SolarView struct {
 Daylight bool `json:"daylight"`
 Dawn SolarEvent `json:"dawn"`
 Dusk SolarEvent `json:"dusk"`
}
func solarRemaining(sec int64)string {
 sec=max(0,sec)
 return fmt.Sprintf("%02dm %02ds",sec/60,sec%60)
}
func(s *Service) solar(d string,phase,now int64)*SolarView{
 days:=yearSeconds(d)/daySeconds
 dayIndex:=phase/daySeconds
 dayPhase:=phase%daySeconds
 p,_:=locate(d,int(dayIndex)+1)
 next:=func(dawn bool) SolarEvent {
  day:=dayIndex; per:=p
  hour:=per.Dusk;if dawn{hour=per.Dawn}
  diff:=int64(hour)*hourSeconds-dayPhase
  if diff<=0{
   day=mod(dayIndex+1,days)
   per,_=locate(d,int(day)+1)
   hour=per.Dusk;if dawn{hour=per.Dawn}
   diff=daySeconds+int64(hour)*hourSeconds-dayPhase
  }
  at:=now+diff
  return SolarEvent{Date:dateLabel(d,int(day)+1),Hour:fmt.Sprintf("%02d:00",hour),At:at,
   Local:time.Unix(at,0).In(s.zone).Format("02.01 15:04:05"),Remaining:solarRemaining(diff)}
 }
 return &SolarView{Daylight:dayPhase>=int64(p.Dawn)*hourSeconds&&dayPhase<int64(p.Dusk)*hourSeconds,Dawn:next(true),Dusk:next(false)}
}
