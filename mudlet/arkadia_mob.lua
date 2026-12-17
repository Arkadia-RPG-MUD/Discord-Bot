-- Mob Tracker module of the unified ArkadiaBot package. Do not install separately.
if ArkadiaMob and ArkadiaMob.uninstall then ArkadiaMob.uninstall() end
ArkadiaMob = {url="https://bot.example.org/api/v1/mob", token="CHANGE_ME", enabled=false, handlers={}, aliases={}, visits={}, rules={}, locations={}, owners={}, missing={}, batch={}, queue={}, revision=nil, serial=0, mapOn=true, delayMs=500, highlighted={}, byRoom={}, exact={}, words={}}
local M=ArkadiaMob
local pl={ ["ą"]="a",["ć"]="c",["ę"]="e",["ł"]="l",["ń"]="n",["ó"]="o",["ś"]="s",["ź"]="z",["ż"]="z",["Ą"]="A",["Ć"]="C",["Ę"]="E",["Ł"]="L",["Ń"]="N",["Ó"]="O",["Ś"]="S",["Ź"]="Z",["Ż"]="Z" }
local lowerPL={ ["Ą"]="ą",["Ć"]="ć",["Ę"]="ę",["Ł"]="ł",["Ń"]="ń",["Ó"]="ó",["Ś"]="ś",["Ź"]="ź",["Ż"]="ż" }
local function ascii(s) s=tostring(s or ""):gsub("[\194-\244][\128-\191]*",function(c)return pl[c] or "?" end);return (s:gsub("[^\032-\126\n\t]","?")) end
local function text(s) return (ascii(s):gsub("[%c]"," "):gsub("|","/")) end
local function trace(s) if ArkadiaBot and ArkadiaBot.trace then ArkadiaBot.trace("MOB",s) end end
local function say(s) echo("\n[MOB] "..ascii(s).."\n") end
local function norm(s)
 s=tostring(s or ""):lower():gsub("%s+"," "):match("^%s*(.-)%s*$")
 if s:find("[\128-\255]") then
  for a,b in pairs(lowerPL) do s=s:gsub(a,b) end
 end
 return s
end
local function key(kind,room) return norm(kind)..":"..tostring(room) end
local function validRoom(value)
 local id=tonumber(value)
 if id and id>0 and id<=2147483647 and id%1==0 then return id end
end
local function room() return amap and amap.curr and validRoom(amap.curr.id) end
local function connected() local _,_,ok=getConnectionInfo();return ok==true end
local function region(id) local ok,a=pcall(getRoomArea,id);if not ok or not a then return "" end;local o,n=pcall(getRoomAreaName,a);return o and tostring(n or "") or "" end
local function auth() return {Authorization="Bearer "..M.token,["Content-Type"]="application/json",["X-Arkadia-Errors"]="json-v1"} end
local function serialURL(path,query) M.serial=M.serial+1;return M.url..path.."?"..(query or "").."&request="..tostring(M.serial).."-"..tostring(getEpoch()) end
-- Visits are updated in memory immediately. During a fast walk, write the
-- profile at most once per second and flush any outstanding change on stop.
local function writeVisits()
 if M.saveTimer then killTimer(M.saveTimer);M.saveTimer=nil end
 local ok=pcall(table.save,M.file,M.visits)
 if not ok then say("Blad zapisu lokalnych wizyt.") end
 M.lastSave=getEpoch()
end
local function save()
 if M.saveTimer then return end
 local remaining=M.lastSave and 1-(getEpoch()-M.lastSave) or 0
 if remaining<=0 or remaining>1 then writeVisits();return end
 local timer
 timer=tempTimer(remaining,function()
  if M.saveTimer~=timer then return end
  M.saveTimer=nil
  writeVisits()
 end)
 M.saveTimer=timer
