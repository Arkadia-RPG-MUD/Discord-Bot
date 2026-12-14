'use strict';
const $=id=>document.getElementById(id), ns='http://www.w3.org/2000/svg';
const svg=$('map'), area=$('area'), level=$('level');
let areas=[], players=[], rooms=new Map(), selected='', current='', generation=0, box=[0,0,100,100], drag=null, revision=null;
const SCALE=24;
const el=(tag,attrs={})=>{const n=document.createElementNS(ns,tag);for(const [k,v] of Object.entries(attrs))n.setAttribute(k,String(v));return n;};
const xy=r=>[r.x*SCALE,-r.y*SCALE];
function view(){svg.setAttribute('viewBox',box.join(' '));}
function fit(){if(!rooms.size)return;let minX=Infinity,minY=Infinity,maxX=-Infinity,maxY=-Infinity;for(const r of rooms.values()){const [x,y]=xy(r);minX=Math.min(minX,x);maxX=Math.max(maxX,x);minY=Math.min(minY,y);maxY=Math.max(maxY,y);}box=[minX-30,minY-30,Math.max(90,maxX-minX+60),Math.max(90,maxY-minY+60)];view();}
async function get(path){const r=await fetch(path,{cache:'no-store',credentials:'same-origin'});if(!r.ok)throw Error('HTTP '+r.status);return r.json();}
function opts(select,values){select.replaceChildren(...values.map(([id,label])=>new Option(label,id)));}
function levels(z){const a=areas.find(x=>x.id===Number(area.value));opts(level,(a?.levels||[]).map(x=>[x,String(x)]));if(a?.levels.includes(z))level.value=String(z);else if(a?.levels.includes(0))level.value='0';}
function roomDetail(r){$('detail').replaceChildren(document.createTextNode(`${r.name||'Lokacja'} · ID ${r.id} · `));const a=document.createElement('a');a.textContent='Mapa Delwinga';a.href='https://delwing.github.io/arkadia-mapa/?loc='+encodeURIComponent(r.id);a.target='_blank';a.rel='noopener noreferrer';$('detail').append(a);}
function draw(){const g=$('rooms');g.replaceChildren();const frag=document.createDocumentFragment(), seen=new Set();for(const r of rooms.values()){const [x,y]=xy(r);for(const id of r.exits||[]){const to=rooms.get(id);if(!to)continue;const key=[r.id,id].sort((a,b)=>a-b).join(':');if(seen.has(key))continue;seen.add(key);const [x2,y2]=xy(to);frag.append(el('line',{x1:x,y1:y,x2,y2,class:'edge'}));}}for(const r of rooms.values()){const [x,y]=xy(r), n=el('rect',{x:x-6,y:y-6,width:12,height:12,rx:2,class:'room'});const title=el('title');title.textContent=`${r.id} ${r.name}`;n.append(title);n.addEventListener('click',()=>roomDetail(r));frag.append(n);}g.append(frag);fit();}
function markers(){const g=$('markers');g.replaceChildren();const groups=new Map();for(const p of players){const r=rooms.get(p.room_id);if(!r)continue;if(!groups.has(r.id))groups.set(r.id,[]);groups.get(r.id).push(p);}for(const [id,ps] of groups){const r=rooms.get(id),[x,y]=xy(r);const c=el('circle',{cx:x,cy:y,r:9,class:'marker'+(ps.some(p=>p.name===selected)?' selected':'')});const t=el('title');t.textContent=ps.map(p=>p.name).join(', ');c.append(t);c.addEventListener('click',()=>roomDetail(r));const label=el('text',{x:x+12,y:y-8,class:'label'});label.textContent=ps.map(p=>p.name).join(', ');g.append(c,label);}}
async function load(a,z){const key=a+':'+z;if(key===current)return;const ticket=++generation;current=key;$('map-status').textContent='Wczytywanie mapy...';rooms.clear();$('rooms').replaceChildren();$('markers').replaceChildren();try{const data=await get(`/api/v1/map/rooms?area=${a}&z=${z}`);if(ticket!==generation)return;rooms=new Map(data.map(r=>[r.id,r]));draw();markers();$('map-status').textContent='Lokacje na poziomie: '+rooms.size;}catch(e){if(ticket===generation){current='';$('map-status').textContent='Nie można wczytać mapy: '+e.message;}}}
async function focus(p){if(!p)return;if(Number(area.value)!==p.area||Number(level.value)!==p.z||!current){area.value=String(p.area);levels(p.z);await load(p.area,p.z);}const r=rooms.get(p.room_id);if(r){const [x,y]=xy(r);box[0]=x-box[2]/2;box[1]=y-box[3]/2;view();roomDetail(r);}markers();}
function list(){const root=$('players');root.replaceChildren();$('count').textContent=String(players.length);for(const p of players){const d=document.createElement('div');d.className='player';const b=document.createElement('button');b.textContent=p.name;b.className=p.name===selected?'selected':'';b.onclick=()=>{selected=p.name;$('follow').checked=true;list();focus(p);};const sub=document.createElement('small');sub.textContent=`${areas.find(a=>a.id===p.area)?.name||p.area} · #${p.room_id} · z=${p.z}`;const link=document.createElement('a');link.textContent='Otwórz lokację';link.href='https://delwing.github.io/arkadia-mapa/?loc='+encodeURIComponent(p.room_id);link.target='_blank';link.rel='noopener noreferrer';d.append(b,sub,link);root.append(d);}}
async function tick(){try{await mapStatus();const prev=players.find(p=>p.name===selected);players=await get('/api/v1/map/players');$('status').className='';$('status').textContent='Aktualizacja: '+new Date().toLocaleTimeString('pl-PL');if(!selected&&players.length){selected=players[0].name;if($('follow').checked)await focus(players[0]);}const p=players.find(x=>x.name===selected);if(p&&$('follow').checked&&(!prev||prev.room_id!==p.room_id||prev.area!==p.area||prev.z!==p.z||!current))await focus(p);list();markers();}catch(e){players=[];list();markers();$('status').className='error';$('status').textContent='Brak aktualnych danych: '+e.message;}finally{setTimeout(tick,2000);}}
area.onchange=()=>{$('follow').checked=false;levels();load(Number(area.value),Number(level.value));};level.onchange=()=>{$('follow').checked=false;load(Number(area.value),Number(level.value));};$('follow').onchange=()=>{if($('follow').checked)focus(players.find(p=>p.name===selected));};$('fit').onclick=()=>{if(!current&&area.value!==''&&level.value!=='')load(Number(area.value),Number(level.value));else fit();};
function zoom(f){const [x,y,w,h]=box;const nw=Math.max(15,Math.min(w*f,100000000));const ratio=nw/w;box=[x+(w-nw)/2,y+(h-h*ratio)/2,nw,h*ratio];view();}
$('plus').onclick=()=>zoom(.75);$('minus').onclick=()=>zoom(1.33);svg.addEventListener('wheel',e=>{e.preventDefault();zoom(e.deltaY>0?1.15:.87);},{passive:false});svg.addEventListener('pointerdown',e=>{if(e.button!==0||e.target.closest('.room,.marker'))return;drag=[e.clientX,e.clientY,...box];svg.setPointerCapture(e.pointerId);});svg.addEventListener('pointermove',e=>{if(!drag)return;const s=Math.max(box[2]/svg.clientWidth,box[3]/svg.clientHeight);box[0]=drag[2]-(e.clientX-drag[0])*s;box[1]=drag[3]-(e.clientY-drag[1])*s;view();});svg.addEventListener('pointerup',()=>drag=null);svg.addEventListener('pointercancel',()=>drag=null);
async function mapStatus(){
 const info=await get('/api/v1/map/status');
 const label=info.source?'Mapa Delwinga · '+info.source.tag:(info.rooms?'Mapa lokalna (eksport)':'Brak mapy');
 $('map-version').textContent=label+' · '+info.rooms+' lokacji / '+info.areas+' stref';
 $('update-status').textContent=info.message||(info.auto_update?'Automatyczne sprawdzanie przy starcie włączone.':'Automatyczne sprawdzanie wyłączone.');
 $('update-status').className=info.failed?'error':'';
 const checked=new Date(info.checked_at);
 $('map-checked').textContent=checked.getUTCFullYear()>2000?'Ostatnie sprawdzenie: '+checked.toLocaleString('pl-PL'):'';
 $('update-map').disabled=info.busy;
 if(info.revision!==revision){
  const oldArea=area.value,oldLevel=Number(level.value);
  areas=await get('/api/v1/map/areas');
  opts(area,areas.map(a=>[a.id,a.name]));
  if(areas.some(a=>String(a.id)===oldArea))area.value=oldArea;
  levels(oldLevel);current='';generation++;
  rooms.clear();$('rooms').replaceChildren();$('markers').replaceChildren();
  if(areas.length){
   const p=players.find(p=>p.name===selected);
   // Refocus after the new player snapshot, because a map update can move rooms.
   if(p&&$('follow').checked&&areas.some(a=>a.id===p.area)){area.value=String(p.area);levels(p.z);}
   await load(Number(area.value),Number(level.value));
  }else $('map-status').textContent='Brak mapy. Administrator może pobrać ją z GitHuba.';
  if(current||!areas.length)revision=info.revision;
 }
}
$('update-map').onclick=async()=>{
 $('update-map').disabled=true;
 try{
  const r=await fetch('/radar/admin/update',{method:'POST',credentials:'same-origin',headers:{'X-Arkadia-Map-Update':'1'}});
  if(r.status!==202&&r.status!==409)throw Error('HTTP '+r.status);
  $('update-status').textContent='Aktualizacja zlecona...';
 }catch(e){$('update-status').textContent='Nie można rozpocząć aktualizacji: '+e.message;$('update-map').disabled=false;}
};
tick();
