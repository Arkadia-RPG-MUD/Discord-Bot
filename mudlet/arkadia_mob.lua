-- Mob Tracker module of the unified ArkadiaBot package. Do not install separately.
if ArkadiaMob and ArkadiaMob.uninstall then ArkadiaMob.uninstall() end
ArkadiaMob = {url="https://bot.example.org/api/v1/mob", token="CHANGE_ME", enabled=false, handlers={}, aliases={}, visits={}, rules={}, locations={}, present={}, queue={}, revision=nil, serial=0, mapOn=true, highlighted={}}
local M=ArkadiaMob
local pl={ ["ą"]="a",["ć"]="c",["ę"]="e",["ł"]="l",["ń"]="n",["ó"]="o",["ś"]="s",["ź"]="z",["ż"]="z",["Ą"]="A",["Ć"]="C",["Ę"]="E",["Ł"]="L",["Ń"]="N",["Ó"]="O",["Ś"]="S",["Ź"]="Z",["Ż"]="Z" }
local lowerPL={ ["Ą"]="ą",["Ć"]="ć",["Ę"]="ę",["Ł"]="ł",["Ń"]="ń",["Ó"]="ó",["Ś"]="ś",["Ź"]="ź",["Ż"]="ż" }
local function ascii(s) s=tostring(s or ""):gsub("[\194-\244][\128-\191]*",function(c)return pl[c] or "?" end);return (s:gsub("[^\032-\126\n\t]","?")) end
local function text(s) return (ascii(s):gsub("[%c]"," "):gsub("|","/")) end
local function trace(s) if ArkadiaBot and ArkadiaBot.trace then ArkadiaBot.trace("MOB",s) end end
local function say(s) echo("\n[MOB] "..ascii(s).."\n") end
local function norm(s) s=tostring(s or ""):lower():gsub("%s+"," "):match("^%s*(.-)%s*$"); for a,b in pairs(lowerPL) do s=s:gsub(a,b) end;return s end
local function key(kind,room) return norm(kind)..":"..tostring(room) end
local function room() return amap and amap.curr and tonumber(amap.curr.id) end
local function connected() local _,_,ok=getConnectionInfo();return ok==true end
local function region(id) local ok,a=pcall(getRoomArea,id);if not ok or not a then return "" end;local o,n=pcall(getRoomAreaName,a);return o and tostring(n or "") or "" end
local function auth() return {Authorization="Bearer "..M.token,["Content-Type"]="application/json",["X-Arkadia-Errors"]="json-v1"} end
local function serialURL(path,query) M.serial=M.serial+1;return M.url..path.."?"..(query or "").."&request="..tostring(M.serial).."-"..tostring(getEpoch()) end
local function save() local ok=pcall(table.save,M.file,M.visits);if not ok then say("Blad zapisu lokalnych wizyt.") end end
local function load() local f=io.open(M.file,"r");if f then f:close();local v={};if pcall(table.load,M.file,v) then M.visits=v end end end
local function visit(kind,id,ts) local k=key(kind,id);if (tonumber(M.visits[k]) or 0)<ts then M.visits[k]=ts;return true end;return false end
local function touch(id,ts) local changed=false;for _,l in ipairs(M.locations) do if tonumber(l.room_id)==id and visit(l.kind,id,ts or os.time()) then changed=true end end;if changed then save() end end
local function clearHighlights() for id in pairs(M.highlighted) do pcall(unHighlightRoom,id) end;M.highlighted={};if updateMap then pcall(updateMap) end end
local function highlight() clearHighlights();if not M.mapOn then return end;for _,l in ipairs(M.locations) do local id=tonumber(l.room_id);if id and not M.highlighted[id] then local ok=pcall(highlightRoom,id,180,80,255,180,80,255,1,255,255);if ok then M.highlighted[id]=true end end end;if updateMap then pcall(updateMap) end end
local function match(desc) local n=norm(desc);for _,r in ipairs(M.rules) do if r.mode=="exact" and r.pattern==n then return r.kind end end;for w in n:gmatch("[^%s%p]+") do for _,r in ipairs(M.rules) do if r.mode=="word" and r.pattern==w then return r.kind end end end end
local function httpError(message)
 if ArkadiaBot and ArkadiaBot.httpError then return ArkadiaBot.httpError(message) end
 return "Blad HTTP."
end
local function applicationError(data)
 return ArkadiaBot and ArkadiaBot.applicationError and ArkadiaBot.applicationError(data) or nil
