// Development-only test; Node is not required for deployment.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const js = fs.readFileSync(__dirname + '/radar.js', 'utf8');
const overlayCode = js.slice(js.indexOf('class RadarOverlay'), js.indexOf('async function loadMap'));
const colorCode = js.slice(js.indexOf('const palette'), js.indexOf('async function request'));
const ctx = vm.createContext({});
vm.runInContext(`let players=[{name:'Dymes',room_id:1},{name:'Obsydian',room_id:1},{name:'Elsewhere',room_id:2},{name:'Unknown',room_id:99}],selected='Dymes';${colorCode}\n${overlayCode}\nvar o=new RadarOverlay();`,ctx);
const rooms={1:{id:1,area:2,z:0,x:10,y:-5},2:{id:2,area:2,z:1,x:10,y:-5}};
const state={mapReader:{getRoom:id=>rooms[id]},currentArea:2,currentZIndex:0};
const shapes=ctx.o.render(state);
assert.equal(shapes.length,2);
assert.equal(shapes[0].cx,10); assert.equal(shapes[0].cy,-5);
assert.equal(shapes[1].text,'Dymes, Obsydian');
assert.equal(shapes[0].paint.stroke,'#65e8c1');
vm.runInContext('players=[];',ctx);
assert.equal(ctx.o.render(state).length,0);
let count=0;ctx.o.attach({invalidate:()=>count++});ctx.o.invalidate();ctx.o.detach();ctx.o.invalidate();assert.equal(count,1);
console.log('Radar overlay contract: PASS (mock state)');

// Fullscreen controls: exercise native enter/exit, browser Escape, mobile
// fallback without the API, denied native request, and the fallback Escape.
const fullscreenCode = js.slice(js.indexOf('function enableFullscreen'), js.indexOf('function options'));
function fullscreenFixture(mode){
 const listeners={}, buttonListeners={}, classes=new Set(), bodyClasses=new Set();
 const classList=set=>({toggle:(name,on)=>on?set.add(name):set.delete(name)});
 const workspace={classList:classList(classes)};
 const other={inert:false}, alreadyInert={inert:true};
 const document={fullscreenElement:null,body:{children:[other,workspace,alreadyInert],classList:classList(bodyClasses)},
  addEventListener:(name,fn)=>listeners[name]=fn};
 document.exitFullscreen=async()=>{document.fullscreenElement=null;listeners.fullscreenchange();};
 if(mode==='native')workspace.requestFullscreen=async()=>{document.fullscreenElement=workspace;listeners.fullscreenchange();};
 if(mode==='denied')workspace.requestFullscreen=async()=>{throw Error('denied');};
 const btn={hidden:true,attributes:{},textContent:'',focused:false,
  setAttribute:(name,value)=>btn.attributes[name]=value,
  addEventListener:(name,fn)=>buttonListeners[name]=fn,focus:()=>btn.focused=true};
 let refresh=0;
 vm.runInNewContext(fullscreenCode+'\nenableFullscreen(workspace,btn,refresh);',{
  document,workspace,btn,refresh:()=>refresh++,requestAnimationFrame:fn=>fn(),console
 });
 return {document,workspace,btn,classes,bodyClasses,other,alreadyInert,
  click:()=>buttonListeners.click(),escape:()=>listeners.keydown({key:'Escape',preventDefault(){}}),
  changes:()=>refresh};
}
(async()=>{
 const n=fullscreenFixture('native');
 assert.equal(n.btn.hidden,false);
 await n.click();
 assert.equal(n.document.fullscreenElement,n.workspace);
 assert.equal(n.btn.attributes['aria-pressed'],'true');
 assert.equal(n.classes.has('is-expanded'),false);
 await n.click();
 assert.equal(n.document.fullscreenElement,null);
 assert.equal(n.btn.attributes['aria-pressed'],'false');
 await n.click();await n.document.exitFullscreen();
 assert.equal(n.btn.textContent,'Pełny ekran');
 assert.ok(n.changes()>0);
 for(const mode of ['unsupported','denied']){
  const f=fullscreenFixture(mode);
  await f.click();
  assert.ok(f.classes.has('is-expanded'));
  assert.ok(f.bodyClasses.has('radar-expanded'));
  assert.equal(f.other.inert,true);
  assert.equal(f.btn.attributes['aria-pressed'],'true');
  f.escape();
  assert.equal(f.classes.has('is-expanded'),false);
  assert.equal(f.bodyClasses.has('radar-expanded'),false);
  assert.equal(f.other.inert,false);
  assert.equal(f.alreadyInert.inert,true);
  assert.equal(f.btn.focused,true);
  assert.equal(f.btn.textContent,'Pełny ekran');
  await f.click();await f.click();
  assert.equal(f.classes.has('is-expanded'),false);
 }
 console.log('Radar fullscreen: native, fallback, denied request, Escape, resize, accessibility PASS');
})().catch(err=>{console.error(err);process.exitCode=1;});