end
local function load() local f=io.open(M.file,"r");if f then f:close();local v={};if pcall(table.load,M.file,v) then M.visits=v end end end
local function visit(kind,id,ts) local k=key(kind,id);if (tonumber(M.visits[k]) or 0)<ts then M.visits[k]=ts;return true end;return false end
-- O(1) lookup on movement. Build the indexes once per successful catalogue sync.
local function indexCatalogue()
 local rooms,exact,words={},{},{}
 for _,l in ipairs(M.locations) do
  local id=validRoom(l.room_id)
  if id then
   rooms[id]=rooms[id] or {}
   rooms[id][l.kind]=true
  end
 end
 for _,r in ipairs(M.rules) do
  local target=r.mode=="exact" and exact or r.mode=="word" and words
  if target and type(r.pattern)=="string" and not target[r.pattern] then target[r.pattern]=r.kind end
 end
 M.byRoom,M.exact,M.words=rooms,exact,words
end
local function touch(id,ts)
 local kinds=M.byRoom[id]
 if not kinds then return end
 local changed=false
 for kind in pairs(kinds) do
  if visit(kind,id,ts) then changed=true end
 end
 if changed then save() end
end
local function clearHighlights()
 if not next(M.highlighted) then return end
 for id in pairs(M.highlighted) do pcall(unHighlightRoom,id) end
 M.highlighted={}
 if updateMap then pcall(updateMap) end
end
local function highlight()
 if not M.mapOn then clearHighlights();return end
 local changed=false
 for id in pairs(M.highlighted) do
  if not M.byRoom[id] then
   pcall(unHighlightRoom,id)
   M.highlighted[id]=nil
   changed=true
  end
 end
 for id in pairs(M.byRoom) do
  if not M.highlighted[id] then
   local ok,result=pcall(highlightRoom,id,180,80,255,180,80,255,1,255,255)
   if ok and result~=false then M.highlighted[id]=true;changed=true end
  end
 end
 if changed and updateMap then pcall(updateMap) end
end
local function match(desc)
 local n=norm(desc)
 if M.exact[n] then return M.exact[n] end
 for w in n:gmatch("[^%s%p]+") do
  if M.words[w] then return M.words[w] end
 end
end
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
local function newStats()
 return {detected=0,confirmed=0,moved=0,gone=0,unconfirmed=0,cancelled=0,immediate=0,requests=0}
end
M.stats=newStats()

local function cancelTimer()
 if M.verifyTimer then killTimer(M.verifyTimer) end
 M.verifyTimer=nil
 M.verifyAt=nil
end

local function reject(frame,n,reason)
 local candidate=frame.pending[n]
 if not candidate then return end
 frame.pending[n]=nil
 M.stats[reason]=M.stats[reason]+1
 if reason=="unconfirmed" then
  -- No retry loop on a silent server, even if unrelated lists keep arriving.
  frame.finished[n]=candidate.kind
 end
 if ArkadiaBot and ArkadiaBot.debugEnabled then
  local why=({moved="ruch",gone="mob zniknal lub zmienil opis",
             unconfirmed="brak potwierdzenia GMCP",cancelled="zmiana stanu trackera"})[reason]
  trace("Pominieto: "..why.." | lokacja: "..frame.id.." | "..candidate.kind)
 end
end

local function cancelChecks(reason)
 cancelTimer()
 local frame=M.frame
 if not frame or not frame.pending then return end
 for n in pairs(frame.pending) do reject(frame,n,reason) end
 frame.pending=nil
 frame.finished=nil
end

local function clearFrames()
 cancelChecks("cancelled")
 if M.scanTimer then killTimer(M.scanTimer);M.scanTimer=nil end
 M.batch={}
 M.frame=nil
 M.missing={}
end

function M.setDelay(ms)
 if type(ms)~="number" or ms<0 or ms>5000 or ms%1~=0 then return false end
 if ms~=M.delayMs then
  clearFrames()
  M.delayMs=ms
 end
 return true
end

local function invalidate()
 clearFrames()
 M.queue={}
 M.revision=nil
 M.byRoom={}
 M.exact={}
 M.words={}