end
local function requestError(ok,ret,err)
 if not ok then return httpError(ret) end
 if ret==false or (ret==nil and err~=nil) then return httpError(err or "Mudlet odrzucil zadanie.") end
end
local function reportError(operation,reason)
 local detail=operation..": "..reason
 if M.lastErrorText~=detail or not M.lastError or getEpoch()-M.lastError>=30 then
  say(detail);M.lastError=getEpoch();M.lastErrorText=detail
 end
end
local function refresh() end
local function flush()
 if not M.enabled or not M.revision or M.pendingPost then return end
 local report=table.remove(M.queue,1);if not report then return end
 if report.revision~=M.revision then return flush() end
 local url=serialURL("/observe","");M.pendingPost={url=url,report=report}
 local ok,ret,err=pcall(function() return postHTTP(yajl.to_string(report),url,auth()) end)
 local failure=requestError(ok,ret,err)
 if failure then reportError("Zapis obserwacji",failure);M.pendingPost=nil;M.present={};M.queue={};M.revision=nil;return end
 M.postTimeout=tempTimer(15,function() M.pendingPost=nil;M.postTimeout=nil;M.present={};M.queue={};M.revision=nil;reportError("Zapis obserwacji","Limit czasu odpowiedzi API (15 s). Katalog zostanie odswiezony.");refresh() end)
