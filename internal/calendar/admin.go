package calendar

import (
 "fmt"
 "encoding/json"
 "html/template"
 "net/http"
 "strconv"
 "arkadia-bot/internal/accounts"
 "arkadia-bot/internal/ui"
)
type solarRow struct{
 Day,Light,Dark,Lpin,Dpin int
 Date,Season,Linfo,Dinfo string
}
func (b boundary) info()string{
 h,n:=b.best()
 if n==0{return "Brak pomiaru"}
 total:=0
 for _,c:=range b.Samples{total+=c}
 return fmt.Sprintf("%02d:00 · %d/%d",h,n,total)
}
func(s *Service) adminSolar(w http.ResponseWriter,r *http.Request){
 u,ok:=accounts.Principal(r)
 if !ok||!u.Admin{http.Error(w,"Forbidden",403);return}
 w.Header().Set("Cache-Control","no-store")
 d:=r.URL.Query().Get("domain")
 if d==""{d="ishtar"}
 days:=int(yearSeconds(d)/daySeconds)
 if days==0{http.Error(w,"Nieznana domena",400);return}
 if r.Method=="POST"{
  day,e1:=strconv.Atoi(r.PostForm.Get("day"))
  l,e2:=strconv.Atoi(r.PostForm.Get("light"))
  h,e3:=strconv.Atoi(r.PostForm.Get("dark"))
  if e1!=nil||e2!=nil||e3!=nil||day<1||day>days||l<0||l>23||h<0||h>23{http.Error(w,"Błędny dzień lub godzina",400);return}
  s.mu.Lock()
  defer s.mu.Unlock()
  row:=s.table[d][day]
  row.Light.Pin=l;row.Dark.Pin=h
  p,_:=locate(d,day)
  if !validHours(row.Light.value(p.Dawn+1),row.Dark.value(p.Dusk+1)){
   http.Error(w,"Noc musi rozpocząć się przynajmniej dwie godziny po początku dnia.",400);return
  }
  if err:=s.putRecord(d,day,row);err!=nil{http.Error(w,"Błąd zapisu tabeli",500);return}
  if r.Header.Get("X-Arkadia-Live")=="1"{
   light,dark:=s.hours(d,day)
   w.Header().Set("Content-Type","application/json")
   _=json.NewEncoder(w).Encode(solarRow{Day:day,Light:light,Dark:dark,Linfo:row.Light.info(),Dinfo:row.Dark.info()})
   return
  }
  http.Redirect(w,r,fmt.Sprintf("/admin/calendar?domain=%s&saved=%d#d%d",d,day,day),303);return
 }
 if r.Method!="GET"{http.Error(w,"GET lub POST",405);return}
 saved,_:=strconv.Atoi(r.URL.Query().Get("saved"))
 data:=struct{Menu template.HTML;Domain,CSRF string; Rows []solarRow;Hours []int;Count,Total,Saved,Today int}{Menu:ui.Menu(r),Domain:d,CSRF:accounts.CSRF(r),Saved:saved,Total:days*2}
 for i:=1;i<=23;i++{data.Hours=append(data.Hours,i)}
 s.mu.Lock()
 if a,ok:=s.clocks[d];ok{data.Today=int(a.phase(s.now().Unix(),yearSeconds(d))/daySeconds)+1}
 for i:=1;i<=days;i++{
  row:=s.table[d][i];l,h:=s.hours(d,i)
  if _,n:=row.Light.best();n>0{data.Count++}
  if _,n:=row.Dark.best();n>0{data.Count++}
  data.Rows=append(data.Rows,solarRow{i,l,h,row.Light.Pin,row.Dark.Pin,dateLabel(d,i),season(d,i),row.Light.info(),row.Dark.info()})
 }
 s.mu.Unlock()
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 _=solarPage.Execute(w,data)
}
var solarPage=template.Must(template.New("solar").Funcs(template.FuncMap{"before":func(h int)int{return h-1}}).Parse(`<!doctype html><html lang="pl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Pory dnia — Arkadia Bot</title><link rel="stylesheet" href="/ui/ui.css"><link rel="stylesheet" href="/ui/menu.css"><style>
.solar{overflow:auto;max-height:70vh}.solar th{position:sticky;top:0;background:#1a293b;color:#fff;z-index:1}.solar td,.solar th{padding:9px;white-space:nowrap;font-variant-numeric:tabular-nums}.solar tr{scroll-margin-top:70px}.solar tr:target,.solar tr:hover{background:#52789933}.solar small{display:block;opacity:.82}.solar select{width:auto}.solar [role=status]{max-width:180px;white-space:normal}.solar td:first-child{position:sticky;left:0;background:#1a293b;color:#fff}.solar table{width:100%}.solar form{display:flex;align-items:center;gap:6px;margin:0}.solar [hidden]{display:none}.solar td:nth-child(3),.solar td:nth-child(5){font-weight:700}.tools{display:flex;gap:16px;flex-wrap:wrap;align-items:center}.tools input{width:min(100%,260px)}.tools [aria-current]{font-weight:bold;text-decoration:underline}
</style></head><body><main>{{.Menu}}<h1>Pory dnia</h1>
<div class="tools"><a href="?domain=ishtar" {{if eq .Domain "ishtar"}}aria-current="page"{{end}}>Ishtar</a><a href="?domain=imperium" {{if eq .Domain "imperium"}}aria-current="page"{{end}}>Imperium</a>{{if .Today}}<a href="#d{{.Today}}">Dzisiaj</a>{{end}}<input type="search" id="filter" placeholder="Szukaj daty lub pory roku" aria-label="Filtr dat i pór roku"><span>GMCP · {{.Count}} / {{.Total}} przejść z pomiarem</span></div>
<p>Godziny IG. Wschód i zmierzch zaczynają się godzinę przed zmianą jasności. Noc trwa do początku dnia w kolejnym wierszu.</p>
<p>Auto wybiera najczęściej zaobserwowaną godzinę, a przy braku pomiarów korzysta z tabeli sezonowej. Pod godziną widać wynik GMCP i liczbę zgodnych pomiarów ze wszystkich. Ręczne ustawienia mają pierwszeństwo.</p>
<div class="solar"><table><thead><tr><th>Data</th><th>Wschód</th><th>Jasno od</th><th>Zmierzch</th><th>Ciemno od</th><th>Jasno / ciemno</th></tr></thead><tbody>{{range .Rows}}{{$row:=.}}<tr id="d{{.Day}}"><td>{{.Date}}<small>{{.Season}} · dzień {{.Day}}</small></td><td>{{printf "%02d:00" (before .Light)}}</td><td>{{printf "%02d:00" .Light}}<small>GMCP · {{.Linfo}}</small></td><td>{{printf "%02d:00" (before .Dark)}}</td><td>{{printf "%02d:00" .Dark}}<small>GMCP · {{.Dinfo}}</small></td><td>
<form method="post" action="/admin/calendar?domain={{$.Domain}}"><input type="hidden" name="csrf" value="{{$.CSRF}}"><input type="hidden" name="day" value="{{.Day}}">
<select name="light" aria-label="Jasno od, {{.Date}}"><option value="0">Auto</option>{{range $.Hours}}<option value="{{.}}" {{if eq . $row.Lpin}}selected{{end}}>{{printf "%02d:00" .}}</option>{{end}}</select>
<select name="dark" aria-label="Ciemno od, {{.Date}}"><option value="0">Auto</option>{{range $.Hours}}<option value="{{.}}" {{if eq . $row.Dpin}}selected{{end}}>{{printf "%02d:00" .}}</option>{{end}}</select>
<button>Zapisz</button><span role="status">{{if eq $.Saved .Day}}Zapisano{{end}}</span></form></td></tr>{{end}}</tbody></table></div></main><script src="/ui/ui.js" defer></script><script>
const f=document.querySelector('#filter');function filter(){for(const row of document.querySelectorAll('.solar tbody tr'))row.hidden=!row.cells[0].textContent.toLowerCase().includes(f.value.trim().toLowerCase())}
f.oninput=filter;document.querySelector('.tools a[href^="#"]')?.addEventListener('click',()=>{f.value='';filter()});
const table=document.querySelector('.solar');
table.addEventListener('change',e=>{if(e.target.form)e.target.form.querySelector('[role=status]').textContent='Niezapisane'});
table.addEventListener('submit',async e=>{
 e.preventDefault();
 const form=e.target, row=form.closest('tr'), status=form.querySelector('[role=status]');
 const body=new URLSearchParams(new FormData(form));
 for(const field of form.elements)field.disabled=true;
 status.textContent='Zapisywanie…';
 try{
  const res=await fetch(form.action,{method:'POST',headers:{'X-Arkadia-Live':'1'},body});
  if(res.redirected){location.assign(res.url);return}
  if(!res.ok){status.textContent=(await res.text()).slice(0,180);return}
  const data=await res.json(), hour=n=>String(n).padStart(2,'0')+':00';
  row.cells[1].textContent=hour(data.Light-1);
  row.cells[2].firstChild.nodeValue=hour(data.Light);
  row.cells[2].querySelector('small').textContent='GMCP · '+data.Linfo;
  row.cells[3].textContent=hour(data.Dark-1);
  row.cells[4].firstChild.nodeValue=hour(data.Dark);
  row.cells[4].querySelector('small').textContent='GMCP · '+data.Dinfo;
  status.textContent='Zapisano';
 }catch{status.textContent='Nie potwierdzono zapisu. Sprawdź połączenie.'}
 finally{for(const field of form.elements)field.disabled=false}
});
</script></body></html>`))
