// Run the actual polling and rendering code with a minimal DOM and no network.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
class Element {
  constructor() {
    this.dataset = {};
    this.nodes = new Map();
    this.children = [];
    this.events = {};
    this.clientWidth = 340;
    this.classList = {toggle(){}};
  }
  querySelector(sel) {
    if (!this.nodes.has(sel)) this.nodes.set(sel,new Element());
    return this.nodes.get(sel);
  }
  querySelectorAll(sel) {return sel === "[data-domain]" ? [domain] : [];}
  addEventListener(name,fn) {this.events[name]=fn;}
  setAttribute(name,val) {this[name]=val;}
  replaceChildren() {this.children=[];}
  appendChild(el) {this.children.push(el);return el;}
  insertRow() {return this.appendChild(new Element());}
  insertCell() {return this.appendChild(new Element());}
}
const main = new Element(), domain = new Element(), button = new Element(), error = new Element();
domain.dataset.domain = "ishtar";
const world = main.querySelector(".world");
const field = key => world.querySelector('[data-w="'+key+'"]');
const read = key => field(key).textContent;
const base = {domain:"ishtar",server_now:1797511786,status:"waiting",events:[]};
let view = {...base,world:{born_at:0}};
main.dataset = {calendarZone:"Europe/Warsaw",calendarInitial:JSON.stringify([view])};
let now = 0, tick;
const runtime = {
  document:{querySelector:()=>main,getElementById:id=>id==="calendar-error"?error:button,
    createElementNS:()=>new Element(),addEventListener(){}},
  window:{addEventListener(){}},performance:{now:()=>now,getEntriesByType:()=>[]},
  setInterval:fn=>{tick=fn;},setTimeout(){},clearTimeout(){},AbortController,
  fetch:async()=>({ok:true,json:async()=>[view]})
};
vm.runInNewContext(fs.readFileSync(path.join(__dirname,"calendar.js"),"utf8"),runtime);
async function run() {
  await new Promise(resolve=>setImmediate(resolve));
  assert.equal(field("empty").hidden,false);
  const w = {born_at:base.server_now-621512,measured_at:base.server_now,percent:56,
    rate:8,count:2,peak:56,span:21600,trend_count:2,note:"",
    chart:[{at:base.server_now-21600,percent:54},{at:base.server_now,percent:56}],
    targets:[{percent:94,at:base.server_now+410400},{percent:95,at:base.server_now+421200},
      {percent:100,at:base.server_now+475200}],
    typical_from:base.server_now+604800,typical_to:base.server_now+691200,
    history:[{born_at:1795000000,end_at:1796000000,last_at:1795999999,peak:94,count:120,rate:6}]};
  view={...base,world:w};
  await button.events.click();
  assert.equal(error.textContent,"");
  assert.equal(read("title")+" "+read("value"),"Ciemność opanowała 56% świata");
  assert.equal(world.querySelector("progress").value,56);
  assert.equal(read("rate"),"+8,00 pkt proc./dobę");
  assert.equal(read("uptime"),"7 dni 04:38:32");
  now+=2000;tick();
  assert.equal(read("uptime"),"7 dni 04:38:34");
  assert.equal(field("history").querySelector("tbody").children.length,1);
  const details=world.querySelector("details");
  details.open=true;details.events.toggle();
  assert.ok(world.querySelector("svg").children.some(el=>/^M.+L/.test(el.d)));
  for (const p of [94,95,100]) assert.match(world.querySelector('[data-target="'+p+'"]').textContent,/2026/);
  view={...base,world:{...w,stale:true,note:"Pomiar starszy niż 6 h.",
    targets:w.targets.map(t=>({percent:t.percent,label:"Brak prognozy"}))}};
  await button.events.click();
  assert.equal(world.dataset.level,"stale");
  assert.match(read("note"),/starszy/);
  assert.equal(world.querySelector('[data-target="94"]').textContent,"Brak prognozy");
  view={...base,world:{...w,born_at:base.server_now-3,percent:8,history:[],rate:null,chart:[]}};
  await button.events.click();
  assert.equal(read("uptime"),"00:00:03");
  assert.equal(read("value"),"8% świata");
  assert.equal(field("history").hidden,true);
  assert.equal(read("rate"),"—");
  console.log("Calendar WWW: initial/active/stale samples, forecasts, live counter, history, chart and restart PASS");
}
run().catch(e=>{console.error(e);process.exitCode=1;});
