const assert = require("node:assert/strict");
const {sample, clock, eventState} = require("./calendar.js");
const base = {domain:"ishtar",status:"locked",server_now:1000,server_now_ms:1000500,
  phase_seconds:2*2880-2,year_seconds:3*2880,checked_at:1000,date_checked_at:1000,gmcp_at:1000,
  periods:[{name:"Saovine",days:2},{name:"Yule",days:1}]};
const m = sample(base, 0, 1000);
assert.deepEqual(clock(m,1000), {serverTime:1001,hour:"23:59",date:"2 Saovine",status:"locked"});
assert.equal(clock(m,2000).hour,"00:00");
assert.equal(clock(m,2000).date,"Yule");
assert.equal(clock(m,4000).hour,"00:01"); // one IG minute / 2 RL seconds
assert.equal(clock(m,2882000).date,"1 Saovine"); // year rollover
assert.equal(clock(m,22000000).status,"stale"); // offline continued
assert.equal(clock(sample({...base,checked_at:0},0,0),1000).hour,"--:--");
const e = {start:1060,end:1120};
assert.deepEqual(eventState(e,1000),{active:false,text:"0h 01m"});
assert.deepEqual(eventState(e,1060),{active:true,text:"trwa"});
assert.deepEqual(eventState(e,1120),{active:false,text:"zakończone"});
// A fresh server correction changes the reference, not the browser timer rate.
const n=sample({...base,server_now:1020,server_now_ms:1020000,phase_seconds:60},20000,20000);
assert.equal(clock(n,22000).hour,"00:31");
console.log("Calendar WWW: live clock, date/year rollover, countdowns, correction and offline status PASS");
const {solarAt,solarRemaining} = require("./calendar.js");
const solarBase={...base,server_now_ms:1000000,phase_seconds:2880+17*120-1,
  periods:[{name:"Saovine",days:2,dawn:6,dusk:17},{name:"Yule",days:1,dawn:8,dusk:16}]};
const sunModel=sample(solarBase,0,0);
const before=solarAt(sunModel,0);
assert.equal(before.daylight,undefined);
assert.deepEqual(before.dusk,{hour:"17:00",date:"2 Saovine",at:1001,left:1});
assert.equal(solarRemaining(before.dusk.left),"00m 01s");
const after=solarAt(sunModel,1000);
assert.equal(after.daylight,undefined);
assert.deepEqual(after.dusk,{hour:"16:00",date:"Yule",at:1001+23*120,left:23*120});
assert.deepEqual(after.dawn,{hour:"08:00",date:"Yule",at:1001+15*120,left:15*120});
const yearly=solarAt(sample({...solarBase,phase_seconds:3*2880-1},0,0),0);
assert.equal(yearly.dawn.date,"1 Saovine");assert.equal(yearly.dawn.hour,"06:00");
assert.equal(solarAt(sample({...solarBase,checked_at:0},0,0),0),null);
const expired=sample({...base,gmcp_at:100,checked_at:21701,date_checked_at:21701,server_now:21701,server_now_ms:21701000},0,0);
assert.equal(clock(expired,0).status,"approximate");
console.log("Calendar WWW: solar countdowns, season and year transitions, measured lock expiry PASS");

const {daylightAt}=require("./calendar.js");
// GMCP wins even when the forecast table says night, without an anchor.
const dayView={...solarBase,daylight:"day",daylight_source:"gmcp",daylight_at:1000,phase_seconds:17*120+60};
const dayModel=sample(dayView,0,0);
assert.equal(daylightAt(dayModel,0,solarAt(dayModel,0)),"Dzień (GMCP)");
assert.equal(daylightAt(dayModel,181000,solarAt(dayModel,181000)),"Pora dnia nieznana (brak danych GMCP)");
const noAnchor=sample({...dayView,checked_at:0,daylight:"night"},0,0);
assert.equal(daylightAt(noAnchor,0,null),"Noc (GMCP)");
assert.equal(daylightAt(noAnchor,181000,null),"Pora dnia nieznana (brak danych GMCP)");
console.log("Calendar WWW: current GMCP sky overrides seasonal forecast; expiry and no-anchor case PASS");
