-- Distributed calendar client. Only game-issued observations are forwarded.
-- The server owns the clock/date model. Local GMCP is never polled or queried.
if ArkadiaCalendar and ArkadiaCalendar.stop then ArkadiaCalendar.stop() end
ArkadiaCalendar={enabled=false,generation=0,handlers={},lastErrorAt=0,models={},clockWanted=true,clockX=-1,clockY=-1,widgetName="ArkadiaBotCalendarClock"}
local K=ArkadiaCalendar
local B=ArkadiaBot
local label={waiting="BRAK SYNC",approximate="PRZYBLIZONY",locked="LOCK",holdover="HOLDOVER",desync="DESYNC",conflict="ROZBIEZNOSC",stale="NIEAKTUALNY"}
local function trace(s) if B.trace then B.trace("KAL",s) end end
local function say(s) echo("\n[KAL] "..B.safeMessage(s).."\n") end
local function rawDomain()
  local info=gmcp and gmcp.room and gmcp.room.info
  local d=info and info.map and info.map.domain
  if type(d)=="string" then d=d:lower();if d=="ishtar" or d=="imperium" then return d end end
end
local function domain() return rawDomain() or K.observedDomain or K.domain end
local function connected() local _,_,ok=getConnectionInfo();return ok==true end
-- GMCP supplies a day/night flag, not a room-specific light level.
-- Match the flag across locations in the same domain.
local function daylightValue(value)
  if value==true or value==1 or value=="1" or value=="true" then return true end
  if value==false or value==0 or value=="0" or value=="false" then return false end
  return nil
end
-- Display is independent of the domain and clock lock. Only the event
-- handler below may compare two samples and submit a transition.
local function localSky()
  local t=gmcp and gmcp.room and gmcp.room.time
  if type(t)=="table" then return daylightValue(t.daylight) end
end
local function skyLabel(day)
  if day==nil then return "Pora: brak danych GMCP" end
  return "Pora: "..(day and "DZIEN" or "NOC").." (GMCP)"
end
local function remoteSky(v,now)
  if v and v.daylight_source=="gmcp" and type(v.daylight_at)=="number"
     and now and now>=v.daylight_at and now-v.daylight_at<=180
     and (v.daylight=="day" or v.daylight=="night") then return v.daylight=="day" end
end
local function skyFor(d,v,now)
  if d==domain() then
    local day=localSky()
    if day~=nil then return day end
  end
  return remoteSky(v,now)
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
  local text=(label[v.status] or "NIEZNANY")..(v.date and v.date~="" and (" | "..v.date..(v.date_uncertain and " (?)" or "").." "..v.hour.." IG") or "")
  if v.status=="approximate" and type(v.uncertainty_seconds)=="number" and v.uncertainty_seconds>0 then text=text.." | do "..v.uncertainty_seconds.."s RL" end
  return text
end
local function showStats(v)
  local st=v.stats
  if type(st)~="table" then say("Brak statystyk. Zaktualizuj backend.");return end
  local function num(k) return tonumber(st[k]) or 0 end
  say("Statystyki "..v.domain.." | obserwacje: "..num("observations").." (czas: "..num("dates")..", GMCP: "..num("gmcp")..")")
  say("Przyjete: "..num("accepted").." | duplikaty: "..num("duplicates").." | oczekujace: "..num("pending").." | odrzucone: "..num("rejected").." | konflikty: "..num("conflicts").." | rekalibracje: "..num("recalibrations"))
  say("Rozbieznosci godzin: "..num("hour_mismatch").." | dat: "..num("date_mismatch").." | niejednoznaczne swieta: "..num("holiday_ambiguity"))
  if v.status=="locked" or v.status=="holdover" then say("Ciagly LOCK/HOLDOVER: "..math.floor((tonumber(v.lock_uptime_seconds) or 0)/60).." min RL") end
  say("LOCK jasno: "..num("dawn_locks").." | ciemno: "..num("dusk_locks").." | korekty: "..num("corrections"))
  if num("last_lock_at")>0 then say("Ostatni nowy LOCK: "..math.max(0,math.floor(((v.server_now or 0)-num("last_lock_at"))/60)).." min temu") end
  if num("corrections")>0 then
    say(string.format("Korekta ostatnia: %+ds | srednia bezwzgl.: %.1fs | maks.: %ds RL",num("last_correction_seconds"),num("mean_abs_correction_seconds"),num("max_abs_correction_seconds")))
  end
