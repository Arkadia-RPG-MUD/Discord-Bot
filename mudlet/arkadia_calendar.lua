-- Distributed calendar client. Only game-issued observations are forwarded.
-- The server owns the clock/date model. Local GMCP is never polled or queried.
if ArkadiaCalendar and ArkadiaCalendar.stop then ArkadiaCalendar.stop() end
ArkadiaCalendar={enabled=false,generation=0,handlers={},lastErrorAt=0}
local K=ArkadiaCalendar
local B=ArkadiaBot
local label={waiting="BRAK SYNC",approximate="PRZYBLIZONY",locked="LOCK",conflict="ROZBIEZNOSC",stale="NIEAKTUALNY"}
local function say(s) echo("\n[KAL] "..B.safeMessage(s).."\n") end
local function domain()
  local info=gmcp and gmcp.room and gmcp.room.info
  local d=info and info.map and info.map.domain
  if type(d)=="string" then d=d:lower();if d=="ishtar" or d=="imperium" then return d end end
end
local function connected() local _,_,ok=getConnectionInfo();return ok==true end
-- GMCP supplies a day/night flag, not a room-specific light level.
-- Match the flag across locations in the same domain.
local function daylightValue(value)
  if value==true or value==1 or value=="1" or value=="true" then return true end
  if value==false or value==0 or value=="0" or value=="false" then return false end
  return nil
end
local function clockSample(v,sentAt)
  if type(v)~="table" or type(v.server_now_ms)~="number" then return end
  local received=getEpoch()
  local rtt=received-sentAt
  if rtt>=0 and rtt<=3 then
    K.clockOffset=v.server_now_ms/1000-(sentAt+received)/2
    K.clockSampleAt=received
  end
end
local function observationTime()
  local now=getEpoch()
  if K.clockOffset and K.clockSampleAt and now-K.clockSampleAt<=900 and now>=K.clockSampleAt then
    now=now+K.clockOffset
  end
  return math.floor(now)
end
local function reportError(err,status,manual)
  if manual or getEpoch()-K.lastErrorAt>=60 then
    say(err);K.lastErrorAt=getEpoch()
  end
  if status==401 or status==403 or status==404 then K.stop();say("Synchronizacja zatrzymana. Sprawdz /bot config test.") end
end
local function statusLine(v)
  return (label[v.status] or "NIEZNANY")..(v.date and v.date~="" and (" | "..v.date.." "..v.hour.." IG | +/-"..tostring(v.uncertainty_seconds).."s RL") or "")
end
local function show(v,rows)
  if type(v)~="table" or type(v.domain)~="string" or type(v.status)~="string" or type(v.events)~="table" then say("Nieprawidlowy format kalendarza. Sprawdz wersje backendu.");return end
  say((v.domain=="ishtar" and "Ishtar" or "Imperium").." | "..statusLine(v))
  if type(v.note)=="string" and v.note~="" then say(v.note) end
  if v.checked_at and v.checked_at>0 then say("Ostatni pomiar: "..math.max(0,math.floor((v.server_now-v.checked_at)/60)).." min temu") end
  if v.gmcp_at and v.gmcp_at>0 then say("Ostatni GMCP: "..(v.gmcp_kind=="dawn" and "wschod" or "zachod").." | "..math.max(0,math.floor((v.server_now-v.gmcp_at)/60)).." min temu") end
  if not rows or #v.events==0 then return end
  echo(string.format("%-30s | %-20s | %-11s | %s\n","SWIETO","DATA IG","TERMIN RL","ZA ILE"))
  echo(string.rep("-",83).."\n")
  for _,e in ipairs(v.events) do
    if type(e)=="table" then
      if e.active then setFgColor(100,220,140) end
      echo(string.format("%-30s | %-20s | %-11s | %s\n",B.safeMessage(e.name),B.safeMessage(e.date),B.safeMessage(e["local"]),e.active and "TRWA" or B.safeMessage(e.remaining)))
      if e.active then resetFormat() end
    end
  end
end
function K.fetch(d,manual,rows)
  local g=K.generation
  local sentAt=getEpoch()
  B.request("calendar","list",{domain=d or "all"},function(v,err,status)
    if g~=K.generation then return end
    if err then reportError(err,status,manual);return end
    local function received(x)
      clockSample(x,sentAt)
      K.lastView=x
      if manual then show(x,rows);return end
      K.autoStates=K.autoStates or {}
      if K.autoStates[x.domain]~=x.status and (x.status=="waiting" or x.status=="stale" or x.status=="conflict") then
        say(x.domain..": "..statusLine(x).." | "..(x.note or "Wpisz /kal sync."))
      end
      if x.domain then K.autoStates[x.domain]=x.status end
    end
    if type(v)=="table" and v.domain then received(v)
    elseif type(v)=="table" and type(v[1])=="table" then
      for _,x in ipairs(v) do received(x) end
    elseif manual then say("Nieprawidlowy format odpowiedzi kalendarza.") end
  end)
