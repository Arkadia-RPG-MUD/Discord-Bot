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
local function room()
  local info=gmcp and gmcp.room and gmcp.room.info
  return info and (info.num or info.id or (info.map and info.map.id)) or (amap and amap.curr and amap.curr.id)
end
local function connected() local _,_,ok=getConnectionInfo();return ok==true end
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
  B.request("calendar","list",{domain=d or "all"},function(v,err,status)
    if g~=K.generation then return end
    if err then reportError(err,status,manual);return end
    local function received(x)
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
  B.request("calendar","observe",{domain=d,kind=kind,line=line or "",observed_at=tostring(math.floor(getEpoch()))},function(v,err,status)
    if g~=K.generation then return end
    if err then reportError(err,status,manual);return end
    if type(v.view)~="table" then reportError("Nieprawidlowa odpowiedz synchronizacji.",nil,manual);return end
    K.lastView=v.view
    if manual or not v.accepted or K.lastStatus~=v.view.status then
      if manual or getEpoch()-K.lastErrorAt>=30 then say(B.safeMessage(v.message).." | "..statusLine(v.view));if not v.accepted then K.lastErrorAt=getEpoch() end end
    end
    K.lastStatus=v.view.status
  end)
end
function K.onDate(line)
  if type(line)~="string" or #line>512 then return end
  local l=line:lower()
  local d
  if l:find("rachuby czasu starszego ludu",1,true) then d="ishtar"
  elseif l:find("kalendarza imperialnego",1,true) then d="imperium" end
  if not d or (domain() and domain()~=d) then return end
  K.observedDomain=d
  observation(d,"date",line)
end
function K.onRoom()
  local d,r=domain(),room()
  if K.domain~=d or K.room~=r then
    local changed=K.domain~=d
    K.daylight=nil;K.domain=d;K.room=r
    if changed and d then K.fetch(d,false,false) end
  end
end
function K.onTime()
  if not K.enabled or not connected() then return end
  local d,r=domain(),room()
  local t=gmcp and gmcp.room and gmcp.room.time
  if not d or not r or not t or type(t.daylight)~="boolean" then K.daylight=nil;return end
  if K.domain~=d or K.room~=r then K.daylight=nil;K.domain=d;K.room=r end
  -- A first snapshot or a room/domain change is not a transition.
  if K.daylight~=nil and K.daylight~=t.daylight then observation(d,t.daylight and "dawn" or "dusk") end
  K.daylight=t.daylight
end
function K.start()
  if K.enabled then return end
  K.enabled=true;K.generation=K.generation+1
  K.domain=domain();K.room=room();K.daylight=nil;K.observedDomain=nil
  K.trigger=tempRegexTrigger("^Jest w przybli(?:z|ż)eniu .*$",function() K.onDate(line or matches[1]) end)
  K.handlers={registerAnonymousEventHandler("gmcp.room.info",K.onRoom),registerAnonymousEventHandler("gmcp.room.time",K.onTime)}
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
  K.handlers={};K.daylight=nil;K.domain=nil;K.room=nil;K.observedDomain=nil;K.lastView=nil;K.lastStatus=nil;K.autoStates=nil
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