end
local function show(v,rows,stats)
  if type(v)~="table" or type(v.domain)~="string" or type(v.status)~="string" or type(v.events)~="table" then say("Nieprawidlowy format kalendarza. Sprawdz wersje backendu.");return end
  say((v.domain=="ishtar" and "Ishtar" or "Imperium").." | "..statusLine(v))
  if type(v.note)=="string" and v.note~="" then say(v.note) end
  if v.checked_at and v.checked_at>0 then say("Ostatni pomiar: "..math.max(0,math.floor((v.server_now-v.checked_at)/60)).." min temu") end
  if v.gmcp_at and v.gmcp_at>0 then say("Ostatni GMCP: "..(v.gmcp_kind=="dawn" and "jasno" or "ciemno").." | "..math.max(0,math.floor((v.server_now-v.gmcp_at)/60)).." min temu") end
  local state=K.clockState(v.domain,getEpoch())
  if state then
    say(state.season.." | "..state.part.." | "..(state.daylight and "JASNO" or "CIEMNO").." ("..state.source..")")
  elseif domain() or v.daylight_source=="gmcp" then
    say(skyLabel(skyFor(v.domain,v,v.server_now)))
  end
  if type(v.solar)=="table" then
    for _,x in ipairs({{"Jasno od",v.solar.light},{"Ciemno od",v.solar.dark},{"Wschod",v.solar.dawn},{"Zmierzch",v.solar.dusk}}) do
      local e=x[2]
      if type(e)=="table" then say(x[1]..": "..B.safeMessage(e.date).." "..B.safeMessage(e.hour).." IG | "..B.safeMessage(e["local"]).." RL | za "..B.safeMessage(e.remaining)) end
    end
  end
  if stats then showStats(v) end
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
-- A separate live view per domain; HTML/Discord and the Mudlet widget use
-- the same server phase and year periods. No dependency on another clock.
local function remember(v,sentAt)
  if type(v)~="table" or (v.domain~="ishtar" and v.domain~="imperium") then return end
  clockSample(v,sentAt)
  local received=getEpoch()
  local serverMS=tonumber(v.server_now_ms) or ((tonumber(v.server_now) or 0)*1000)
  local old=K.models[v.domain]
  if old and old.serverMS>serverMS then return end
  local rtt=math.max(0,received-sentAt)
  -- A delayed response still works; avoid enormous estimates after sleep.
  local correction=math.min(rtt/2,1.5)
  K.models[v.domain]={view=v,localAt=received,serverMS=serverMS,
    serverTime=serverMS/1000+correction,
    phase=(tonumber(v.phase_seconds) or 0)+serverMS/1000-(tonumber(v.server_now) or serverMS/1000)+correction}
  K.lastView=v
  if K.renderClock then K.renderClock() end
end
local function pad(n) return string.format("%02d",n) end
local function countdown(n)
  n=math.max(0,math.ceil(n))
  return string.format("%02d:%02d",math.floor(n/60),n%60)
