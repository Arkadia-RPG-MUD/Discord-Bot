package calendar
import(
 _ "embed"
 "encoding/json"
 "html/template"
 "net/http"
 "time"
 "arkadia-bot/internal/ui"
 "arkadia-bot/internal/accounts"
)
//go:embed calendar.js
var calendarJS []byte

//go:embed world.html
var worldHTML string

func worldDate(zone *time.Location,at int64)string{
 if at==0{return "—"}
 return time.Unix(at,0).In(zone).Format("02.01.2006, 15:04:05")
}

func (s *Service) Register(m *http.ServeMux) {
 m.HandleFunc("/admin/calendar",s.adminSolar)
 m.HandleFunc("/admin/calendar/holidays.js",holidayScript)
 m.HandleFunc("/calendar",s.web)
 m.HandleFunc("/calendar/status",s.status)
 m.HandleFunc("/calendar/calendar.js",calendarScript)
 m.HandleFunc("/calendar/reset",s.reset)
}
func(s *Service) reset(w http.ResponseWriter,r *http.Request){
 if r.Method!="POST"{http.Error(w,"POST required",405);return}
 u,ok:=accounts.Principal(r);if !ok||!u.Admin{http.Error(w,"Forbidden",403);return}
 d:=r.PostForm.Get("domain");if yearSeconds(d)==0{http.Error(w,"Invalid domain",400);return}
 s.mu.Lock();defer s.mu.Unlock()
 next:=map[string]Anchor{};for k,v:=range s.clocks{if k!=d{next[k]=v}}
 if e:=accounts.AtomicJSON(s.path,next);e!=nil{http.Error(w,"Nie udało się zapisać kalendarza",500);return}
 s.clocks=next;delete(s.sky,d);delete(s.pending,d);http.Redirect(w,r,"/calendar",303)
}
func(s *Service) status(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{http.Error(w,"GET required",405);return}
 w.Header().Set("Content-Type","application/json; charset=utf-8");w.Header().Set("Cache-Control","no-store")
 _=json.NewEncoder(w).Encode(s.views(true))
}
func calendarScript(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{http.Error(w,"GET required",405);return}
 w.Header().Set("Content-Type","application/javascript; charset=utf-8")
 w.Header().Set("Cache-Control","no-cache")
 _,_=w.Write(calendarJS)
}
var page=template.Must(template.New("calendar").Funcs(template.FuncMap{"status":StatusLabel,"date":worldDate}).Parse(worldHTML+`<!doctype html><html lang="pl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Kalendarz — Arkadia Bot</title><link rel="stylesheet" href="/ui/ui.css"><link rel="stylesheet" href="/ui/menu.css"><style>
.calendar-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,360px),1fr));gap:16px}.calendar-grid section{min-width:0;margin:0}.clock{font-size:clamp(1.7rem,5vw,2.4rem);font-weight:700;font-variant-numeric:tabular-nums;line-height:1.2}.clock-date{font-size:1rem;margin:5px 0}.calendar-grid td,.calendar-grid th{padding:9px 7px;text-align:left;white-space:normal}.calendar-grid td:last-child{white-space:nowrap;font-variant-numeric:tabular-nums}.calendar-grid tr.active td{color:#69d998}.calendar-grid table{width:100%;min-width:0}.calendar-grid .note{overflow-wrap:anywhere;min-height:1.4em}.sync-meta{font-size:0.85rem;opacity:.8}.calendar-grid .table-wrap{overflow-x:auto}.cal-top{display:flex;flex-wrap:wrap;align-items:baseline;justify-content:space-between;gap:12px}
.solar-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;margin:12px 0}.solar-card{padding:10px 12px;border:1px solid var(--border,#364154);border-radius:8px;background:rgba(127,127,127,.06)}.solar-card strong,.solar-card small{display:block}.solar-card .solar-hour{font-size:1.2rem;font-weight:650;font-variant-numeric:tabular-nums}.solar-card [data-solar-left]{font-variant-numeric:tabular-nums;color:#e3ba76}.calendar-stats{display:grid;grid-template-columns:1fr auto;gap:6px 12px;margin:12px 0;font-size:.86rem}.calendar-stats dt,.calendar-stats dd{margin:0}.calendar-stats dd{text-align:right;font-variant-numeric:tabular-nums}.calendar-grid summary{cursor:pointer;padding:8px 0}
{{template "worldCSS"}}
</style></head><body><main data-calendar-zone="{{.Zone}}" data-calendar-initial="{{.Initial}}">{{.Menu}}<div class="cal-top"><h1>Kalendarz</h1><button type="button" id="calendar-sync">Synchronizuj</button></div><p>Jeden zegar na domenę. Terminy rzeczywiste w strefie {{.Zone}}.</p>{{template "world" .}}<div class="calendar-grid">{{range .Views}}<section data-domain="{{.Domain}}"><div class="cal-top"><h2>{{if eq .Domain "ishtar"}}Ishtar{{else}}Imperium{{end}}</h2><span class="pill {{if eq .Status "locked"}}ok{{else}}warn{{end}}" data-status>{{status .Status}}</span></div><div class="clock" data-clock>{{if .Hour}}{{.Hour}}{{else}}--:--{{end}}</div><div class="clock-date" data-date>{{.Date}}</div><strong data-season>{{.Season}}</strong><p class="sync-meta" data-daylight>{{if .Daylight}}{{.Part}} · {{if eq .Daylight "day"}}jasno{{else}}ciemno{{end}} ({{if eq .DaylightSource "gmcp"}}GMCP{{else}}prognoza{{end}}){{else}}Brak danych{{end}}</p><p class="sync-meta" data-sync>Ostatni pomiar: {{if .Checked}}<time data-epoch="{{.Checked}}">{{.Checked}}</time>{{else}}brak{{end}}</p><p class="sync-meta" data-edge>{{if .EdgeAt}}Ostatnie GMCP: <time data-epoch="{{.EdgeAt}}">{{.EdgeAt}}</time>{{end}}</p><p class="note" data-note>{{.Note}}</p><div class="solar-grid">
<div class="solar-card" data-solar="light"><strong>Jasno od</strong><span class="solar-hour" data-solar-hour>{{with .Solar}}{{.Light.Hour}} IG{{else}}--:--{{end}}</span><small data-solar-date>{{with .Solar}}{{.Light.Date}} · {{.Light.Local}} RL{{else}}Brak danych{{end}}</small><small data-solar-left>{{with .Solar}}za {{.Light.Remaining}}{{end}}</small></div>
<div class="solar-card" data-solar="dark"><strong>Ciemno od</strong><span class="solar-hour" data-solar-hour>{{with .Solar}}{{.Dark.Hour}} IG{{else}}--:--{{end}}</span><small data-solar-date>{{with .Solar}}{{.Dark.Date}} · {{.Dark.Local}} RL{{else}}Brak danych{{end}}</small><small data-solar-left>{{with .Solar}}za {{.Dark.Remaining}}{{end}}</small></div>
<div class="solar-card" data-solar="dawn"><strong>Wschód słońca</strong><span class="solar-hour" data-solar-hour>{{with .Solar}}{{.Dawn.Hour}} IG{{else}}--:--{{end}}</span><small data-solar-date>{{with .Solar}}{{.Dawn.Date}} · {{.Dawn.Local}} RL{{else}}Brak danych{{end}}</small><small data-solar-left>{{with .Solar}}za {{.Dawn.Remaining}}{{end}}</small></div>
<div class="solar-card" data-solar="dusk"><strong>Zmierzch</strong><span class="solar-hour" data-solar-hour>{{with .Solar}}{{.Dusk.Hour}} IG{{else}}--:--{{end}}</span><small data-solar-date>{{with .Solar}}{{.Dusk.Date}} · {{.Dusk.Local}} RL{{else}}Brak danych{{end}}</small><small data-solar-left>{{with .Solar}}za {{.Dusk.Remaining}}{{end}}</small></div>
</div><div class="table-wrap"><table><thead><tr><th>Święto</th><th>Data w grze</th><th>Termin RL</th><th>Pozostało</th></tr></thead><tbody data-events>{{range .Events}}<tr{{if .Active}} class="active"{{end}}><td>{{.Name}}</td><td>{{.Date}}</td><td>{{.Local}}</td><td>{{.Remaining}}</td></tr>{{else}}<tr><td colspan="4">Oczekiwanie na synchronizację</td></tr>{{end}}</tbody></table></div>
<details><summary>Statystyki synchronizacji</summary><p class="sync-meta" data-stats-since>{{if .Stats.Since}}Od <time data-epoch="{{.Stats.Since}}">{{.Stats.Since}}</time>{{else}}Jeszcze nie zebrano pomiarów{{end}}</p><dl class="calendar-stats">
<dt>Obserwacje / czas / GMCP</dt><dd data-stat="observations">{{.Stats.Observations}} / {{.Stats.Dates}} / {{.Stats.GMCP}}</dd>
<dt>Przyjęte / duplikaty</dt><dd data-stat="accepted">{{.Stats.Accepted}} / {{.Stats.Duplicates}}</dd>
<dt>Oczekujące / odrzucone</dt><dd data-stat="rejected">{{.Stats.Pending}} / {{.Stats.Rejected}}</dd>
<dt>Rozbieżności / rekalibracje</dt><dd data-stat="conflicts">{{.Stats.Conflicts}} / {{.Stats.Recalibrations}}</dd>
<dt>Rozbieżności: godzina / data</dt><dd data-stat="mismatches">{{.Stats.HourMismatch}} / {{.Stats.DateMismatch}}</dd>
<dt>Niejednoznaczne święta</dt><dd data-stat="holiday-ambiguity">{{.Stats.HolidayAmbiguity}}</dd>
<dt>Czas ciągłej synchronizacji (LOCK/HOLDOVER)</dt><dd data-stat="lock-uptime">{{.LockUptime}} s RL</dd>
<dt>LOCK: jasno / ciemno</dt><dd data-stat="locks">{{.Stats.DawnLocks}} / {{.Stats.DuskLocks}}</dd>
<dt>Ostatni nowy LOCK</dt><dd data-stat="last-lock">{{if .Stats.LastLock}}<time data-epoch="{{.Stats.LastLock}}">{{.Stats.LastLock}}</time>{{else}}—{{end}}</dd>
<dt>Korekty zegara</dt><dd data-stat="corrections">{{.Stats.Corrections}}</dd>
<dt>Ostatnia / średnia bezwzgl. / maks.</dt><dd data-stat="drift">{{if .Stats.Corrections}}{{printf "%+d" .Stats.LastCorrection}} / {{printf "%.1f" .Stats.MeanAbsCorrection}} / {{.Stats.MaxAbsCorrection}} s RL{{else}}—{{end}}</dd>
</dl></details>{{if $.Admin}}<details><summary>Administracja zegarem</summary><form method="post" action="/calendar/reset" data-confirm="Usunąć wspólną kotwicę tej domeny? Wymagana będzie nowa obserwacja."><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="domain" value="{{.Domain}}"><button class="danger" type="submit">Resetuj kotwicę</button></form></details>{{end}}</section>{{end}}</div><p class="sync-meta" role="status" id="calendar-error"></p></main><script src="/ui/ui.js" defer></script>
<script src="/calendar/calendar.js" defer></script></body></html>`))
func(s *Service) web(w http.ResponseWriter,r *http.Request){
 if r.Method!="GET"{http.Error(w,"GET required",405);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 u,_:=accounts.Principal(r)
 views:=s.views(true)
 initial,_:=json.Marshal(views)
 // The escaped JSON attribute is a fallback sample for the first local tick;
 // fetch /calendar/status immediately to refine it and compensate network RTT.
 _=page.Execute(w,struct{Menu template.HTML; Views []View; Zone string; Admin bool; CSRF, Initial string; Location *time.Location}{ui.Menu(r),views,s.zone.String(),u.Admin,accounts.CSRF(r),string(initial),s.zone})
}
func StatusLabel(st string)string{switch st{case "holdover":return "HOLDOVER";case "desync":return "DESYNC";case "locked":return "LOCK";case "approximate":return "Przybliżony";case "conflict":return "Rozbieżność";case "stale":return "Nieaktualny";default:return "Brak synchronizacji"}}
