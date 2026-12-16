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
M.start();assert(#gets==1)
handlers.sysGetHttpDone(nil,gets[1],{revision=1,items={{mode="word",pattern="wiwerna",kind="wiwerna"}},next=-1});assert(#gets==2)
handlers.sysGetHttpDone(nil,gets[2],{revision=1,items={},next=-1})
local function runScan() local t=M.scanTimer;assert(t and timers[t]);local f=timers[t];timers[t]=nil;f() end
runScan();assert(#posts==0,"should await fresh GMCP")
handlers["gmcp.objects.nums"]();runScan();assert(#posts==1 and posts[1].data.room_id==10 and posts[1].data.descriptions[1]=="wielka wiwerna")
assert(posts[1].data.last_visit==nil and saved["wiwerna:10"]>0)
handlers.sysPostHttpDone(nil,posts[1].url,{added=1,added_locations={{kind="wiwerna",room_id=10,region="Brokilon"}}});runScan();assert(#posts==1,"repeat GMCP duplicated observation")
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
handlers["gmcp.objects.nums"]();runScan();assert(#posts==2 and posts[2].data.room_id==11)
amap.curr.id=12;handlers.amapNewLocation(nil,12);handlers["gmcp.objects.nums"]();runScan();assert(#posts==2 and #M.queue==1)
handlers.sysPostHttpDone(nil,posts[2].url,{added=0});assert(#posts==3 and posts[3].data.room_id==12)
handlers.sysDisconnectionEvent();assert(not M.enabled and #M.locations==0)
M.start()
handlers.sysGetHttpError(nil,"HTTP 403 Forbidden",gets[#gets])
assert(table.concat(messages):find("Synchronizacja katalogu: HTTP 403",1,true))
M.command("sync","")
handlers.sysGetHttpDone(nil,gets[#gets],{error="Katalog zmienil sie",code="refresh_configuration",http_status=409})
assert(table.concat(messages):find("refresh_configuration",1,true))
print("Mob Lua mock OK")