end
function K.clockState(d,now,displaySky)
  local m=K.models[d]
  if not m then return nil end
  local v=m.view
  if not v.checked_at or v.checked_at<=0 or type(v.phase_seconds)~="number" or
     type(v.year_seconds)~="number" or v.year_seconds<=0 or type(v.periods)~="table" then return nil end
  local elapsed=math.max(0,now-m.localAt)
  local phase=(m.phase+elapsed)%v.year_seconds
  local dayIndex=math.floor(phase/2880)
  local dayPhase=phase%2880
  local days=math.floor(v.year_seconds/2880)
  local function period(idx)
    local day=idx%days+1
    for _,p in ipairs(v.periods) do
      if day<=p.days then return p,p.days==1 and p.name or (day.." "..p.name) end
      day=day-p.days
    end
  end
  local p,date=period(dayIndex)
  if not p or type(p.dawn)~="number" or type(p.dusk)~="number" then return nil end
  local nowRL=m.serverTime+elapsed
  local status=v.status
  if status=="locked" and (not v.gmcp_at or nowRL-v.gmcp_at>21600) then status="holdover"
  elseif status=="approximate" and nowRL-v.checked_at>21600 then status="stale" end
  local minute=math.floor(dayPhase/2)
  local function hours(idx)
    local loc=period(idx)
    local row=v.schedule and v.schedule[idx%days+1]
    local l,r=loc.dawn+1,loc.dusk+1
    if row then l,r=row[1],row[2] end
    return {light=l,dark=r,dawn=l-1,dusk=r-1}
  end
  local today=hours(dayIndex)
  local function solar(kind)
    local hour=today[kind]
    local left=hour*120-dayPhase
    if left<=0 then hour=hours(dayIndex+1)[kind];left=2880+hour*120-dayPhase end
    return {hour=pad(hour)..":00",left=left}
  end
  local season,start=v.season or "",0
  for k,name in pairs(v.seasons or {}) do
    local n=tonumber(k)
    if n and n>start and n<=dayIndex+1 then season,start=name,n end
  end
  season=season:gsub("\197\132","n"):gsub("\197\155","s")
  local daylight=displaySky
  if daylight==nil then daylight=skyFor(d,v,nowRL) end
  local source=daylight==nil and "prognoza" or "GMCP"
  local h=math.floor(minute/60)
  if daylight==nil then daylight=h>=today.light and h<today.dark end
  local part=daylight and (h==today.dusk and "Zmierzch" or "Dzien") or (h==today.dawn and "Wschod" or "Noc")
  return {status=status,date=date..(v.date_uncertain and " (?)" or ""),day=dayIndex+1,yearDays=days,part=part,season=season,source=source,
    hour=pad(h)..":"..pad(minute%60),daylight=daylight,dawn=solar("dawn"),dusk=solar("dusk"),light=solar("light"),dark=solar("dark")}

end

-- Native Mudlet label. No global console borders, no external package and
-- one timer per running widget. Click to request the full calendar.
local function escapeHTML(s)
  return (B.safeMessage(s):gsub("&","&amp;"):gsub("<","&lt;"):gsub(">","&gt;"))
end
local function geometry()
  local w,h=getMainWindowSize()
  if type(w)~="number" or type(h)~="number" or w<=0 or h<=0 then return 0,0,320,88 end
  local width,height=math.min(320,w),math.min(88,h)
  local x=K.clockX>=0 and K.clockX or w-width-8
  local y=K.clockY>=0 and K.clockY or 8
  return math.max(0,math.min(x,w-width)),math.max(0,math.min(y,h-height)),width,height
end
local function destroyClock()
  if K.clockTimer then pcall(killTimer,K.clockTimer);K.clockTimer=nil end
  if K.widgetCreated then pcall(deleteLabel,K.widgetName);K.widgetCreated=false end
  K.widgetHTML=nil;K.widgetGeometry=nil;K.widgetPhase=nil
end
-- A clock shown before the room domain is known is for display only.
-- Never use a server clock as proof of the character's location.
local function widgetClocks(d,now,sky)
  if d then return d,K.clockState(d,now) end
  local a=K.clockState("ishtar",now,sky)
  local b=K.clockState("imperium",now,sky)
  if a and b then return nil,a,b end
  if a then return "ishtar",a end
  if b then return "imperium",b end
