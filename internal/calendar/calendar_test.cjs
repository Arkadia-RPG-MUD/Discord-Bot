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