end
local function observation(d,kind,line)
  if not K.enabled or not connected() or not d then return end
  local g=K.generation
  local manual=kind=="date"
  local sentAt=getEpoch()
  local observedAt=observationTime()
  if not manual then say("GMCP: "..(kind=="dawn" and "wschod" or "zachod").." ("..d..") - synchronizuje zegar.") end
  B.request("calendar","observe",{domain=d,kind=kind,line=line or "",observed_at=tostring(observedAt)},function(v,err,status)
    if g~=K.generation then return end
    if err then reportError(err,status,true);return end
    if type(v)~="table" or type(v.view)~="table" then reportError("Nieprawidlowa odpowiedz synchronizacji.",nil,manual);return end
    clockSample(v.view,sentAt)
    K.lastView=v.view
    -- Every actual transition gets an acknowledgment, also on an existing LOCK.
    say(B.safeMessage(v.message).." | "..statusLine(v.view))
    if not v.accepted then K.lastErrorAt=getEpoch() end
    K.lastStatus=v.view.status
  end)
end
function K.onDate(line)
  if type(line)~="string" or #line>512 then return end
  local l=line:lower()
  local d
  if l:find("rachuby czasu starszego ludu",1,true) then d="ishtar"
  elseif l:find("kalendarza imperialnego",1,true) then d="imperium" end
  if not d then return end -- the date line identifies the domain even if GMCP info is delayed
  K.observedDomain=d
  observation(d,"date",line)
end
function K.onTime(event)
  if not K.enabled or not connected() then return end
  local d=domain()
  local t=gmcp and gmcp.room and gmcp.room.time
  if not d then K.daylight=nil;K.domain=nil;K.awaitTime=true;return end
  if K.domain~=d then
    -- Do not compare daylight from two different domains. room.info can
    -- precede the new domain's room.time, whose first snapshot is a baseline.
    K.domain=d;K.daylight=nil;K.awaitTime=true
    K.fetch(d,false,false)
  end
  if K.awaitTime and event~="gmcp.room.time" and event~=nil then return end
  local daylight=t and daylightValue(t.daylight)
  if daylight==nil then return end
  K.awaitTime=false
  local old=K.daylight
  K.daylight=daylight -- repeated room.info/objects.data must not resend the edge
  if old~=nil and old~=daylight then observation(d,daylight and "dawn" or "dusk") end
end
function K.onRoom() K.onTime("gmcp.room.info") end
function K.start()
  if K.enabled then return end
  K.enabled=true;K.generation=K.generation+1
  K.domain=domain();K.daylight=nil;K.awaitTime=false;K.observedDomain=nil
  -- Seed a baseline from the latest snapshot on startup (never report it).
  local time=gmcp and gmcp.room and gmcp.room.time
  if K.domain and time then K.daylight=daylightValue(time.daylight) end
  K.trigger=tempRegexTrigger("^Jest w przybli(?:z|ż)eniu .*$",function() K.onDate(line or matches[1]) end)
  K.handlers={
    registerAnonymousEventHandler("gmcp.room.info",K.onRoom),
    registerAnonymousEventHandler("gmcp.room.time",K.onTime),
    registerAnonymousEventHandler("gmcp.objects.data",K.onTime)
  }
  K.fetch(K.domain,false,false)
  local function poll()
    if not K.enabled then return end
    K.fetch(domain(),false,false)
    K.pollTimer=tempTimer(300,poll)
  end
  K.pollTimer=tempTimer(300,poll)
  say("Pasywna synchronizacja wlaczona. /kal - kalendarz, /kal sync - komenda czas.")
end
function K.stop()
  K.enabled=false;K.generation=K.generation+1
  if K.trigger then pcall(killTrigger,K.trigger);K.trigger=nil end
  if K.pollTimer then pcall(killTimer,K.pollTimer);K.pollTimer=nil end
  for _,id in ipairs(K.handlers or {}) do pcall(killAnonymousEventHandler,id) end
  K.handlers={};K.daylight=nil;K.domain=nil;K.awaitTime=nil;K.observedDomain=nil;K.lastView=nil;K.lastStatus=nil;K.autoStates=nil;K.clockOffset=nil;K.clockSampleAt=nil
end
function K.command(cmd,arg)
  if cmd=="sync" then
    if not connected() then say("Zaloguj sie do Arkadii i wpisz /kal sync.");return end
    if not K.enabled then say("Najpierw wlacz synchronizacje: /kal on.");return end
    say("Wysylam komende czas na Twoje zadanie.")
    send("czas") -- only explicit user action; no automatic game commands
    return
  end
  if cmd=="list" or cmd=="status" then
    local d=(arg or ""):lower()
    if d=="" then d=domain() or K.observedDomain;if not d and cmd=="status" then d="all" end end
    if d~="ishtar" and d~="imperium" and d~="all" then say("Nieznana domena. Wpisz czas lub /kal ishtar albo /kal imperium.");return end
    K.fetch(d,true,cmd=="list");return
  end
  say("Uzyj /kal, /kal sync, /kal status, /kal help.")
end