end
local palette={
  Wschod="#774022", Dzien="#004c87", Zmierzch="#603866",
  Noc="#121e40", unknown="#202c3c"
}
local function paint(phase)
  if K.widgetPhase==phase or type(setLabelStyleSheet)~="function" then return end
  local ok,result=pcall(setLabelStyleSheet,K.widgetName,
    "background-color: "..palette[phase].."; border: 1px solid #7990ab; border-radius: 6px; color: #eef4fc;")
  if ok and result~=false then K.widgetPhase=phase end
end
local function summary(name,v)
  return name.." &nbsp; <b>"..v.hour.."</b> &nbsp; "..escapeHTML(v.season).." &nbsp; "..escapeHTML(label[v.status] or v.status)
end
function K.renderClock()
  if not K.widgetCreated then return end
  local x,y,w,h=geometry()
  local g=table.concat({x,y,w,h},":")
  if K.widgetGeometry~=g then
    pcall(moveWindow,K.widgetName,x,y);pcall(resizeWindow,K.widgetName,w,h)
    K.widgetGeometry=g
  end
  local known,day=domain(),localSky()
  local d,v,other=widgetClocks(known,getEpoch(),day)
  local title=d=="ishtar" and "ISHTAR" or d=="imperium" and "IMPERIUM" or "ARKADIA"
  if d and not known then title=title.."?" end
  local html
  if day==nil and v and not other then day=v.daylight end
  local sky=day==true and "DZIEN" or day==false and "NOC" or "--"
  local phase=day==true and "Dzien" or day==false and "Noc" or "unknown"
  if v and (not other or v.part==other.part) then phase=v.part end
  paint(phase)
  if other then
    html='<center><span style="font-size:10pt;color:#f5f7fb;">'..summary("ISHTAR",v)..'<br>'..
      summary("IMPERIUM",other)..'<br>'..sky..' | Kliknij, aby ustalic domene (czas)</span></center>'
  elseif v then
    local color=v.status=="locked" and "#82d9af" or "#f2c579"
    sky=day and "JASNO" or "CIEMNO"
    local edge,name=v.light,"Jasno od"
    if day then edge,name=v.dark,"Ciemno od" end
    html='<center><span style="font-size:10pt;color:#c5d2e3;">'..title..' &nbsp;|&nbsp; '..sky..
      ' &nbsp;|&nbsp; <span style="color:'..color..';">'..escapeHTML(label[v.status] or v.status)..'</span></span><br>'..
      '<span style="font-size:16pt;font-weight:bold;color:#f5f7fb;">'..v.hour..'</span> &nbsp; <span style="font-size:10pt;color:#e5edf8;">'..
      escapeHTML(v.date)..' ('..v.day..'/'..v.yearDays..')</span><br>'..
      '<span style="font-size:10pt;color:#c5d2e3;">'..escapeHTML(v.season)..' | '..v.part..' ('..v.source..')</span><br>'..
      '<span style="font-size:10pt;color:#e8c58a;">'..name..' '..edge.hour..' IG &nbsp;|&nbsp; za '..countdown(edge.left)..' RL</span></center>'
  else
    html='<center><span style="color:#c5d2e3;">'..title..' &nbsp;|&nbsp; '..sky..' &nbsp;|&nbsp; BRAK SYNC</span><br><span style="font-size:16pt;color:#f5f7fb;">--:--</span><br><span style="color:#e8c58a;">Kliknij, aby wyslac czas</span></center>'
  end
  if html~=K.widgetHTML then
    pcall(echo,K.widgetName,html);K.widgetHTML=html
  end
end
local function ensureClock()
  if not K.enabled or not K.clockWanted then destroyClock();return end
  if K.widgetCreated then K.renderClock();return end
  if type(createLabel)~="function" or type(deleteLabel)~="function" or type(getMainWindowSize)~="function" or
     type(moveWindow)~="function" or type(resizeWindow)~="function" then return end
  local x,y,w,h=geometry()
  local ok,created=pcall(createLabel,K.widgetName,x,y,w,h,1)
  if not ok or not created then say("Nie udalo sie utworzyc zegara Mudleta.");return end
  K.widgetCreated=true;K.widgetGeometry=nil
  if type(setLabelClickCallback)=="function" then
    pcall(setLabelClickCallback,K.widgetName,function()
      if K.enabled and K.widgetCreated then K.command("sync","") end
    end)
  end
  local g=K.generation
  local function tick()
    K.clockTimer=nil
    if g~=K.generation or not K.widgetCreated or not K.enabled then return end
    K.renderClock()
    K.clockTimer=tempTimer(0.5,tick)
  end
  tick()
