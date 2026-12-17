// Public header, with the same clock, fetch and remount code as the real pages.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const {clock,age} = require("./world.js");
const start = {
  now_ms:1797511786000, born_at:1796890274, restart:"10.12.2026, 09:11:14",
  clocks:[
    {name:"Ishtar",hour:"23:59",date:"45 Velen",tomorrow:"1 Saovine",day_second:2879},
    {name:"Imperium",hour:"07:08",date:"Hexenstag",tomorrow:"1 Nachexen",day_second:856,approx:true}
  ],
  darkness:56,reading:"17.12, 13:49",stale:false,
  window:"22.12 22:27–23.12 01:51",basis:"94–95% · szacunek od odrodzenia"
};
assert.deepEqual(clock({},0),["--:--","Brak synchronizacji"]);
assert.deepEqual(clock(start.clocks[0],1),["00:00","1 Saovine"]);
assert.deepEqual(clock(start.clocks[1],2),["≈ 07:09","Hexenstag"]);
assert.deepEqual(clock(start.clocks[0],3000),["00:59","Data nieaktualna"]);
assert.equal(age(621512),"7 dni 04:38:32");
assert.equal(age(86400),"1 dzień 00:00:00");
assert.equal(age(-1),"00:00:00");

class Element {
  constructor(model) {
    this.dataset = {worldStrip:JSON.stringify(model)};
    this.nodes = new Map();
    this.textContent="";
  }
  querySelector(sel) {
    if (!this.nodes.has(sel)) this.nodes.set(sel,new Element());
    return this.nodes.get(sel);
  }
}
let bar=new Element(start), now=0, intervals=[], reply, offline=false;
const listeners={}, requests=[];
const runtime={
  document:{querySelector:()=>bar,addEventListener:(name,fn)=>{listeners[name]=fn;}},
  window:{addEventListener:(name,fn)=>{listeners[name]=fn;}},
  performance:{now:()=>now,getEntriesByType:()=>[]},
  setInterval:fn=>intervals.push(fn),setTimeout(){},clearTimeout(){},AbortController,
  fetch:async(url,params)=>{requests.push([url,params]);return {ok:!offline,json:async()=>reply};}
};
const code=fs.readFileSync(path.join(__dirname,"world.js"),"utf8");
const text=sel=>bar.querySelector(sel).textContent;
async function test(){
 vm.runInNewContext(code,runtime);
 assert.equal(text("[data-age]"),"7 dni 04:38:32");
 assert.equal(text("[data-darkness]"),"56% świata");
 now=2000;
 intervals[0]();
 assert.equal(text("[data-age]"),"7 dni 04:38:34");
 assert.equal(bar.querySelector('[data-region="0"]').querySelector("[data-time]").textContent,"00:00");
 assert.equal(requests.length,0);
 // A partial save in the main UI replaces the entire <main> tree.
 bar=new Element({...start,now_ms:start.now_ms+2000});
 vm.runInNewContext(code,runtime);
 intervals[0]();
 assert.equal(intervals.length,1);
 assert.equal(text("[data-age]"),"7 dni 04:38:34");
 reply={...start,darkness:95,window:"Próg osiągnięty"};
 await listeners["arkadia-world-changed"]();
 assert.equal(requests[0][0],"/ui/world.json");
 assert.equal(requests[0][1].credentials,"omit");
 assert.equal(bar.dataset.state,"high");
 assert.equal(text("[data-window]"),"Próg osiągnięty");
 offline=true;
 await listeners["arkadia-world-changed"]();
 assert.equal(bar.querySelector(".ws-offline").hidden,false);
 now+=3000;
 intervals[0]();
 assert.equal(text("[data-age]"),"7 dni 04:38:35");
 offline=false;
 reply={...start,born_at:start.now_ms/1000,darkness:5,stale:true};
 await listeners["arkadia-world-changed"]();
 assert.equal(bar.dataset.state,"stale");
 assert.equal(text("[data-age]"),"00:00:00");
 assert.equal(text("[data-darkness]"),"5% świata");
 assert.equal(bar.querySelector(".ws-offline").hidden,true);
 console.log("Public world strip: region clocks, rollover, real uptime, refresh, DOM replacement and offline recovery PASS");
}
test().catch(err=>{console.error(err);process.exitCode=1;});
