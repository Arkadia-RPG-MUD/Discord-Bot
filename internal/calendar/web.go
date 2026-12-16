package calendar
import(
 "encoding/json"
 "html/template"
 "net/http"
 "arkadia-bot/internal/ui"
 "arkadia-bot/internal/accounts"
)
func (s *Service) Register(m *http.ServeMux) {
 m.HandleFunc("/calendar",s.web)
 m.HandleFunc("/calendar/status",s.status)
 m.HandleFunc("/calendar/reset",s.reset)
}
func(s *Service) reset(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"POST required",405);return}
 u,ok:=accounts.Principal(r);if !ok||!u.Admin{http.Error(w,"Forbidden",403);return}
 d:=r.PostForm.Get("domain");if yearSeconds(d)==0{http.Error(w,"Invalid domain",400);return}
 s.mu.Lock();defer s.mu.Unlock()
 next:=map[string]Anchor{};for k,v:=range s.clocks{if k!=d{next[k]=v}}
 if e:=accounts.AtomicJSON(s.path,next);e!=nil{http.Error(w,"Nie udało się zapisać kalendarza",500);return}
 s.clocks=next;delete(s.candidates,d);http.Redirect(w,r,"/calendar",303)
}
func(s *Service) status(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{http.Error(w,"GET required",405);return}
 w.Header().Set("Content-Type","application/json; charset=utf-8");w.Header().Set("Cache-Control","no-store")
 _=json.NewEncoder(w).Encode(s.Views())
}
var page=template.Must(template.New("calendar").Funcs(template.FuncMap{"status":StatusLabel}).Parse(`<!doctype html><html lang="pl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Kalendarz — Arkadia Bot</title><link rel="stylesheet" href="/ui/ui.css"><link rel="stylesheet" href="/ui/menu.css"><style>
.calendar-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,360px),1fr));gap:16px}.calendar-grid section{min-width:0;margin:0}.clock{font-size:clamp(1.7rem,5vw,2.4rem);font-weight:700;font-variant-numeric:tabular-nums;line-height:1.2}.clock-date{font-size:1rem;margin:5px 0}.calendar-grid td,.calendar-grid th{padding:9px 7px;text-align:left;white-space:normal}.calendar-grid td:last-child{white-space:nowrap;font-variant-numeric:tabular-nums}.calendar-grid tr.active td{color:#69d998}.calendar-grid table{width:100%;min-width:0}.calendar-grid .note{overflow-wrap:anywhere;min-height:1.4em}.sync-meta{font-size:0.85rem;opacity:.8}.calendar-grid .table-wrap{overflow-x:auto}.cal-top{display:flex;flex-wrap:wrap;align-items:baseline;justify-content:space-between;gap:12px}
</style></head><body><main>{{.Menu}}<div class="cal-top"><h1>Kalendarz</h1><a href="/calendar">Odśwież</a></div><p>Jeden zegar na domenę. Terminy rzeczywiste w strefie {{.Zone}}.</p><div class="calendar-grid">{{range .Views}}<section data-domain="{{.Domain}}"><div class="cal-top"><h2>{{if eq .Domain "ishtar"}}Ishtar{{else}}Imperium{{end}}</h2><span class="pill {{if eq .Status "locked"}}ok{{else}}warn{{end}}" data-status>{{status .Status}}</span></div><div class="clock" data-clock>{{if .Hour}}{{.Hour}}{{else}}--:--{{end}}</div><div class="clock-date" data-date>{{.Date}}</div><p class="sync-meta" data-sync>Ostatni pomiar: {{if .Checked}}<time data-epoch="{{.Checked}}">{{.Checked}}</time>{{else}}brak{{end}}</p><p class="note" data-note>{{.Note}}</p><div class="table-wrap"><table><thead><tr><th>Święto</th><th>Data w grze</th><th>Termin RL</th><th>Pozostało</th></tr></thead><tbody data-events>{{range .Events}}<tr{{if .Active}} class="active"{{end}}><td>{{.Name}}</td><td>{{.Date}}</td><td>{{.Local}}</td><td>{{.Remaining}}</td></tr>{{else}}<tr><td colspan="4">Oczekiwanie na synchronizację</td></tr>{{end}}</tbody></table></div>{{if $.Admin}}<details><summary>Administracja zegarem</summary><form method="post" action="/calendar/reset" data-confirm="Usunąć wspólną kotwicę tej domeny? Wymagana będzie nowa obserwacja."><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="domain" value="{{.Domain}}"><button class="danger" type="submit">Resetuj kotwicę</button></form></details>{{end}}</section>{{end}}</div><p class="sync-meta" role="status" id="calendar-error"></p></main><script src="/ui/ui.js" defer></script>
<script>
const labels={waiting:"Brak synchronizacji",approximate:"Przybliżony",locked:"LOCK",conflict:"Rozbieżność",stale:"Nieaktualny"};
const err=document.getElementById("calendar-error");
function dateTime(epoch){return new Date(epoch*1000).toLocaleString("pl-PL",{timeZone:{{.Zone}},dateStyle:"short",timeStyle:"short"})}
document.querySelectorAll("time[data-epoch]").forEach(t=>{t.textContent=dateTime(Number(t.dataset.epoch))});
function render(v){
 const el=document.querySelector('[data-domain="'+v.domain+'"]');if(!el)return;
 const status=el.querySelector("[data-status]");status.textContent=labels[v.status]||v.status;status.className="pill "+(v.status==="locked"?"ok":"warn");
 el.querySelector("[data-clock]").textContent=v.hour||"--:--";el.querySelector("[data-date]").textContent=v.date||"";
 el.querySelector("[data-sync]").textContent=v.checked_at?"Ostatni pomiar: "+dateTime(v.checked_at)+" · dokładność ±"+v.uncertainty_seconds+" s RL":"Ostatni pomiar: brak";
 el.querySelector("[data-note]").textContent=v.note||"";
 const rows=el.querySelector("[data-events]");rows.replaceChildren();
 if(!v.events.length){const tr=rows.insertRow();const td=tr.insertCell();td.colSpan=4;td.textContent="Oczekiwanie na synchronizację";}
 v.events.forEach(e=>{const tr=rows.insertRow();if(e.active)tr.className="active";[e.name,e.date,e.local,e.remaining].forEach(t=>tr.insertCell().textContent=t);});
}
async function refresh(){try{const r=await fetch("/calendar/status",{cache:"no-store",redirect:"error",credentials:"same-origin"});if(!r.ok)throw Error("HTTP "+r.status);const data=await r.json();data.forEach(render);err.textContent="";}catch(e){err.textContent="Nie udało się odświeżyć kalendarza. Wyświetlane dane mogą być nieaktualne.";}finally{setTimeout(refresh,10000);}}refresh();
</script></body></html>`))
func(s *Service) web(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{http.Error(w,"GET required",405);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 u,_:=accounts.Principal(r)
 _=page.Execute(w,struct{Menu template.HTML; Views []View; Zone string; Admin bool; CSRF string}{ui.Menu(r),s.Views(),s.zone.String(),u.Admin,accounts.CSRF(r)})
}
func StatusLabel(st string)string{switch st{case "locked":return "LOCK";case "approximate":return "Przybliżony";case "conflict":return "Rozbieżność";case "stale":return "Nieaktualny";default:return "Brak synchronizacji"}}