end
function K.configureClock(wanted,x,y)
  local change=K.clockWanted~=wanted
  K.clockWanted=wanted==true;K.clockX=tonumber(x) or -1;K.clockY=tonumber(y) or -1
  if K.enabled then
    ensureClock()
    if change then
      if K.clockWanted then K.fetch(domain(),false,false) end
      if K.schedulePoll then K.schedulePoll() end
    end
  end
end
-- Capture only the four lines of a single "system" response. No room,
-- character data, other conversation or local PC time is sent.
function K.onSystem(text)
  if not K.enabled or not connected() then return end
  local now=getEpoch()
  local s=text:gsub("Ś","S"):gsub("ś","s"):gsub("ć","c"):gsub("ł","l"):gsub("ń","n"):gsub("ę","e")
  s=s:match("^%s*(.-)%s*$")
  local born=s:match("^Swiat odrodzil sie%s*:%s*(.+)$")
  if born then K.systemBlock={start=now,born=born};return end
  local b=K.systemBlock
  if not b then return end
  K.systemBlock=nil
  if now<b.start or now-b.start>8 then return end
  if not b.local_time then
    b.local_time=s:match("^Lokalny czas%s*:%s*(.+)$")
    if b.local_time then K.systemBlock=b end
    return
  end
  if not b.uptime then
    b.uptime=s:match("^Swiat istnieje%s*:%s*(.+)$")
    if b.uptime then K.systemBlock=b end
    return
  end
  local pct=s:match("^(%d%d?%d?)%%%s+swiata zostalo opanowane przez Ciemnosc%.?$")
  if not pct or tonumber(pct)>100 then return end
  local g=K.generation
  K.systemNext=math.max(now+60,K.systemNext or 0)
  B.request("calendar","system",{born=b.born,local_time=b.local_time,uptime=b.uptime,darkness=pct},function(v,err,status)
    if g~=K.generation then return end
    if err then reportError(err,status,false);return end
    if type(v)=="table" and v.percent then trace("Ciemnosc: "..v.percent.."% | pomiar na serwerze.") end
  end)
end
local function canMeasure()
  return K.enabled and K.autoSystem and connected() and gmcp and gmcp.char and gmcp.char.info and gmcp.char.info.name
end
local function maybeMeasure(world)
  if type(world)~="table" or world.due~=true or not canMeasure() or getEpoch()<(K.systemNext or 0) then return end
  local g=K.generation
  K.systemNext=getEpoch()+60
  B.request("calendar","system-claim",{kind="world"},function(reply,err,status)
    if g~=K.generation or not canMeasure() then return end
    if err then reportError(err,status,false);return end
    if type(reply)=="table" and reply.granted==true then
      K.systemNext=getEpoch()+1800
      trace("Automatyczny pomiar Ciemnosci.")
      send("system")
    end
  end)
