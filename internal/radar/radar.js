'use strict';
const $ = id => document.getElementById(id);
let renderer, reader, overlay, modules, loadedHash = '', failedHash = '', selected = '', players = [], areas = [], lastFollowRoom = 0;
let busy = false, loadingMap = false;
const palette = ['#ffd166','#5eead4','#93c5fd','#f9a8d4','#c4b5fd','#fb923c','#bef264'];
function color(name) { let hash=0; for(const c of name) hash=(Math.imul(hash,31)+c.codePointAt(0))>>>0; return palette[hash%palette.length]; }
async function request(path, init={}) {
 const r=await fetch(path,{cache:'no-store',credentials:'same-origin',...init});
 if(r.redirected && new URL(r.url, location.href).pathname==='/login'){
  location.assign('/login');throw Error('Sesja wygasła');
 }
 if(!r.ok) throw Error(`HTTP ${r.status}`); return r;
}
async function get(path) { return (await request(path)).json(); }
// Keep the renderer mounted when switching screen modes. A fixed-position
// workspace is also usable on browsers that reject/omit the Fullscreen API.
function enableFullscreen(workspace,button,refresh){
 let pending=false,expanded=false;
 const siblings=[...document.body.children].filter(el=>el!==workspace);
 const previousInert=new Map();
 function isActive(){return document.fullscreenElement===workspace||expanded;}
 function sync(){
  const active=isActive();
  button.textContent=active?'Zakończ pełny ekran':'Pełny ekran';
  button.setAttribute('aria-pressed',String(active));
  requestAnimationFrame(()=>requestAnimationFrame(refresh));
 }
 function setExpanded(value){
  expanded=value;
  workspace.classList.toggle('is-expanded',value);
  document.body.classList.toggle('radar-expanded',value);
  for(const el of siblings){
   if(value){previousInert.set(el,el.inert);el.inert=true;}
   else if(previousInert.has(el)){el.inert=previousInert.get(el);previousInert.delete(el);}
  }
  sync();
 }
 button.hidden=false;
 button.addEventListener('click',async()=>{
  if(pending)return;pending=true;
  try{
   if(document.fullscreenElement===workspace){
    await document.exitFullscreen();
   }else if(expanded){
    setExpanded(false);
   }else{
    try{
     if(!workspace.requestFullscreen)throw Error('Fullscreen API unavailable');
     await workspace.requestFullscreen();
    }catch{
     if(!document.fullscreenElement)setExpanded(true);
    }
   }
  }catch(e){console.warn('Nie można zmienić trybu pełnoekranowego',e);}
  finally{pending=false;sync();}
 });
 document.addEventListener('fullscreenchange',sync);
 document.addEventListener('keydown',e=>{
  if(e.key==='Escape'&&expanded){setExpanded(false);button.focus();e.preventDefault();}
 });
}
function options(el, values) { el.replaceChildren(...values.map(([id,label])=>new Option(label,id))); }
function areaByID(id) { return areas.find(a=>a.id===Number(id)); }
function levels(z) {
 const a=areaByID($('area').value); if(!a)return;
 options($('level'),a.levels.map(n=>[n,String(n)]));
 if(a.levels.includes(z))$('level').value=String(z);else if(a.levels.includes(0))$('level').value='0';
}
function roomDetail(r) {
 if(!r)return;
 $('room-id').value=String(r.id);
 $('detail').textContent=`${r.name||'Lokacja'} · #${r.id} · ${areaByID(r.area)?.name||r.area} · z=${r.z}`;
}
function showArea(id,z,fit=true) {
 if(!renderer||!areaByID(id)?.levels.includes(z))return;
 $('area').value=String(id);levels(z); renderer.drawArea(id,z);if(fit)renderer.fitArea();overlay?.invalidate();
}
function centerRoom(id,manual=false) {
 const r=reader?.getRoom(id);if(!r)return false;
 if(manual){$('follow').checked=false;lastFollowRoom=0;}
 if(renderer.state.currentArea!==r.area||renderer.state.currentZIndex!==r.z)showArea(r.area,r.z);
 renderer.centerOn(r.id,true);roomDetail(r);return true;
}
// Delwing's MapReader already flips the Mudlet Y coordinate. Use its room data
// for world-space overlays rather than guessing the projection of the canvas.
class RadarOverlay {
 attach(ctx){this.ctx=ctx;}
 detach(){this.ctx=null;}
 invalidate(){this.ctx?.invalidate();}
 render(state){
  const groups=new Map();
  for(const p of players){const r=state.mapReader.getRoom(p.room_id);if(!r||r.area!==state.currentArea||r.z!==state.currentZIndex)continue;
   if(!groups.has(r.id))groups.set(r.id,{r,ps:[]});groups.get(r.id).ps.push(p);}
  const shapes=[];
  for(const {r,ps} of groups.values()){
   const col=ps.some(p=>p.name===selected)?'#65e8c1':color(ps[0].name);
   shapes.push({type:'circle',cx:r.x,cy:r.y,radius:0.43,paint:{fill:'rgba(15,23,42,0.42)',stroke:col,strokeWidth:0.09},layer:'overlay'});
   shapes.push({type:'text',x:r.x+0.48,y:r.y-0.42,text:ps.map(p=>p.name).join(', '),fontSize:0.32,fontFamily:'sans-serif',fontStyle:'bold',fill:col,stroke:'#101721',strokeWidth:0.055,layer:'top'});
  }
  return shapes;
 }
}
async function loadMap(source){
 if(loadingMap||!source?.sha256||source.sha256===loadedHash||source.sha256===failedHash)return;
 loadingMap=true;
 $('map-status').textContent='Wczytywanie oryginalnej mapy DAT...';
 let candidate, next;
 try {
  // Dynamic imports keep the management panel usable even if assets are missing.
  modules ||= await Promise.all([import('mudlet-map-binary-reader'),import('mudlet-map-renderer')]);
  const [binary, lib]=modules;
  const response=await request('/radar/map_master3.dat?sha='+encodeURIComponent(source.sha256));
  const bytes=new Uint8Array(await response.arrayBuffer());
  if(bytes.length!==source.size)throw Error('Niekompletny plik DAT');
  // Decode the original map in memory only, retaining the renderer's labels,
  // symbols, environment colours, and special exits. No JSON file is created.
  const model=binary.MudletMapReader.readBuffer(bytes);
  const {mapData,colors}=binary.MudletMapReader.export(model);
  const newReader=new lib.MapReader(mapData,colors);
  const newAreas=mapData.filter(a=>a.rooms.length).map(a=>({id:Number(a.areaId),name:a.areaName||String(a.areaId),levels:[...new Set(a.rooms.map(r=>r.z))].sort((a,b)=>a-b)})).sort((a,b)=>a.name.localeCompare(b.name,'pl'));
  if(!newAreas.length||!newReader.getRooms().length)throw Error('Mapa nie zawiera lokacji');
  const oldArea=Number($('area').value),oldZ=Number($('level').value);
  const initial=newAreas.find(a=>a.id===oldArea)||newAreas[0];
  const z=initial.levels.includes(oldZ)?oldZ:initial.levels.includes(0)?0:initial.levels[0];
  // Prepare the renderer in a separate element, keeping the previous map until it succeeds.
  candidate=document.createElement('div');candidate.className='map-canvas';$('map').append(candidate);
  const settings=lib.createSettings();settings.labelRenderMode='image';settings.areaExitLabels=true;settings.areaName=true;
  next=new lib.MapRenderer(newReader,settings,candidate);
  next.drawArea(initial.id,z);next.fitArea();
  const nextOverlay=new RadarOverlay();next.addSceneOverlay('arkadia-players',nextOverlay);
  if(renderer)renderer.destroy();
  for(const child of [...$('map').children])if(child!==candidate)child.remove();
  renderer=next;reader=newReader;areas=newAreas;overlay=nextOverlay;
  options($('area'),areas.map(a=>[a.id,a.name]));$('area').value=String(initial.id);levels(z);
  renderer.on('roomclick',({roomId})=>roomDetail(reader.getRoom(roomId)));
  renderer.on('areaexitclick',({targetRoomId})=>centerRoom(targetRoomId,true));
  loadedHash=source.sha256;failedHash='';lastFollowRoom=0;
  $('map-status').textContent=`${newReader.getRooms().length} lokacji / ${areas.length} stref · ${source.tag}`;
  const loc=Number(new URLSearchParams(location.search).get('loc'));if(loc>0)centerRoom(loc,true);
 }catch(e){if(next&&next!==renderer)next.destroy();if(candidate&&next!==renderer)candidate.remove();
  // A transient failure can be retried on page reload; do not loop downloading a broken map every two seconds.
  failedHash=source.sha256;$('map-status').textContent='Nie można otworzyć DAT: '+e.message+'. Sprawdź lokalne biblioteki (scripts/install-radar-renderer.sh) lub odśwież stronę.';
  console.error(e);
 }finally{loadingMap=false;}
}
function listPlayers(){
 const root=$('players');root.replaceChildren();$('count').textContent=String(players.length);
 for(const p of players){const r=reader?.getRoom(p.room_id),d=document.createElement('div');d.className='player';const b=document.createElement('button');b.textContent=p.name;b.style.setProperty('--player-color',color(p.name));b.className=p.name===selected?'selected':'';b.disabled=!r;b.onclick=()=>{selected=p.name;$('follow').checked=true;lastFollowRoom=0;follow();listPlayers();};const sub=document.createElement('small');sub.textContent=r?`${areaByID(r.area)?.name||r.area} · #${p.room_id} · z=${r.z}`:`#${p.room_id} · poza załadowaną mapą`;d.append(b,sub);root.append(d);}
}
function follow(){if(!renderer||!$('follow').checked)return;if(!selected)selected=players.find(p=>reader.getRoom(p.room_id))?.name||'';const p=players.find(p=>p.name===selected);if(p&&p.room_id!==lastFollowRoom&&centerRoom(p.room_id))lastFollowRoom=p.room_id;}
async function mapStatus(){
 const info=await get('/api/v1/map/status');$('map-version').textContent=info.source?'Mapa Delwinga · '+info.source.tag:'Brak mapy DAT';
 $('update-status').textContent=info.message||(info.auto_update?'Sprawdzanie przy starcie włączone.':'Sprawdzanie przy starcie wyłączone.');$('update-status').className=info.failed?'error':'';
 const checked=new Date(info.checked_at);$('map-checked').textContent=checked.getUTCFullYear()>2000?'Ostatnie sprawdzenie: '+checked.toLocaleString('pl-PL'):'';$('update-map').disabled=info.busy;
 if(info.ready)void loadMap(info.source);else $('map-status').textContent='Mapa DAT nie jest jeszcze zainstalowana.';
}
async function tick(){
 try{await mapStatus();players=await get('/api/v1/map/players');$('status').className='';$('status').textContent='Aktualizacja: '+new Date().toLocaleTimeString('pl-PL');if(!players.some(p=>p.name===selected)){selected='';lastFollowRoom=0;}follow();listPlayers();overlay?.invalidate();}
 catch(e){players=[];listPlayers();overlay?.invalidate();$('status').className='error';$('status').textContent='Brak aktualnych danych: '+e.message;}
 finally{setTimeout(tick,2000);}
}
$('area').onchange=()=>{$('follow').checked=false;levels();showArea(Number($('area').value),Number($('level').value));};$('level').onchange=()=>{$('follow').checked=false;showArea(Number($('area').value),Number($('level').value));};
$('follow').onchange=()=>{lastFollowRoom=0;follow();};$('fit').onclick=()=>renderer?.fitArea();$('plus').onclick=()=>renderer?.zoomToCenter(renderer.getZoom()*1.25);$('minus').onclick=()=>renderer?.zoomToCenter(renderer.getZoom()/1.25);
$('find').onclick=()=>{if(!centerRoom(Number($('room-id').value),true))$('detail').textContent='Nie znaleziono lokacji.';};$('room-id').onkeydown=e=>{if(e.key==='Enter')$('find').click();};
$('update-map').onclick=async()=>{if(busy)return;busy=true;$('update-map').disabled=true;try{const r=await fetch('/radar/admin/update',{method:'POST',credentials:'same-origin',headers:{'X-Arkadia-Map-Update':'1'}});if(r.redirected&&new URL(r.url,location.href).pathname==='/login'){location.assign('/login');return;}if(r.status!==202&&r.status!==409)throw Error('HTTP '+r.status);failedHash='';$('update-status').textContent='Aktualizacja zlecona...';}catch(e){$('update-status').textContent='Nie można rozpocząć aktualizacji: '+e.message;$('update-map').disabled=false;}finally{busy=false;}};
enableFullscreen($('radar-workspace'),$('fullscreen-toggle'),()=>{
 // The existing canvas/reader and selected player are retained.
 window.dispatchEvent(new Event('resize'));overlay?.invalidate();
});
tick();
