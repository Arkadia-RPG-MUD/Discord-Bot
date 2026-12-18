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
local epoch=1700000000
function getEpoch() return epoch end
local probes=0
function sendGMCP(name) assert(name=='objects.nums');probes=probes+1 end
function getPlayerRoom() return 42 end
function tempTimer(_,fn) nextID=nextID+1;timers[nextID]=fn;return nextID end
function killTimer(id) timers[id]=nil end
function tempRegexTrigger(regex,fn) nextID=nextID+1;return nextID end
function killTrigger(id) end
function updateMap() end
function getRoomArea() return 1 end
function getRoomAreaName() return "Brokilon" end
function highlightRoom() end
function unHighlightRoom() end
function table.load() end
function table.save() end
local posts,gets={},{}
function postHTTP(data,url,headers) posts[#posts+1]={url=url,headers=headers,data=data};return true end
function getHTTP(url) gets[#gets+1]=url;return true end
-- Only configuration JSON is serialized as text in this mock.
yajl={to_string=function(d)
 if d.server~=nil then return string.format('{"debug":%s,"server":"%s","token":"%s","mob_enabled":%s,"lg_enabled":%s,"bp_enabled":%s,"mob_map":%s,"mob_delay_ms":%d,"radar_enabled":%s,"auto_update":%s,"calendar_enabled":%s,"calendar_system_auto":%s,"calendar_clock":%s,"calendar_clock_x":%d,"calendar_clock_y":%d}',tostring(d.debug),d.server,d.token,tostring(d.mob_enabled),tostring(d.lg_enabled),tostring(d.bp_enabled),tostring(d.mob_map),d.mob_delay_ms or 500,tostring(d.radar_enabled),tostring(d.auto_update),tostring(d.calendar_enabled),tostring(d.calendar_system_auto),tostring(d.calendar_clock),d.calendar_clock_x,d.calendar_clock_y) end;return d
end,to_value=function(s)
 if type(s)=="table" then return s end
 local d={server=s:match('"server":"([^"]*)"'),token=s:match('"token":"([^"]*)"')}
 for _,k in ipairs({"debug","mob_enabled","lg_enabled","bp_enabled","mob_map","radar_enabled","auto_update","calendar_enabled","calendar_system_auto","calendar_clock"}) do local v=s:match('"'..k..'":(%a+)');if v=='true' or v=='false' then d[k]=v=='true' end end
 for _,k in ipairs({"calendar_clock_x","calendar_clock_y","mob_delay_ms"}) do d[k]=tonumber(s:match('"'..k..'":(-?%d+)')) end
 return d
end}
local function loadPackage()
 if arg[2] then dofile(arg[2]);return end
 for _,f in ipairs({'arkadia_bot','arkadia_radar','arkadia_mob','arkadia_registry','arkadia_bp','arkadia_lg','arkadia_updater','arkadia_calendar','arkadia_config'}) do dofile('mudlet/'..f..'.lua') end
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
assert(ArkadiaMob.mapOn, "Fresh profile should enable mob highlights")
assert(table.concat(output):find("Nastepny krok: /bot config server",1,true))
assert(table.concat(output):find("/bot config token TOKEN",1,true))
assert(mob_tracker==nil and not old.config.auto_add_enabled and old.cleared)
assert(not aliases[legacyAlias] and not events[legacyEvent] and not timers[legacyTimer])
local function checkAliases()
 assert(count(aliases)==7 and aliases[unrelatedAlias])
 assert(aliases[ArkadiaBot.shortAliases.lg] and aliases[ArkadiaBot.shortAliases.bp])
 local a=assert(aliases[ArkadiaBot.configAlias]);assert(a.regex=="^/bot(?:\\s+(.*))?\\s*$")
 assert(aliases[ArkadiaBot.shortAliases.mob].regex=="^/mob(?:\\s+(.*))?$")
 assert(aliases[ArkadiaBot.shortAliases.radar].regex=="^/radar(?:\\s+(.*))?$")
end
local function runAlias(id,raw)
 matches={raw,raw:match("^%S+%s+(.*)$") or ""}; aliases[id].fn()
end
checkAliases();local eventCount=count(events)
local B=ArkadiaBot;local token=string.rep('a',64)
local function deliver(name,...)
 local ids={};for id,e in pairs(events) do if e[1]==name and type(e[2])=="function" then ids[#ids+1]=id end end
 table.sort(ids);for _,id in ipairs(ids) do if events[id] then events[id][2](name,...) end end
end
local beforeDebug=#posts
runAlias(B.configAlias,"/bot debug")
assert(not B.debugEnabled and output[#output]:find("Debug: OFF",1,true))
runAlias(B.configAlias,"/bot debug on")
assert(B.debugEnabled and #posts==beforeDebug)
runAlias(B.configAlias,"/bot debug off")
assert(not B.debugEnabled and #posts==beforeDebug)
local beforeTypo=#posts
runAlias(B.configAlias,"/bot updat")
assert(#posts==beforeTypo and output[#output]:find("Czy chodzilo o /bot update?",1,true))
local n=#posts;runAlias(B.configAlias,'/bot help');assert(#posts==n and output[#output]:find('/bot config server',1,true))

B.command('config','token',token);assert(B.token=='CHANGE_ME')
B.command('config','server','http://bad.test');assert(B.url=='')
B.command('config','server','https://server.example.test/');assert(B.url=='https://server.example.test/api/v1/command')
B.command('config','token',token);assert(B.token==token and ArkadiaMob.token==token and ArkadiaRadar.token==token)
assert(ArkadiaMob.url=='https://server.example.test/api/v1/mob' and ArkadiaRadar.url=='https://server.example.test/api/v1/map/position')
assert(#posts==1 and posts[1].data.command=="modules")
deliver("sysPostHttpError","Error transferring - server replied with status code 401",posts[1].url)
assert(output[#output]:find("HTTP 401",1,true))
B.command("config","test","");assert(#posts==2 and posts[2].data.command=="modules")
deliver("sysPostHttpDone",posts[2].url,{modules={"timer","mob","map"},version="v0.9.8",account="player"})
assert(output[#output]:find("Test serwera i tokenu: OK",1,true) and output[#output]:find("Konto: player",1,true))
runAlias(B.configAlias,'/bot timer list');assert(#posts==3 and posts[3].headers.Authorization=='Bearer '..token)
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

-- Login lifecycle, permissions, persistence and sync exactly once per initial session.
local function fire(name,...)
 local ids={};for id,e in pairs(events) do if e[1]==name and type(e[2])=="function" then ids[#ids+1]=id end end
 table.sort(ids);for _,id in ipairs(ids) do if events[id] then events[id][2](name,...) end end
end
B.command('config','token',token)
B.command('mob','map','off')
assert(ArkadiaMob.delayMs==500)
runAlias(B.shortAliases.mob,'/mob delay')
assert(output[#output]:find('500 ms',1,true))
runAlias(B.configAlias,'/bot mob delay 900')
loadPackage();assert(ArkadiaMob.delayMs==900)
for _,bad in ipairs({"-1","5001","20.2","2 ms","abc"}) do
 runAlias(B.shortAliases.mob,'/mob delay '..bad)
 assert(ArkadiaMob.delayMs==900 and output[#output]:find("0-5000",1,true))
end
runAlias(B.shortAliases.mob,'/mob delay 0')
loadPackage();assert(ArkadiaMob.delayMs==0)
runAlias(B.shortAliases.mob,'/mob delay 500')
loadPackage();assert(ArkadiaMob.delayMs==500)
assert(not ArkadiaMob.mapOn, 'Explicit map OFF must survive reload')
amap={curr={id=42}};gmcp={objects={nums={}}}
fire('sysConnectionEvent')
local p0,g0=#posts,#gets
fire('gmcp.objects.nums');fire('gmcp.objects.nums')
assert(#posts==p0+1 and #gets==g0 and not ArkadiaMob.enabled)
local startup=posts[#posts].url
fire('sysPostHttpDone',startup,{modules={'mob','map'}})
assert(ArkadiaMob.enabled and not ArkadiaRadar.enabled and not ArkadiaMob.mapOn and #gets==g0+1)
-- During the initial rules fetch, the mapper advances and repeats the old
-- object. Test the actual registered handlers, also in the packaged script.
ateam={objs={[375]={desc="wielka wiwerna"}}}
gmcp.objects.nums={375}
fire('gmcp.objects.nums');assert(#gets==g0+1)
amap.curr.id=43
fire('amapNewLocation',43)
fire('gmcp.objects.nums')
fire('sysGetHttpDone',gets[#gets],{revision=1,items={{kind="wiwerna",mode="word",pattern="wiwerna"}},next=-1})
fire('sysGetHttpDone',gets[#gets],{revision=1,items={},next=-1})
assert(table.concat(output):find('Synchronizacja zakonczona: 0 lokacji, 1 regul.',1,true))
assert(not ArkadiaMob.verifyTimer and not ArkadiaMob.scanTimer and #posts==p0+1)
assert(not ArkadiaMob.visits["wiwerna:42"] and not ArkadiaMob.visits["wiwerna:43"])
ateam.objs[376]={desc="inna wiwerna"}
gmcp.objects.nums={376}
fire('gmcp.objects.nums')
local scan=assert(ArkadiaMob.verifyTimer)
local runScan=assert(timers[scan]);timers[scan]=nil
epoch=epoch+0.5;runScan()
assert(probes==1 and #posts==p0+1 and not ArkadiaMob.visits["wiwerna:43"])
fire('gmcp_parsing_finished')
assert(#posts==p0+1)
fire('gmcp.objects.nums')
assert(#posts==p0+2 and posts[#posts].data.room_id==43 and #ArkadiaMob.queue==0)
assert(not ArkadiaMob.visits["wiwerna:42"] and ArkadiaMob.visits["wiwerna:43"])
runAlias(B.shortAliases.mob,"/mob stats")
assert(output[#output]:find("zapytania GMCP: 1",1,true))
runAlias(B.configAlias,"/bot mob status")
assert(output[#output]:find("500 ms",1,true))
fire('sysPostHttpDone',posts[#posts].url,{added=0})
ateam=nil;gmcp.objects.nums={};amap.curr.id=42
fire("amapNewLocation",42);fire("gmcp.objects.nums")
B.command('mob','map','on');B.command('map','on','');assert(ArkadiaRadar.enabled and ArkadiaMob.mapOn)
B.command('mob','off','');assert(not ArkadiaMob.enabled)
fire('sysDisconnectionEvent');assert(not ArkadiaRadar.enabled)
-- Reload with fresh login, retaining explicit OFF and map preference.
gmcp=nil;loadPackage();assert(not ArkadiaMob.enabled and not ArkadiaRadar.enabled and ArkadiaMob.mapOn)
gmcp={objects={nums={}}};fire('sysConnectionEvent');fire('gmcp.objects.nums')
fire('sysPostHttpDone',posts[#posts].url,{modules={'mob','map'}})
assert(not ArkadiaMob.enabled and ArkadiaRadar.enabled and ArkadiaMob.mapOn)
B.command('map','off','');B.command('mob','on','');assert(ArkadiaMob.enabled and not ArkadiaRadar.enabled)
-- A restricted account must not start a hidden module, even with saved ON.
fire('sysDisconnectionEvent');fire('sysConnectionEvent');fire('gmcp.objects.nums')
local ng=#gets;fire('sysPostHttpDone',posts[#posts].url,{modules={'timer'}})
assert(not ArkadiaMob.enabled and not ArkadiaRadar.enabled and #gets==ng)
runAlias(B.shortAliases.mob,"/mob delay 10")
assert(ArkadiaMob.delayMs==500 and output[#output]:find("Brak dostepu",1,true))
print('Auto-start, saved ON/OFF/map, reconnect, initial sync and permission gating PASS')

-- Updater preference is separate from network checks, persisted across reloads.
B.command('update','off');assert(B.updater.auto==false)
loadPackage();assert(B.updater.auto==false)
B.command('update','on');loadPackage();assert(B.updater.auto==true)
print('Updater auto preference persists PASS')

-- Clock settings are saved per profile, independently of synchronization.
gmcp={room={info={map={domain="Ishtar"}},time={daylight=true}},objects={nums={}}}
fire("sysConnectionEvent");fire("gmcp.objects.nums")
fire("sysPostHttpDone",posts[#posts].url,{modules={"calendar"}})
assert(ArkadiaCalendar.enabled and ArkadiaCalendar.clockWanted)
assert(ArkadiaCalendar.autoSystem==false)
runAlias(B.shortAliases.calendar,"/kal system auto on")
assert(ArkadiaCalendar.autoSystem and posts[#posts].data.command=="list")
runAlias(B.shortAliases.calendar,"/kal zegar off")
assert(not ArkadiaCalendar.clockWanted and ArkadiaCalendar.enabled)
runAlias(B.shortAliases.calendar,"/kal zegar pozycja 24 72")
assert(ArkadiaCalendar.clockX==24 and ArkadiaCalendar.clockY==72)
gmcp=nil;loadPackage()
assert(not ArkadiaCalendar.clockWanted and ArkadiaCalendar.clockX==24 and ArkadiaCalendar.clockY==72)
gmcp={room={info={map={domain="Ishtar"}},time={daylight=true}},objects={nums={}}}
fire("sysConnectionEvent");fire("gmcp.objects.nums")
fire("sysPostHttpDone",posts[#posts].url,{modules={"calendar"}})
assert(ArkadiaCalendar.autoSystem==true)
runAlias(B.shortAliases.calendar,"/kal system auto status")
assert(output[#output]:find("Ciemnosci: ON",1,true))
runAlias(B.shortAliases.calendar,"/kal system auto off")
assert(ArkadiaCalendar.autoSystem==false)
runAlias(B.shortAliases.calendar,"/kal zegar reset")
runAlias(B.shortAliases.calendar,"/kal zegar on")
assert(ArkadiaCalendar.clockWanted and ArkadiaCalendar.clockX==-1 and ArkadiaCalendar.clockY==-1)
runAlias(B.shortAliases.calendar,"/kal off")
assert(not ArkadiaCalendar.enabled and ArkadiaCalendar.clockWanted)
print("Calendar clock: default ON, per-profile visibility/position, reload, reset and independent sync PASS")

-- Reconnect outside mapper coverage with only room.time.
runAlias(B.shortAliases.calendar,"/kal on")
fire("sysDisconnectionEvent")
gmcp={room={time={daylight=false}}};amap=nil
fire("sysConnectionEvent")
local initial=#posts
fire("gmcp.room.time");fire("gmcp.room.time")
assert(#posts==initial+1)
fire("sysPostHttpDone",posts[#posts].url,{modules={"calendar"}})
assert(ArkadiaCalendar.enabled and #posts==initial+2)
local body=posts[#posts].data
assert(body.module=="calendar" and body.command=="list" and body.params.domain=="all")
assert(not ArkadiaMob.enabled and not ArkadiaRadar.enabled)
print("GMCP-only startup without mapper: one access check and one calendar fetch PASS")

local countBefore=#posts
runAlias(B.configAlias,"/bot debug on")
assert(B.debugEnabled and #posts==countBefore and ArkadiaCalendar.enabled)
runAlias(B.configAlias,"/bot debug off extra")
assert(B.debugEnabled)
runAlias(B.configAlias,"/bot debug status")
assert(output[#output]:find("Debug: ON",1,true))
B.trace("TEST","Bearer secret-value "..token)
assert(output[#output]:find("[UKRYTO]",1,true) and not output[#output]:find("secret-value",1,true))
local apiURL=B.request("timer","list",{private="private-param"},function()end)
B.onDone("sysPostHttpDone",apiURL,{private="private-body"})
local msg=output[#output]
assert(msg:find("[DEBUG][API]",1,true) and msg:find("timer list",1,true) and msg:find(" ms",1,true))
assert(not msg:find("private",1,true) and not msg:find("https://",1,true))
gmcp=nil;loadPackage()
assert(B.debugEnabled and not table.concat(output):find(token,1,true))
runAlias(B.configAlias,"/bot debug off")
local quiet=#output;B.trace("TEST","hidden")
assert(#output==quiet and not B.debugEnabled)
loadPackage();assert(not B.debugEnabled)
print("Local debug toggle, reload, secret redaction, API metadata and quiet mode PASS")

-- Both registries use the same credentials, but separate account permissions
-- and profile switches. No map is needed to read the shared state.
local function registryLogin(acl)
  fire("sysConnectionEvent")
  fire("gmcp.room.time")
  local n=#posts
  assert(posts[n].data.command=="modules")
  fire("sysPostHttpDone",posts[n].url,{modules=acl,admin=true})
  for i=n+1,#posts do
    assert(posts[i].data.command=="state")
    B.onDone(nil,posts[i].url,{revision=1,next=-1,items={}})
  end
  return #posts-n
end
assert(registryLogin({"lg","bp"})==2)
assert(B.registry.lg.revision==1 and B.registry.bp.revision==1 and B.registry.admin)
checkHelp(B.shortAliases.lg,"/lg help","lg")
checkHelp(B.shortAliases.bp,"/bp help","bp")
runAlias(B.shortAliases.lg,"/lg off")
runAlias(B.shortAliases.bp,"/bp off")
loadPackage()
assert(registryLogin({"lg","bp"})==0)
runAlias(B.shortAliases.bp,"/bp on")
assert(posts[#posts].data.module=="bp")
local late=posts[#posts].url
fire("sysDisconnectionEvent")
B.onDone(nil,late,{revision=4,next=-1,items={}})
assert(not B.registry.bp.revision)
assert(registryLogin({"lg"})==0)
local beforeDenied=#posts
runAlias(B.shortAliases.bp,"/bp sync")
assert(#posts==beforeDenied and output[#output]:find("Brak dostepu",1,true))
runAlias(B.shortAliases.lg,"/lg on")
assert(posts[#posts].data.module=="lg")
B.onDone(nil,posts[#posts].url,{revision=4,next=-1,items={}})
amap={curr={id=321}}
matches={"/lg_sprawdz","sprawdz"};aliases[B.shortAliases.lg].fn()
assert(B.registry.lg.capture)
fire("amapNewLocation")
assert(not B.registry.lg.capture)
B.uninstall()
assert(count(aliases)==1 and count(events)==1 and count(timers)==0)
print("Registry: separate permissions, shared aliases, saved switches, stale response, movement and uninstall PASS")