end
function K.fetch(d,manual,rows,stats)
  if manual and not domain() then say(skyLabel(localSky())) end
  local g=K.generation
  local sentAt=getEpoch()
  B.request("calendar","list",{domain=d or "all"},function(v,err,status)
    if g~=K.generation then return end
    if err then reportError(err,status,manual);return end
    local function received(x)
      if type(x)~="table" or type(x.domain)~="string" or type(x.status)~="string" then
        reportError("Nieprawidlowy format kalendarza.",nil,manual);return
      end
      remember(x,sentAt)
      if not manual then maybeMeasure(x.world) end
      if manual then show(x,rows,stats);return end
      trace(x.domain.." | "..statusLine(x).." | "..(x.daylight_source or "brak danych"))
      K.autoStates=K.autoStates or {}
      if K.autoStates[x.domain]~=x.status and ((x.status=="waiting" and x.domain==domain()) or x.status=="stale" or x.status=="conflict" or x.status=="desync") then
        say(x.domain..": "..statusLine(x).." | "..(x.note or "Wpisz /kal sync."))
      end
      if x.status~="waiting" or x.domain==domain() then K.autoStates[x.domain]=x.status end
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
  local snapshot=kind=="daylight"
  local sentAt=getEpoch()
  local observedAt=observationTime()
  if not manual and not snapshot then trace("GMCP: "..(kind=="dawn" and "jasno" or "ciemno").." ("..d..") - synchronizuje zegar.") end
  local params={domain=d,kind=kind,line=line or "",observed_at=tostring(observedAt)}
  if snapshot then params.daylight=K.daylight and "day" or "night" end
  B.request("calendar","observe",params,function(v,err,status)
    if g~=K.generation then return end
    if err then reportError(err,status,not snapshot);return end
    if type(v)~="table" or type(v.view)~="table" then reportError("Nieprawidlowa odpowiedz synchronizacji.",nil,manual);return end
    remember(v.view,sentAt)
    if snapshot then trace(d.." | GMCP: "..params.daylight);return end
    K.autoStates=K.autoStates or {}
    K.autoStates[d]=v.view.status
    local result=B.safeMessage(v.message).." | "..statusLine(v.view)
    if manual or not v.accepted or v.view.status=="desync" or v.view.status=="conflict" then
      say(result)
    else
      trace(result)
    end
    if not v.accepted then K.lastErrorAt=getEpoch() end
    K.lastStatus=v.view.status
  end)
end
local function sendSky(d,force)
  if not d or K.daylight==nil or K.awaitTime then return end
  if not force and K.skySentAt and getEpoch()-K.skySentAt<60 then return end
  K.skySentAt=getEpoch()
  observation(d,"daylight")
end
function K.onDate(line)
  if type(line)~="string" or #line>512 then return end
  local l=line:lower()
  local d
  if l:find("rachuby czasu starszego ludu",1,true) then d="ishtar"
  elseif l:find("kalendarza imperialnego",1,true) then d="imperium" end
  if not d then return end -- the date line identifies the domain even if GMCP info is delayed
  local t=getEpoch()
  if K.lastDateLine==line and K.lastDateAt and t-K.lastDateAt<1 then return end
  K.lastDateLine=line;K.lastDateAt=t
  K.observedDomain=d
  if not rawDomain() and K.domain~=d then
    K.awaitTime=K.domain~=nil
    K.domain=d;K.daylight=nil;K.skySentAt=nil
    if not K.awaitTime then K.daylight=localSky();sendSky(d,true) end
  end
  K.renderClock()
  observation(d,"date",line)
end
function K.onTime(event)
  if not K.enabled or not connected() then return end
  local d=domain()
  local t=gmcp and gmcp.room and gmcp.room.time
  if not d then K.daylight=nil;K.awaitTime=true;K.renderClock();return end
  if K.domain~=d then
    -- Do not compare daylight from two different domains. room.info can
    -- precede the new domain's room.time, whose first snapshot is a baseline.
    K.awaitTime=K.domain~=nil
    K.domain=d;K.observedDomain=d;K.daylight=nil;K.skySentAt=nil
    K.renderClock()
    K.fetch(d,false,false)
  end
  if K.awaitTime and event~="gmcp.room.time" and event~=nil then return end
  local daylight=t and daylightValue(t.daylight)
  if daylight==nil then return end
  K.awaitTime=false
  local old=K.daylight
  K.daylight=daylight -- repeated room.info/objects.data must not resend the edge
  if old~=nil and old~=daylight then
    K.skySentAt=getEpoch()
    observation(d,daylight and "dawn" or "dusk")
  else sendSky(d,old==nil) end
  K.renderClock()
end
function K.onRoom() K.onTime("gmcp.room.info") end
function K.start()
  if K.enabled then return end
  K.enabled=true;K.generation=K.generation+1
  K.domain=rawDomain();K.daylight=nil;K.awaitTime=false;K.observedDomain=K.domain;K.skySentAt=nil
  -- Seed a baseline from the latest snapshot on startup (never report it).
  local time=gmcp and gmcp.room and gmcp.room.time
  if K.domain and time then K.daylight=daylightValue(time.daylight) end
  K.trigger=tempRegexTrigger("^Jest w przybli(?:z|ż)eniu .*$",function() K.onDate(line or matches[1]) end)
  K.systemTrigger=tempRegexTrigger([[^\s*(?:(?:[SŚ]wiat odrodzi[lł] si[eę]|Lokalny czas|[SŚ]wiat istnieje)\s*:.+|\d{1,3}%\s+[sś]wiata zosta[lł]o opanowane przez Ciemno[sś][cć]\.?)\s*$]],function() K.onSystem(line or matches[1]) end)
  K.handlers={
    registerAnonymousEventHandler("gmcp.room.info",K.onRoom),
    registerAnonymousEventHandler("gmcp.room.time",K.onTime),
    registerAnonymousEventHandler("gmcp.objects.data",K.onTime)
  }
  K.fetch(K.domain,false,false)
  sendSky(K.domain,true)
  ensureClock()
  K.schedulePoll()
  trace("Start | domena: "..(K.domain or "nieznana").." | zegar: "..(K.widgetCreated and "ON" or "OFF"))
end
function K.schedulePoll()
  if K.pollTimer then pcall(killTimer,K.pollTimer);K.pollTimer=nil end
  if not K.enabled then return end
  local g=K.generation
  K.pollTimer=tempTimer(K.widgetCreated and 30 or 300,function()
    K.pollTimer=nil
    if K.enabled and g==K.generation then K.fetch(domain(),false,false);K.schedulePoll() end
  end)
end
function K.stop()
  K.enabled=false;K.generation=K.generation+1
  destroyClock()
  if K.trigger then pcall(killTrigger,K.trigger);K.trigger=nil end
  if K.systemTrigger then pcall(killTrigger,K.systemTrigger);K.systemTrigger=nil end
  K.systemBlock=nil;K.systemNext=nil
  if K.pollTimer then pcall(killTimer,K.pollTimer);K.pollTimer=nil end
  for _,id in ipairs(K.handlers or {}) do pcall(killAnonymousEventHandler,id) end
  K.handlers={};K.models={};K.daylight=nil;K.domain=nil;K.awaitTime=nil;K.observedDomain=nil;K.lastView=nil;K.lastStatus=nil;K.autoStates=nil;K.clockOffset=nil;K.clockSampleAt=nil;K.skySentAt=nil;K.lastDateLine=nil;K.lastDateAt=nil
end
function K.command(cmd,arg)
  if cmd=="system" then
    if (arg or ""):find("%S") then say("Uzyj /kal system lub /kal system auto on|off|status.");return end
    if not K.enabled or not connected() then say("Zaloguj sie do Arkadii i wlacz /kal on.");return end
    send("system")
    return
  end
  if cmd=="sync" then
    if not connected() then say("Zaloguj sie do Arkadii i wpisz /kal sync.");return end
    if not K.enabled then say("Najpierw wlacz synchronizacje: /kal on.");return end
    trace("Wysylam komende czas.")
    send("czas") -- only explicit user action; no automatic game commands
    return
  end
  if cmd=="list" or cmd=="status" or cmd=="stats" then
    local d=(arg or ""):lower()
    if d=="" then d=domain() or K.observedDomain;if not d then d="all" end end
    if d~="ishtar" and d~="imperium" and d~="all" then say("Nieznana domena. Wpisz czas lub /kal ishtar albo /kal imperium.");return end
    K.fetch(d,true,cmd=="list",cmd=="stats");return
  end
  say("Uzyj /kal, /kal sync, /kal system, /kal status, /kal stats, /kal zegar, /kal help.")
end