end
local function scan()
 M.scanTimer=nil
 local id=room();if not M.enabled or not M.revision or M.awaiting or not connected() or not id or id~=M.current then return end
 local hits,seen,sent,changed={}, {},{},false
 for _,raw in pairs(gmcp and gmcp.objects and gmcp.objects.nums or {}) do
   local n=tonumber(raw);local obj=n and ateam and ateam.objs and ateam.objs[n];local fromTeam=obj~=nil
   if not obj and n and gmcp.objects.data then obj=gmcp.objects.data[tostring(n)] or gmcp.objects.data[n] end
   if type(obj)=="table" and type(obj.desc)=="string" and obj.avatar~=true and (fromTeam or obj.living==true) then
     local kind=match(obj.desc);if kind then local k=key(kind,id);seen[k]=true;if not M.present[k] then if #hits<20 and not sent[k] then hits[#hits+1]=obj.desc;sent[k]=true end;if visit(kind,id,os.time()) then changed=true end end end
   end
 end
 if changed then save() end
 -- One report per newly present kind/room. Server revalidates the full description.
 if #hits>0 then
   if #M.queue>=100 then say("Kolejka obserwacji pelna; nowe raporty moga zostac pominiete.");return end
   M.queue[#M.queue+1]={revision=M.revision,room_id=id,region=region(id),descriptions=hits}
   for k in pairs(sent) do M.present[k]=true end
   for k in pairs(M.present) do if not seen[k] then M.present[k]=nil end end
   flush()
 else M.present=seen end
end
local function schedule() if M.scanTimer then killTimer(M.scanTimer) end;M.scanTimer=tempTimer(0.03,scan) end
local function finishSync()
 local s=M.sync;M.sync=nil;if M.revision~=s.revision then M.queue={} end;M.rules=s.rules;M.locations=s.locations;M.revision=s.revision
 if M.current and not M.awaiting then touch(M.current,M.arrived) end
 local summary="Synchronizacja zakonczona: "..#M.locations.." lokacji, "..#M.rules.." regul."
 if s.verbose or s.startup then say(summary) else trace(summary) end
 highlight();flush();if M.showAfter then local q=M.showAfter;M.showAfter=nil;M.show(q) end;schedule()
end
local function pageRequest(section,offset)
 local s=M.sync;if not s then return end
 s.section=section;s.url=serialURL("/state","section="..section.."&offset="..offset)
 local ok,ret,err=pcall(getHTTP,s.url,auth());local failure=requestError(ok,ret,err);if failure then M.sync=nil;M.revision=nil;M.rules={};M.locations={};clearHighlights();reportError("Synchronizacja katalogu",failure);return end
 M.syncTimeout=tempTimer(20,function() M.sync=nil;M.revision=nil;M.syncTimeout=nil;M.rules={};M.locations={};clearHighlights();say("Limit czasu pobrania katalogu.") end)
end
refresh=function(verbose,startup)
 if not M.enabled then return end
 if M.sync then if verbose then M.sync.verbose=true;say("Synchronizacja juz trwa.") end;return end
 M.sync={rules={},locations={},verbose=verbose==true,startup=startup};if verbose then say("Synchronizacja katalogu...") elseif startup then trace("Start trackera i pobieranie katalogu") end;pageRequest("rules",0)
end
local function periodic() M.refreshTimer=nil;if M.enabled then refresh();M.refreshTimer=tempTimer(60,periodic) end end
local function stop(silent)
 M.enabled=false;M.revision=nil;M.rules={};M.locations={};M.present={};M.queue={};M.sync=nil;M.pendingPost=nil;M.showAfter=nil
 for _,k in ipairs({"scanTimer","refreshTimer","syncTimeout","postTimeout"}) do if M[k] then killTimer(M[k]);M[k]=nil end end
 clearHighlights();if not silent then say("Tracker wylaczony.") end
end
M.stop=stop
function M.start(fresh)
 if M.enabled then return end
 if M.url=="https://bot.example.org/api/v1/mob" and ArkadiaBot and ArkadiaBot.url then M.url=ArkadiaBot.url:gsub("/api/v1/command$","/api/v1/mob") end
 if M.token=="CHANGE_ME" and ArkadiaBot then M.token=ArkadiaBot.token end
 if not M.url:match("^https://[^%s]+/api/v1/mob$") or type(M.token)~="string" or #M.token~=64 then say("Ustaw HTTPS i osobisty token API.");return end
 if not connected() then say("Najpierw polacz sie z gra.");return end
 M.enabled=true;M.current=room();M.arrived=os.time();M.epoch=(M.epoch or 0)+1;M.awaiting=not fresh;M.present={};refresh(false,true);M.refreshTimer=tempTimer(60,periodic)
end
function M.show(filter)
 if not M.revision then say("Brak aktualnego katalogu. Uzyj /bot mob on.");return end
 filter=norm(filter);local rows={};local current=room()
 for _,l in ipairs(M.locations) do if filter=="" or norm(l.kind)==filter then
  local id=tonumber(l.room_id);local d=nil;if id and current then if id==current then d=0 else local ok,found=pcall(getPath,current,id);if ok and found and type(speedWalkPath)=="table" then d=#speedWalkPath end end end
  rows[#rows+1]={l=l,d=d or math.huge,ts=tonumber(M.visits[key(l.kind,id)])}
 end end
 table.sort(rows,function(a,b) if a.d~=b.d then return a.d<b.d end;if a.l.kind~=b.l.kind then return a.l.kind<b.l.kind end;return a.l.room_id<b.l.room_id end)
 echo("\nRODZAJ                   | ID       | ODL.  | OSTATNIA WIZYTA | REGION\n"..string.rep("-",82).."\n")
 for _,r in ipairs(rows) do local l=r.l;local age="nigdy";if r.ts then local sec=math.max(0,os.time()-r.ts);age=string.format("%dd %02dh %02dm",math.floor(sec/86400),math.floor(sec/3600)%24,math.floor(sec/60)%60) end
  local id=tonumber(l.room_id);setFgColor(100,190,255);echoLink(string.format("%-24s",text(l.kind)),function() expandAlias("/idz "..id) end,"Idz do lokacji "..id,true);resetFormat();echo(string.format(" | %-8d | %5s | %-15s | %s\n",id,r.d==math.huge and "-" or tostring(r.d),age,text(l.region)))
 end
 say("Lokacje: "..#rows..". Wizyty tylko lokalnie.")
end
function M.command(cmd,arg)
 if cmd=="on" then M.start() elseif cmd=="off" then stop() elseif cmd=="sync" then if M.enabled then refresh(true) else say("Tracker wylaczony.") end elseif cmd=="list" then if M.enabled then if M.sync or not M.revision then M.showAfter=arg or "";refresh() else M.show(arg) end else say("Tracker wylaczony.") end elseif cmd=="map" then M.mapOn=arg=="on";highlight();say("Mapa "..(M.mapOn and "ON" or "OFF")) elseif cmd=="reset" then M.visits={};save();say("Wyczyszczono tylko lokalne wizyty.") elseif cmd=="import" then local old={};local ok=pcall(table.load,getMudletHomeDir().."/mob_targets.lua",old);if not ok then say("Brak starej bazy wizyt.");return end;local count=0;for _,l in pairs(old) do if type(l)=="table" and l.kind and tonumber(l.room_id) and tonumber(l.last_visit) then if visit(l.kind,tonumber(l.room_id),tonumber(l.last_visit)) then count=count+1 end end end;save();say("Zaimportowano lokalne wizyty: "..count) else say("Komendy: on off list sync map reset import") end
end
M.file=getMudletHomeDir().."/arkadia_mob_visits.lua";load()
local function event(name,fn) M.handlers[#M.handlers+1]=registerAnonymousEventHandler(name,fn) end
event("amapNewLocation",function(_,id) if not M.enabled then return end;M.current=tonumber(id) or room();M.arrived=os.time();M.epoch=(M.epoch or 0)+1;M.awaiting=true;M.present={};if M.scanTimer then killTimer(M.scanTimer);M.scanTimer=nil end;if M.current then touch(M.current) end end)
event("gmcp.objects.nums",function() if M.enabled then M.current=room();M.awaiting=false;schedule() end end)
event("gmcp_parsing_finished",function() if M.enabled and not M.awaiting then schedule() end end)
event("sysGetHttpDone",function(_,url,body) local s=M.sync;if not s or url~=s.url then return end;if M.syncTimeout then killTimer(M.syncTimeout);M.syncTimeout=nil end;local ok,d=pcall(yajl.to_value,body);local failure=ok and applicationError(d);if failure or not ok or type(d)~="table" or type(d.items)~="table" or not tonumber(d.revision) or not tonumber(d.next) then M.sync=nil;M.revision=nil;M.queue={};M.present={};M.rules={};M.locations={};clearHighlights();reportError("Synchronizacja katalogu",failure or "Nieprawidlowa odpowiedz API (oczekiwano JSON katalogu). Sprawdz serwer.");return end;if s.revision and s.revision~=d.revision then M.sync=nil;M.revision=nil;refresh(s.verbose,s.startup);return end;s.revision=d.revision;for _,x in ipairs(d.items) do s[s.section][#s[s.section]+1]=x end;if d.next>=0 then pageRequest(s.section,d.next) elseif s.section=="rules" then pageRequest("locations",0) else finishSync() end end)
event("sysGetHttpError",function(_,message,url) if M.sync and M.sync.url==url then if M.syncTimeout then killTimer(M.syncTimeout);M.syncTimeout=nil end;M.sync=nil;M.revision=nil;M.queue={};M.present={};M.rules={};M.locations={};clearHighlights();reportError("Synchronizacja katalogu",httpError(message)) end end)
event("sysPostHttpDone",function(_,url,body) local p=M.pendingPost;if not p or p.url~=url then return end;if M.postTimeout then killTimer(M.postTimeout);M.postTimeout=nil end;M.pendingPost=nil;local ok,d=pcall(yajl.to_value,body);local failure=ok and applicationError(d);if failure or not ok or type(d)~="table" or type(d.added)~="number" then
 reportError("Zapis obserwacji",failure or "Nieprawidlowa odpowiedz API.");M.present={};M.queue={};M.revision=nil
 if failure and d.code=="refresh_configuration" then refresh() end
 return
 end
 if ok and type(d)=="table" and d.added~=nil then trace("Zapis obserwacji | dodano: "..d.added);if type(d.added)=="number" and d.added>0 then
 if type(d.added_locations)=="table" and #d.added_locations>0 then
  for _,l in ipairs(d.added_locations) do say("Dodano moba: "..text(l.kind).." | ID: "..tostring(l.room_id).." | "..text(l.region)) end
 else say("Dodano lokacje mobow: "..d.added.." | ID: "..p.report.room_id) end
 refresh()
 end;flush();schedule() end end)
event("sysPostHttpError",function(_,message,url) if M.pendingPost and M.pendingPost.url==url then M.pendingPost=nil;if M.postTimeout then killTimer(M.postTimeout);M.postTimeout=nil end;M.present={};M.queue={};M.revision=nil;local detail,status=httpError(message);reportError("Zapis obserwacji",detail);if status==409 then refresh() end end end)
for _,name in ipairs({"sysDisconnectionEvent","sysConnectionEvent","sysExitEvent"}) do event(name,function() stop(true) end) end
-- Only the shared /bot alias is installed by arkadia_config.lua.
function M.uninstall()
 stop(true)
 for _,id in pairs(M.handlers) do pcall(killAnonymousEventHandler,id) end
 for _,id in pairs(M.aliases) do pcall(killAlias,id) end
 M.handlers={};M.aliases={}
end
