package calendar

import (
 "encoding/json"
 "log"
 "os"
)

// SyncStats holds bounded, per-domain aggregates only; never credentials,
// names, raw game messages, IPs, or a growing log of individual requests.
type SyncStats struct {
 Since int64 `json:"since"`
 LastObservation int64 `json:"last_observation"`
 Observations int64 `json:"observations"`
 Dates int64 `json:"dates"`
 GMCP int64 `json:"gmcp"`
 Accepted int64 `json:"accepted"`
 Duplicates int64 `json:"duplicates"`
 Pending int64 `json:"pending"`
 Rejected int64 `json:"rejected"`
 Conflicts int64 `json:"conflicts"`
 HourMismatch int64 `json:"hour_mismatch"`
 DateMismatch int64 `json:"date_mismatch"`
 HolidayAmbiguity int64 `json:"holiday_ambiguity"`
 Recalibrations int64 `json:"recalibrations"`
 DawnLocks int64 `json:"dawn_locks"`
 DuskLocks int64 `json:"dusk_locks"`
 LastLock int64 `json:"last_lock_at"`
 Corrections int64 `json:"corrections"`
 LastCorrection int64 `json:"last_correction_seconds"`
 SumAbsCorrection int64 `json:"sum_abs_correction_seconds"`
 MaxAbsCorrection int64 `json:"max_abs_correction_seconds"`
 MeanAbsCorrection float64 `json:"mean_abs_correction_seconds"`
}

func (s *Service) loadStats() {
 raw,err:=os.ReadFile(s.path+".stats.json")
 if os.IsNotExist(err){return}
 if err!=nil{log.Printf("calendar stats: %v",err);return}
 var v map[string]SyncStats
 if err=json.Unmarshal(raw,&v);err!=nil{log.Printf("calendar stats: %v",err);return}
 for _,d:=range []string{"ishtar","imperium"}{s.stats[d]=v[d]}
}

func (st *SyncStats) recordLock(a Anchor, prior Anchor, hadPrior bool, cycle int64) {
 if a.EdgeKind=="dawn"{st.DawnLocks++}else{st.DuskLocks++}
 st.LastLock=a.EdgeAt
 if hadPrior {
  st.recordCorrection(delta(a.Phase,prior.phase(a.At,cycle),cycle))
 }
}

func (st *SyncStats) recordCorrection(correction int64) {
 st.Corrections++
 st.LastCorrection=correction
 st.SumAbsCorrection+=abs(correction)
 st.MaxAbsCorrection=max(st.MaxAbsCorrection,abs(correction))
 st.MeanAbsCorrection=float64(st.SumAbsCorrection)/float64(st.Corrections)
}