end
local function refresh() end
local function flush()
 if not M.enabled or not M.revision or M.pendingPost then return end
 local report=table.remove(M.queue,1);if not report then return end
 if report.revision~=M.revision then return flush() end
 local url=serialURL("/observe","");M.pendingPost={url=url,report=report}
 local ok,ret,err=pcall(function() return postHTTP(yajl.to_string(report),url,auth()) end)
 local failure=requestError(ok,ret,err)
 if failure then reportError("Zapis obserwacji",failure);M.pendingPost=nil;invalidate();return end
 M.postTimeout=tempTimer(15,function() M.pendingPost=nil;M.postTimeout=nil;invalidate();reportError("Zapis obserwacji","Limit czasu odpowiedzi API (15 s). Katalog zostanie odswiezony.");refresh() end)
end
local function enqueue(id,hits)
 local area=region(id)
 -- Bound both the HTTP payload and the number of queued reports.
 for i=1,#hits,20 do
  if #M.queue>=100 then say("Kolejka obserwacji pelna; nowe raporty moga zostac pominiete.");return end
  local descriptions={}
  for j=i,math.min(i+19,#hits) do descriptions[#descriptions+1]=hits[j] end
  M.queue[#M.queue+1]={revision=M.revision,room_id=id,region=area,descriptions=descriptions}
 end
 flush()
end

-- With delay 0 keep the v0.10.15 fast-walk snapshots.
-- Objects.Nums is a membership snapshot. Never pair a later global GMCP
-- table with a room looked up when a timer or HTTP callback happens to run.
local function scan(frame)
 if not M.enabled or not M.revision or not connected() then return end
 local id=frame.id
 local hits,seen,changed={}, {},false
 for _,desc in pairs(frame.objects) do
  local kind=desc and match(desc)
  if kind then
   local k=key(kind,id)
   if frame.present[k] then
    seen[k]=true
   elseif not seen[k] and not (M.byRoom[id] and M.byRoom[id][kind]) then
    hits[#hits+1]=desc
    seen[k]=true
    if visit(kind,id,frame.at) then changed=true end
   end
  end
 end
 if #hits>0 then
  M.stats.detected=M.stats.detected+#hits
  M.stats.immediate=M.stats.immediate+#hits
  trace("Wykrycie bez opoznienia | lokacja: "..id.." | rodzaje: "..#hits)
  enqueue(id,hits)
 end
 frame.present=seen
 return changed
end

-- Coalesce updates within a room, never across room boundaries. A burst of
-- moves uses one timer. Old callbacks cannot consume a new session's batch.
local function scheduleImmediate(frame)
 if not M.enabled or (not M.revision and not M.sync) then return end
 local batch=M.batch
 if frame and not frame.queued then
  if #batch>=100 then trace("Pominieto obserwacje: pelny bufor lokacji.");return end
  frame.queued=true
  batch[#batch+1]=frame
 end
 if M.scanTimer or #batch==0 or not M.revision then return end
 M.scanTimer=tempTimer(0.03,function()
  if M.batch~=batch then return end
  M.scanTimer=nil
  M.batch={}
  local changed=false
  for _,pending in ipairs(batch) do
   pending.queued=false
   if scan(pending) then changed=true end
  end
  if changed then save() end
 end)
end

-- One timer for the next deadline, one outstanding Objects.Nums request per
-- room. No ticking or polling. A data delta or a cached list is never proof.
local REPLY_TIMEOUT=1.5
local MIN_PROBE_INTERVAL=0.25
local function active(frame)
 if not M.enabled or not M.revision or M.frame~=frame or frame.epoch~=M.epoch then return false end
 if not connected() or frame.id~=M.current or frame.id~=room() then
  cancelChecks("moved")
  M.frame=nil
  M.missing={}
  return false
 end
 return true
end

local function plan(frame)
 if not frame.pending then return end
 local first,waiting
 for _,c in pairs(frame.pending) do
  if c.expires then waiting=c.expires
  elseif not first or c.due<first then first=c.due end
 end
 if not first and not waiting then cancelTimer();return end
 local at=waiting or math.max(first,M.nextProbe or 0)
 if M.verifyTimer and M.verifyAt==at then return end
 cancelTimer()
 M.verifyAt=at
 local timer
 timer=tempTimer(math.max(0.001,at-getEpoch()),function()
  if M.verifyTimer~=timer or M.frame~=frame then return end
  M.verifyTimer=nil
  M.verifyAt=nil
  if not active(frame) then return end
  local now=getEpoch()
  if now<at then plan(frame);return end -- Mudlet may fire a timer early.
  if waiting then
   for n,c in pairs(frame.pending) do
    if c.expires and now>=c.expires then reject(frame,n,"unconfirmed") end
   end
  else
   local count=0
   for _,c in pairs(frame.pending) do
    if c.due<=now then c.expires=now+REPLY_TIMEOUT;count=count+1 end
   end
   if count>0 then
    M.nextProbe=now+MIN_PROBE_INTERVAL
    M.stats.requests=M.stats.requests+1
    trace("Sprawdzam GMCP | lokacja: "..frame.id.." | obiekty: "..count)
    local ok,result,err=pcall(sendGMCP,"objects.nums")
    if not ok or result==false or (result==nil and err~=nil) then
     for n,c in pairs(frame.pending) do
      if c.expires then reject(frame,n,"unconfirmed") end
     end
    end
   end
  end
  if M.frame==frame then plan(frame) end
 end)
 M.verifyTimer=timer
end

-- Only a newly delivered membership list after the individual delay can
-- confirm a candidate. Repeated lists before that point keep its deadline.
local function verify(frame,fresh)
 if not frame or not active(frame) then return end
 local now=getEpoch()
 local known=M.byRoom[frame.id]
 local pending=frame.pending
 if pending then
  for n in pairs(pending) do
   if not frame.objects[n] then reject(frame,n,"gone") end
  end
  for n in pairs(frame.finished) do
   if not frame.objects[n] then frame.finished[n]=nil end
  end
 end
 local hits,changed={},false
 for n,desc in pairs(frame.objects) do
  local kind=desc and match(desc)
  local c=pending and pending[n]
  if c and c.kind~=kind then
   reject(frame,n,"gone")
   c=nil
  end
  if kind and known and known[kind] then
   if c then reject(frame,n,"cancelled") end
  elseif c then
   if c.expires and now>=c.expires then
    reject(frame,n,"unconfirmed")
   elseif fresh and now>=c.due then
    pending[n]=nil
    frame.finished[n]=kind
    M.stats.confirmed=M.stats.confirmed+1
    if not frame.present[kind] then
     frame.present[kind]=true
     hits[#hits+1]=desc
     if visit(kind,frame.id,os.time()) then changed=true end
    end
   end
  elseif kind and not frame.present[kind] and (not pending or frame.finished[n]~=kind) then
   if not pending then
    pending={}
    frame.pending=pending
    frame.finished={}
   end
   pending[n]={kind=kind,due=now+M.delayMs/1000}
   M.stats.detected=M.stats.detected+1
   trace("Wykrycie | lokacja: "..frame.id.." | "..kind.." | czekam "..M.delayMs.." ms")
  end
 end
 if changed then save() end
 if #hits>0 then
  trace("Potwierdzenie GMCP | lokacja: "..frame.id.." | rodzaje: "..#hits)
  enqueue(frame.id,hits)
 end
 if M.frame==frame then plan(frame) end
end

local function schedule(frame,fresh)
 if M.delayMs==0 then scheduleImmediate(frame)
 else verify(frame,fresh) end
end

local function description(n)
 local objects=gmcp and gmcp.objects
 local raw=objects and objects.data
 local data=raw and (raw[tostring(n)] or raw[n])
 local team=ateam and ateam.objs and (ateam.objs[n] or ateam.objs[tostring(n)])
 if type(data)=="table" and (data.avatar==true or data.living==false) then return nil end
 if type(team)=="table" then
  if team.avatar==true or team.living==false then return nil end
  if type(team.desc)=="string" and team.desc~="" then return team.desc end
 end
 if type(data)=="table" and data.living==true and type(data.desc)=="string" and data.desc~="" then return data.desc end
 return false -- The list can arrive before ATEAM has parsed the description.
end

-- A description can arrive after the next step, even after the scan timer.
-- Resolve only IDs captured in a membership list. Give late packets one
-- second after leaving, without delaying observations already complete.
local function objectsParsed()
 if not M.enabled or not next(M.missing) then return end
 local changed=false
 local now=getEpoch()
 for n,frame in pairs(M.missing) do
  if frame.objects[n]~=false or (frame.left and now-frame.left>1) then
   M.missing[n]=nil
  else
   local value=description(n)
   if value~=false then
    M.missing[n]=nil
    frame.objects[n]=value
    if value then
     if M.delayMs==0 then scheduleImmediate(frame)
     elseif M.frame==frame then changed=true end
    end
   end
  end
 end
 if changed then verify(M.frame,false) end
end

local function captureList()
 if not M.enabled or not connected() or (not M.revision and not M.sync) then return end
 local id=M.current
 local nums=gmcp and gmcp.objects and gmcp.objects.nums
 if not id or room()~=id or type(nums)~="table" then
  if M.delayMs>0 then cancelChecks("moved");M.frame=nil;M.missing={} end
  trace("Pominieto liste obiektow: brak zgodnej lokacji mappera.")
  return
 end
 local frame=M.frame or {id=id,epoch=M.epoch,present={}}
 local objects,owners={},{}
 -- Rebuild unresolved IDs from this complete list. In immediate mode
 -- a previous room may still be waiting for its last description.
 if M.delayMs>0 and next(M.missing) then M.missing={} end
 for _,raw in pairs(nums) do
  local n=tonumber(raw)
  if n then
   -- An uninterrupted object ID belongs to its first room. A new complete
   -- list without that ID releases it. Different mobs of one kind have
   -- different IDs, so adjacent legitimate spawns remain independent.
   local owner=M.owners[n] or id
   owners[n]=owner
   if owner==id then
    local desc=description(n)
    if desc==false and frame.objects and frame.objects[n] then desc=frame.objects[n] end
    objects[n]=desc
    M.missing[n]=desc==false and frame or nil
   elseif ArkadiaBot and ArkadiaBot.debugEnabled then
    local desc=description(n)
    if desc and match(desc) then trace("Pominieto powtorzony obiekt | lokacja: "..owner.." -> "..id) end
   end
  end
 end
 frame.at=os.time()
 frame.objects=objects
 M.owners=owners
 M.frame=frame
 schedule(frame,true)
 if M.delayMs==0 then objectsParsed() end
end

local function move(_,raw)
 if not M.enabled then return end
 local id=validRoom(raw)
 if raw==nil then id=room() end
 if id==M.current then return end
 if M.delayMs>0 then
  cancelChecks("moved")
  M.missing={}
 elseif M.frame then M.frame.left=getEpoch() end
 M.current=id
 M.arrived=os.time()
 M.epoch=M.epoch+1
 M.frame=nil
 if id then touch(id,M.arrived) end
end

local function finishSync()
 local s=M.sync
 M.sync=nil
 if M.revision~=s.revision then
  cancelChecks("cancelled")
  M.queue={}
 end
 M.rules=s.rules;M.locations=s.locations;M.revision=s.revision
 indexCatalogue()
 if M.frame then touch(M.frame.id,M.arrived) end
 local summary="Synchronizacja zakonczona: "..#M.locations.." lokacji, "..#M.rules.." regul."
 if s.verbose or s.startup then say(summary) else trace(summary) end
 highlight();flush();if M.showAfter then local q=M.showAfter;M.showAfter=nil;M.show(q) end;schedule(M.frame)
end
local function pageRequest(section,offset)
 local s=M.sync;if not s then return end
 s.section=section;s.url=serialURL("/state","section="..section.."&offset="..offset)
 local ok,ret,err=pcall(getHTTP,s.url,auth());local failure=requestError(ok,ret,err);if failure then M.sync=nil;invalidate();M.rules={};M.locations={};clearHighlights();reportError("Synchronizacja katalogu",failure);return end
 M.syncTimeout=tempTimer(20,function() M.sync=nil;invalidate();M.syncTimeout=nil;M.rules={};M.locations={};clearHighlights();say("Limit czasu pobrania katalogu.") end)
end
refresh=function(verbose,startup)
 if not M.enabled then return end
 if M.sync then if verbose then M.sync.verbose=true;say("Synchronizacja juz trwa.") end;return end
 M.sync={rules={},locations={},verbose=verbose==true,startup=startup};if verbose then say("Synchronizacja katalogu...") elseif startup then trace("Start trackera i pobieranie katalogu") end;pageRequest("rules",0)
end
local function periodic() M.refreshTimer=nil;if M.enabled then refresh();M.refreshTimer=tempTimer(60,periodic) end end
local function stop(silent)
 M.enabled=false;invalidate()
 if M.saveTimer then writeVisits() end
 M.lastSave=nil
 M.current=nil;M.owners={};M.rules={};M.locations={};M.sync=nil;M.pendingPost=nil;M.showAfter=nil
 for _,k in ipairs({"refreshTimer","syncTimeout","postTimeout"}) do if M[k] then killTimer(M[k]);M[k]=nil end end
 clearHighlights();if not silent then say("Tracker wylaczony.") end
end
M.stop=stop
function M.start(fresh)
 if M.enabled then return end
 if M.url=="https://bot.example.org/api/v1/mob" and ArkadiaBot and ArkadiaBot.url then M.url=ArkadiaBot.url:gsub("/api/v1/command$","/api/v1/mob") end
 if M.token=="CHANGE_ME" and ArkadiaBot then M.token=ArkadiaBot.token end
 if not M.url:match("^https://[^%s]+/api/v1/mob$") or type(M.token)~="string" or #M.token~=64 then say("Ustaw HTTPS i osobisty token API.");return end
 if not connected() then say("Najpierw polacz sie z gra.");return end
 M.stats=newStats();M.nextProbe=nil
 M.enabled=true;M.current=room();M.arrived=os.time();M.epoch=(M.epoch or 0)+1
 refresh(false,true)
 if fresh then captureList() end
 M.refreshTimer=tempTimer(60,periodic)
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
 if cmd=="stats" then
  local s=M.stats
  local pending=s.detected-s.confirmed-s.moved-s.gone-s.unconfirmed-s.cancelled-s.immediate
  say("Sesja | wykryte: "..s.detected.." | potwierdzone: "..s.confirmed.." | oczekujace: "..pending.." | bez opoznienia: "..s.immediate)
  say("Pominiete | ruch: "..s.moved.." | znikniecie: "..s.gone.." | brak GMCP: "..s.unconfirmed.." | inne: "..s.cancelled.." | zapytania GMCP: "..s.requests)
  return
 end
 if cmd=="on" then M.start() elseif cmd=="off" then stop() elseif cmd=="sync" then if M.enabled then refresh(true) else say("Tracker wylaczony.") end elseif cmd=="list" then if M.enabled then if M.sync or not M.revision then M.showAfter=arg or "";refresh() else M.show(arg) end else say("Tracker wylaczony.") end elseif cmd=="map" then M.mapOn=arg=="on";highlight();say("Mapa "..(M.mapOn and "ON" or "OFF")) elseif cmd=="reset" then M.visits={};writeVisits();say("Wyczyszczono tylko lokalne wizyty.") elseif cmd=="import" then local old={};local ok=pcall(table.load,getMudletHomeDir().."/mob_targets.lua",old);if not ok then say("Brak starej bazy wizyt.");return end;local count=0;for _,l in pairs(old) do if type(l)=="table" and l.kind and tonumber(l.room_id) and tonumber(l.last_visit) then if visit(l.kind,tonumber(l.room_id),tonumber(l.last_visit)) then count=count+1 end end end;writeVisits();say("Zaimportowano lokalne wizyty: "..count) else say("Komendy: on off list sync map delay stats reset import") end
end
M.file=getMudletHomeDir().."/arkadia_mob_visits.lua";load()
local function event(name,fn) M.handlers[#M.handlers+1]=registerAnonymousEventHandler(name,fn) end
event("amapNewLocation",move)
event("setPosition",move)
event("gmcp.objects.nums",captureList)
event("gmcp.objects.data",objectsParsed)
event("gmcp_parsing_finished",objectsParsed)
event("sysGetHttpDone",function(_,url,body) local s=M.sync;if not s or url~=s.url then return end;if M.syncTimeout then killTimer(M.syncTimeout);M.syncTimeout=nil end;local ok,d=pcall(yajl.to_value,body);local failure=ok and applicationError(d);if failure or not ok or type(d)~="table" or type(d.items)~="table" or not tonumber(d.revision) or not tonumber(d.next) then M.sync=nil;invalidate();M.rules={};M.locations={};clearHighlights();reportError("Synchronizacja katalogu",failure or "Nieprawidlowa odpowiedz API (oczekiwano JSON katalogu). Sprawdz serwer.");return end;if s.revision and s.revision~=d.revision then M.sync=nil;invalidate();refresh(s.verbose,s.startup);return end;s.revision=d.revision;for _,x in ipairs(d.items) do s[s.section][#s[s.section]+1]=x end;if d.next>=0 then pageRequest(s.section,d.next) elseif s.section=="rules" then pageRequest("locations",0) else finishSync() end end)
event("sysGetHttpError",function(_,message,url) if M.sync and M.sync.url==url then if M.syncTimeout then killTimer(M.syncTimeout);M.syncTimeout=nil end;M.sync=nil;invalidate();M.rules={};M.locations={};clearHighlights();reportError("Synchronizacja katalogu",httpError(message)) end end)
event("sysPostHttpDone",function(_,url,body) local p=M.pendingPost;if not p or p.url~=url then return end;if M.postTimeout then killTimer(M.postTimeout);M.postTimeout=nil end;M.pendingPost=nil;local ok,d=pcall(yajl.to_value,body);local failure=ok and applicationError(d);if failure or not ok or type(d)~="table" or type(d.added)~="number" then
 reportError("Zapis obserwacji",failure or "Nieprawidlowa odpowiedz API.");invalidate()
 if failure and d.code=="refresh_configuration" then refresh() end
 return
 end
 if ok and type(d)=="table" and d.added~=nil then trace("Zapis obserwacji | dodano: "..d.added);if type(d.added)=="number" and d.added>0 then
 if type(d.added_locations)=="table" and #d.added_locations>0 then
  for _,l in ipairs(d.added_locations) do say("Dodano moba: "..text(l.kind).." | ID: "..tostring(l.room_id).." | "..text(l.region)) end
 else say("Dodano lokacje mobow: "..d.added.." | ID: "..p.report.room_id) end
 refresh()
 end;flush() end end)
event("sysPostHttpError",function(_,message,url) if M.pendingPost and M.pendingPost.url==url then M.pendingPost=nil;if M.postTimeout then killTimer(M.postTimeout);M.postTimeout=nil end;invalidate();local detail,status=httpError(message);reportError("Zapis obserwacji",detail);if status==409 then refresh() end end end)
for _,name in ipairs({"sysDisconnectionEvent","sysConnectionEvent","sysExitEvent"}) do event(name,function() stop(true) end) end
-- Only the shared /bot alias is installed by arkadia_config.lua.
function M.uninstall()
 stop(true)
 for _,id in pairs(M.handlers) do pcall(killAnonymousEventHandler,id) end
 for _,id in pairs(M.aliases) do pcall(killAlias,id) end
 M.handlers={};M.aliases={}
end
