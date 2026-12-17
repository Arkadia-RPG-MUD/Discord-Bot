// Run with Node.js. The form simulation only implements the selectors used here.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const {minutes,nextNotice,plain} = require("./holidays.js");

assert.deepEqual(minutes([60,0]," 5,60, 90,10080 "), [0,5,60,90,10080]);
assert.deepEqual(minutes([]," "),[]);
for (const bad of ["5m","-1","1.5","2,,3","10081","1,2,3,4,5,6,7,8,9,10,11,12,13"]) assert.equal(minutes([],bad),null);
assert.equal(plain(" Pełnia Księżyca "), "pelnia ksiezyca");
assert.equal(nextNotice([10000,30000],[0,30,60],5000,()=>false),6400);
assert.equal(nextNotice([10000,30000],[0,30,60],5000,t=>t===6400),8200);
assert.equal(nextNotice([10000],[60],6500,()=>false),null);
assert.equal(nextNotice([10000],[0],10000,()=>false),10000);
assert.equal(nextNotice([10000],[0],9900,()=>true),"quiet");

class Node {
 constructor(value="") {
  this.value=this.defaultValue=value;
  this.checked=this.defaultChecked=this.hidden=false;
  this.dataset={}; this.events={}; this.attrs={};
  this.classList={add(){},toggle(){}};
 }
 addEventListener(name,fn){this.events[name]=fn;}
 setAttribute(name,val){this.attrs[name]=val;}
 getAttribute(name){return this.attrs[name];}
 matches(){return true;}
 focus(){this.focused=true;}
}
async function browserTest() {
 const form=new Node(), win=new Node(), calls=[];
 const make=(id,name)=>{
  const group=new Node(), row=new Node(), box=new Node("60"), start=new Node("0"), more=new Node(), clear=new Node(),plan=new Node();
  group.dataset.domain=id.split(".")[0];
  row.dataset.id=id;row.dataset.starts="1800003600";row.closest=()=>group;
  row.querySelector=sel=>({"h3":{textContent:name},".extras input":more,".clear":clear,".plan":plan}[sel]);
  row.querySelectorAll=()=>[box,start];
  group.querySelector=()=>!row.hidden;
  return {row,group,box,start,more,clear,plan};
 };
 const i=make("ishtar.saovine","Saovine"),m=make("imperium.pelnia-mannslieb","Pełnia Mannslieb");
 const fields={};
 for(const sel of ["#find-event","#enabled-only","[name=here]","[name=revision]","[type=submit]","[type=reset]","#feedback","#selected","#no-results"])fields[sel]=new Node();
 const filters=["","ishtar","imperium"].map(d=>{const btn=new Node();btn.dataset.filterDomain=d;return btn;});
 form.dataset={now:"1800000000",ready:"yes",zone:"Europe/Warsaw",quietStart:"1380",quietEnd:"360"};
 form.querySelector=s=>fields[s];
 form.querySelectorAll=s=>({".event":[i.row,m.row],".group":[i.group,m.group],"[data-filter-domain]":filters}[s]);
 form.elements=[...Object.values(fields),i.box,i.more,m.box,m.more];
 form.attrs.action="/admin/calendar?tab=holidays";
 form.action={}; // hidden input named "action"
 let ok=true;
 const context={window:win, document:{getElementById:()=>form}, Intl, URLSearchParams, performance,queueMicrotask,
  FormData:class{constructor(){return [["action","holidays"]];}},
  fetch:async(url,params)=>{
   calls.push(url);
   assert.equal(params.headers["X-Arkadia-Live"],"1");
   assert.equal(params.body.get("action"),"holidays");
   return {ok,text:async()=>"Konflikt",json:async()=>({revision:2,here:false,minutes:{"ishtar.saovine":[0,60,90],"imperium.pelnia-mannslieb":[60]}})};
  }};
 vm.runInNewContext(fs.readFileSync(path.join(__dirname,"holidays.js"),"utf8"),context);
 const change=target=>form.events.input({target});
 const save=()=>form.events.submit({preventDefault(){}});
 assert.equal(fields["[type=submit]"].disabled,true);
 i.box.checked=true;change(i.box); i.more.value="0,90";change(i.more);
 filters[2].events.click();
 assert.ok(i.row.hidden&&!m.row.hidden);
 m.box.checked=true;change(m.box);
 const find=fields["#find-event"];
 find.value="pelnia";change(find);
 assert.ok(!m.row.hidden);
 assert.equal(fields["#selected"].textContent,2);
 await save();
 assert.deepEqual(calls,["/admin/calendar?tab=holidays"]);
 assert.equal(fields["[name=revision]"].value,"2");
 assert.ok(i.start.checked&&i.start.defaultChecked&&i.box.checked&&i.row.hidden);
 assert.equal(i.more.value,"90");
 assert.equal(fields["[type=submit]"].disabled,true);
 assert.equal(fields["#feedback"].dataset.type,"ok");
 m.clear.events.click();
 assert.ok(!m.box.checked&&!m.start.checked&&m.more.value==="");
 assert.equal(fields["#selected"].textContent,1);
 ok=false;
 await save();
 assert.equal(fields["#feedback"].textContent,"Konflikt");
 assert.ok(!fields["[type=submit]"].disabled&&!m.box.checked&&m.box.defaultChecked);
 m.more.value="7,-15";change(m.more);
 filters[1].events.click();await save();
 assert.ok(m.more.focused&&!m.row.hidden);
 assert.equal(calls.length,2);
}
browserTest().then(()=>console.log("Calendar holidays: presets, custom leads, quiet hours, filters, inline save and errors PASS"))
 .catch(e=>{console.error(e);process.exitCode=1;});
