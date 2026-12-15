-- Test shared configuration using a temporary profile; no real HTTP requests.
local profile=assert(arg[1]);local output={};local aliases={};local events={};local timers={};local nextID=0
function echo(s) assert(not s:find('[\128-\255]'));output[#output+1]=s end
function cecho(s) echo(s) end
function getMudletHomeDir() return profile end
function tempAlias(regex,fn) nextID=nextID+1;aliases[nextID]={regex=regex,fn=fn};return nextID end
function killAlias(i) aliases[i]=nil end
function registerAnonymousEventHandler(name,fn) nextID=nextID+1;events[nextID]={name,fn};return nextID end
function killAnonymousEventHandler(i) events[i]=nil end
function getConnectionInfo() return 'game',23,true end
function getEpoch() return 1700000000 end
function getPlayerRoom() return 42 end
function tempTimer(_,fn) nextID=nextID+1;timers[nextID]=fn;return nextID end
function killTimer(id) timers[id]=nil end
function updateMap() end
function table.load() end
function table.save() end
local posts={}
function postHTTP(data,url,headers) posts[#posts+1]={url=url,headers=headers,data=data};return true end
function getHTTP() return true end
-- Only configuration JSON is serialized as text in this mock.
yajl={to_string=function(d) if d.server~=nil then return string.format('{"server":"%s","token":"%s"}',d.server,d.token) end;return d end,to_value=function(s) if type(s)=="table" then return s end;return {server=s:match('"server":"([^"]*)"'),token=s:match('"token":"([^"]*)"')} end}
local function loadPackage()
 if arg[2] then dofile(arg[2]);return end
 for _,f in ipairs({'arkadia_bot','arkadia_radar','arkadia_mob','arkadia_config'}) do dofile('mudlet/'..f..'.lua') end
end
local function count(t) local n=0;for _ in pairs(t) do n=n+1 end;return n end
-- Simulate the legacy tracker (its real script registers exactly these collections).
local legacyAlias=tempAlias("^/mob$",function() error("legacy alias still running") end)
local legacyEvent=registerAnonymousEventHandler("amapNewLocation",function() error("legacy event still running") end)
local legacyTimer=tempTimer(0.03,function() error("legacy timer still running") end)
local old={config={auto_add_enabled=true},aliases={show=legacyAlias},handlers={location=legacyEvent},runtime={scan_timer=legacyTimer},auto_scan_current_room=function()end,map_unhighlight_all=function(self) self.cleared=true end}
mob_tracker=old
-- A different alias/handler must survive package installation and uninstall.
local unrelatedAlias=tempAlias("^/idz$",function()end)
local unrelatedEvent=registerAnonymousEventHandler("someOtherEvent",function()end)
-- Optional actual previous package source, for upgrade regression checks.
if arg[3] then dofile(arg[3]) end
loadPackage()
assert(mob_tracker==nil and not old.config.auto_add_enabled and old.cleared)
assert(not aliases[legacyAlias] and not events[legacyEvent] and not timers[legacyTimer])
local function checkAliases()
 assert(count(aliases)==4 and aliases[unrelatedAlias])
 local a=assert(aliases[ArkadiaBot.configAlias]);assert(a.regex=="^/bot(?:\\s+(.*))?\\s*$")
 assert(aliases[ArkadiaBot.shortAliases.mob].regex=="^/mob(?:\\s+(.*))?$")
 assert(aliases[ArkadiaBot.shortAliases.radar].regex=="^/radar(?:\\s+(.*))?$")
end
local function runAlias(id,raw)
 matches={raw,raw:match("^%S+%s+(.*)$") or ""}; aliases[id].fn()
end
checkAliases();local eventCount=count(events)
local B=ArkadiaBot;local token=string.rep('a',64)
local n=#posts;runAlias(B.configAlias,'/bot help');assert(#posts==n and output[#output]:find('/bot config server',1,true))

B.command('config','token',token);assert(B.token=='CHANGE_ME')
B.command('config','server','http://bad.test');assert(B.url=='')
B.command('config','server','https://server.example.test/');assert(B.url=='https://server.example.test/api/v1/command')
B.command('config','token',token);assert(B.token==token and ArkadiaMob.token==token and ArkadiaRadar.token==token)
assert(ArkadiaMob.url=='https://server.example.test/api/v1/mob' and ArkadiaRadar.url=='https://server.example.test/api/v1/map/position')
runAlias(B.configAlias,'/bot timer list');assert(#posts==1 and posts[1].headers.Authorization=='Bearer '..token)
local function checkHelp(id,raw,target)
 local n=#posts;runAlias(id,raw);assert(#posts==n+1)
 local d=posts[#posts].data;assert(d.module=="info" and d.command=="help" and d.params.module==target)
end
checkHelp(B.configAlias,"/bot help","")
checkHelp(B.configAlias,"/bot timer help","timer")
checkHelp(B.shortAliases.mob,"/mob help","mob")
checkHelp(B.shortAliases.radar,"/radar help","map")
local function checkShortcuts()
 local old=ArkadiaMob.command;local calls={}
 ArkadiaMob.command=function(cmd,raw) calls[#calls+1]={cmd,raw} end
 runAlias(B.shortAliases.mob,"/mob");runAlias(B.shortAliases.mob,"/mob wiwerna");runAlias(B.shortAliases.mob,"/mob map on")
 assert(#calls==3 and calls[1][1]=="list" and calls[1][2]=="" and calls[2][1]=="list" and calls[2][2]=="wiwerna" and calls[3][1]=="map" and calls[3][2]=="on")
 ArkadiaMob.command=old
 local n=#output;runAlias(B.shortAliases.radar,"/radar");assert(#output==n+1 and output[#output]:find("Radar wylaczony",1,true))
end
checkShortcuts()
for i=1,3 do
 loadPackage();checkAliases();assert(count(events)==eventCount);checkShortcuts()
 assert(B.token==token and ArkadiaRadar.token==token and ArkadiaMob.token==token)
 local start=#output;runAlias(B.configAlias,"/bot config status");assert(#output==start+1)
 local n=#posts;runAlias(B.configAlias,"/bot timer list");assert(#posts==n+1)
end
assert(not table.concat(output):find(token,1,true))
B.command('config','server','https://new.example.test');assert(B.token=='CHANGE_ME' and ArkadiaRadar.token=='CHANGE_ME' and ArkadiaMob.token=='CHANGE_ME')
local before=#posts;B.command('timer','list','');assert(#posts==before)
B.command('config','token',token);B.command('config','clear','');loadPackage();assert(B.token=='CHANGE_ME' and B.url=='https://new.example.test/api/v1/command')
assert(not table.concat(output):find(token,1,true))
local uninstall=events[B.packageHandler][2]
uninstall(nil,"OtherPackage");checkAliases()
uninstall(nil,"ArkadiaBot");assert(count(aliases)==1 and aliases[unrelatedAlias]);assert(count(events)==1 and events[unrelatedEvent]);assert(count(timers)==0)
loadPackage();checkAliases();assert(count(events)==eventCount)
print('Shared Mudlet config: persistence, legacy cleanup, shared aliases, scoped help, reload/uninstall, all modules, origin changes and no token output PASS')
