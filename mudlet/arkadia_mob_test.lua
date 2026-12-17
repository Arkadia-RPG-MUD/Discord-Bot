-- Mocked Mudlet/GMCP integration test. Run from repository root with Lua 5.4.
local handlers, timers, posts, gets, saved = {},{}, {},{},nil
local nextid=0
local messages={}
function registerAnonymousEventHandler(n,f) handlers[n]=f;return n end
function killAnonymousEventHandler() end
function tempAlias() return 1 end
function killAlias() end
function tempTimer(_,f) nextid=nextid+1;timers[nextid]=f;return nextid end
function killTimer(i) timers[i]=nil end
function getMudletHomeDir() return "/nonexistent" end
function table.save(_,data) saved=data end
function table.load() end
function getConnectionInfo() return "game",1,true end
function getEpoch() return 12345 end
function getRoomArea() return 1 end
function getRoomAreaName() return "Brokilon" end
function getHTTP(url,headers) gets[#gets+1]=url;assert(#headers.Authorization>64);return true end
function postHTTP(data,url,headers) posts[#posts+1]={data=data,url=url};return true end
function echo(s) assert(not s:find("[\128-\255]"),"non ASCII output");messages[#messages+1]=s end
function setFgColor() end
function resetFormat() end
function echoLink() end
function updateMap() end
function getPath() return false end
yajl={to_string=function(x)return x end,to_value=function(x)return x end}
amap={curr={id=10}}
gmcp={objects={nums={1}}};ateam={objs={[1]={desc="wielka wiwerna"}}}
dofile("mudlet/arkadia_bot.lua")
dofile("mudlet/arkadia_mob.lua")
local M=ArkadiaMob;M.url="https://example.test/api/v1/mob";M.token=string.rep("a",64)
-- Exercise the v0.10.15 fast-walk path explicitly. The default verification
-- mode has its own deterministic event and timer tests.
assert(M.delayMs==500 and M.setDelay(0))
M.start();assert(#gets==1)
handlers.sysGetHttpDone(nil,gets[1],{revision=1,items={{mode="word",pattern="wiwerna",kind="wiwerna"}},next=-1});assert(#gets==2)
handlers.sysGetHttpDone(nil,gets[2],{revision=1,items={},next=-1})
local function runScan() local t=M.scanTimer;assert(t and timers[t]);local f=timers[t];timers[t]=nil;f() end
assert(not M.scanTimer and #posts==0,"should await fresh GMCP")
handlers["gmcp.objects.nums"]();runScan();assert(#posts==1 and posts[1].data.room_id==10 and posts[1].data.descriptions[1]=="wielka wiwerna")
assert(posts[1].data.last_visit==nil and saved["wiwerna:10"]>0)
handlers.sysPostHttpDone(nil,posts[1].url,{added=1,added_locations={{kind="wiwerna",room_id=10,region="Brokilon"}}})
assert(not M.scanTimer,"HTTP completion must not start a new scan")
handlers["gmcp.objects.nums"]();runScan();assert(#posts==1,"repeat GMCP duplicated observation")
assert(table.concat(messages):find("Dodano moba: wiwerna | ID: 10 | Brokilon",1,true))
assert(table.concat(messages):find("Synchronizacja zakonczona",1,true))
handlers.sysGetHttpDone(nil,gets[#gets],{revision=1,items={{mode="word",pattern="wiwerna",kind="wiwerna"}},next=-1})
handlers.sysGetHttpDone(nil,gets[#gets],{revision=1,items={{kind="wiwerna",room_id=10,region="Brokilon"}},next=-1})
runScan()
-- Manual sync is visible; the regular 60-second sync is silent on success.
local function finishEmptySync()
 handlers.sysGetHttpDone(nil,gets[#gets],{revision=1,items={{mode="word",pattern="wiwerna",kind="wiwerna"}},next=-1})
 handlers.sysGetHttpDone(nil,gets[#gets],{revision=1,items={{kind="wiwerna",room_id=10,region="Brokilon"}},next=-1})
 runScan()
end
local logCount=#messages;M.command("sync","");assert(#messages==logCount+1 and messages[#messages]:find("Synchronizacja katalogu",1,true));finishEmptySync();assert(#messages==logCount+2)
logCount=#messages;local timer=M.refreshTimer;local callback=timers[timer];timers[timer]=nil;callback();finishEmptySync();assert(#messages==logCount)
amap.curr.id=11;handlers.amapNewLocation(nil,11);handlers.gmcp_parsing_finished();assert(not M.scanTimer,"stale objects after movement")
ateam.objs[2]={desc="wielka wiwerna"};gmcp.objects.nums={2}
handlers["gmcp.objects.nums"]();runScan();assert(#posts==2 and posts[2].data.room_id==11)
amap.curr.id=12;handlers.amapNewLocation(nil,12)
ateam.objs[3]={desc="wielka wiwerna"};gmcp.objects.nums={3}
handlers["gmcp.objects.nums"]();runScan();assert(#posts==2 and #M.queue==1)
handlers.sysPostHttpDone(nil,posts[2].url,{added=0});assert(#posts==3 and posts[3].data.room_id==12)
handlers.sysDisconnectionEvent();assert(not M.enabled and #M.locations==0)
M.start()
handlers.sysGetHttpError(nil,"HTTP 403 Forbidden",gets[#gets])
assert(table.concat(messages):find("Synchronizacja katalogu: HTTP 403",1,true))
M.command("sync","")
handlers.sysGetHttpDone(nil,gets[#gets],{error="Katalog zmienil sie",code="refresh_configuration",http_status=409})
assert(table.concat(messages):find("refresh_configuration",1,true))
print("Mob Lua mock OK")

-- Simulate real event ordering. The mapper and the GMCP tables can change
-- several times before the first timer or an HTTP response is processed.
local now=1700000000
function getEpoch() return now end
local realTime=os.time
os.time=function() return math.floor(now) end
function getRoomArea(id) return id end
function getRoomAreaName(id) return "Region "..id end
local function move(id)
 amap.curr.id=id
 handlers.amapNewLocation("amapNewLocation",id)
end
local function objects(...)
 gmcp.objects.nums={...}
 handlers["gmcp.objects.nums"]()
end
local function syncRules()
 handlers.sysGetHttpDone(nil,gets[#gets],{revision=1,items={{mode="word",pattern="wiwerna",kind="wiwerna"}},next=-1})
 handlers.sysGetHttpDone(nil,gets[#gets],{revision=1,items={},next=-1})
end
local function start(id)
 M.stop(true)
 posts={};M.visits={};ateam.objs={};gmcp.objects={nums={},data={}}
 amap.curr.id=id
 M.start()
 syncRules()
end
local function expectPost(i,id,desc)
 local p=assert(posts[i],"missing observation "..i)
 assert(p.data.room_id==id and p.data.region=="Region "..id,"wrong room or region")
 assert(#p.data.descriptions==1 and p.data.descriptions[1]==desc,"wrong description")
 assert(p.data.last_visit==nil and p.data.objects==nil and p.data.epoch==nil)
 assert(saved["wiwerna:"..id],"missing visit for "..id)
 handlers.sysPostHttpDone(nil,p.url,{added=0})
end

start(10)
ArkadiaBot.debugEnabled=true
ateam.objs[1]={desc="wielka wiwerna"}
objects(1)
local first=M.scanTimer
move(11)
objects(1) -- duplicated list from room 10
handlers.gmcp_parsing_finished()
assert(M.scanTimer==first,"the second step cancelled the first scan")
gmcp.objects.nums[1]=99
ateam.objs[1].desc="wilk"
ateam.objs[99]={desc="inna wiwerna"}
runScan()
expectPost(1,10,"wielka wiwerna")
assert(#posts==1 and not saved["wiwerna:11"] and not M.scanTimer)
assert(table.concat(messages):find("Pominieto powtorzony obiekt | lokacja: 10 -> 11",1,true))
ArkadiaBot.debugEnabled=false
objects();runScan() -- the same ID can be observed again after leaving the list
move(12);ateam.objs[1].desc="wielka wiwerna";objects(1);runScan()
expectPost(2,12,"wielka wiwerna")

-- Two distinct mobs of the very same kind in adjacent rooms, with a slow POST.
start(20)
local at=now
for id=20,22 do
 move(id)
 ateam.objs[id]={desc="szara wiwerna"}
 objects(tostring(id))
 handlers.setPosition("setPosition",id)
end
move(23);objects()
now=now+5
runScan()
assert(#posts==1 and #M.queue==2)
for i=1,3 do
 expectPost(i,19+i,"szara wiwerna")
 assert(saved["wiwerna:"..(19+i)]==at,"visit stamped at timer or POST time")
end
assert(not saved["wiwerna:23"] and #posts==3 and #M.queue==0)

-- ATEAM and raw GMCP may each deliver a missing description after a step.
start(30)
objects(71)
move(31);objects(72)
ateam.objs[71]={desc="stara wiwerna"}
handlers.gmcp_parsing_finished()
runScan()
expectPost(1,30,"stara wiwerna")
move(32);objects(73);runScan()
now=now+0.2
gmcp.objects.data={["72"]={desc="mloda wiwerna",living=true},[99]={desc="obca wiwerna",living=true}}
handlers["gmcp.objects.data"]()
handlers.gmcp_parsing_finished()
runScan();expectPost(2,31,"mloda wiwerna")
move(33)
now=now+2
ateam.objs[73]={desc="spozniona wiwerna"}
handlers.gmcp_parsing_finished()
assert(not M.scanTimer and #posts==2 and not saved["wiwerna:32"] and not saved["wiwerna:33"])

-- No blind reads after an inconsistent or missing mapper update.
start(40)
ateam.objs[81]={desc="lesna wiwerna"}
handlers.amapNewLocation(nil,41);objects(81)
assert(not M.scanTimer and M.current==41)
amap.curr.id=41;handlers.gmcp_parsing_finished()
assert(not M.scanTimer)
amap.curr.id=42;handlers.setPosition(nil,42)
gmcp.objects.data={["82"]={living=true,avatar=true,desc="wiwerna"},[83]={living=false,desc="wiwerna"}}
objects(82,83);runScan()
assert(#posts==0)
objects(81);runScan();expectPost(1,42,"lesna wiwerna")

-- Startup can overlap movement. A stale timer from a previous connection
-- must never flush the next session's observations.
start(50)
ateam.objs[91]={desc="stara wiwerna"};objects(91)
local stale=timers[M.scanTimer]
handlers.sysDisconnectionEvent()
amap.curr.id=51;gmcp.objects.nums={91}
M.start(true)
move(52);objects(91)
assert(not M.scanTimer)
syncRules()
stale();assert(#posts==0 and M.scanTimer)
runScan();expectPost(1,51,"stara wiwerna")
assert(#posts==1 and not saved["wiwerna:50"] and not saved["wiwerna:52"])

-- Reuse mutable GMCP/ATEAM tables through 50 rapid steps. Do not lose
-- distinct IDs, even when old and new object IDs appear in one list.
start(100)
for id=100,149 do
 move(id)
 ateam.objs[id]={desc="wiwerna "..id}
 gmcp.objects.nums[1]=id
 if id>100 then gmcp.objects.nums[2]=id-1 end
 handlers["gmcp.objects.nums"]()
end
move(150);ateam.objs={};objects()
runScan()
for i=1,50 do expectPost(i,99+i,"wiwerna "..(99+i)) end
assert(#posts==50 and not saved["wiwerna:150"] and not M.pendingPost)
os.time=realTime
print("Mob fast movement, delayed descriptions, reconnect and 50-step burst PASS")
