-- Radar module of the unified ArkadiaBot package. Do not install separately.
if ArkadiaRadar and ArkadiaRadar.uninstall then ArkadiaRadar.uninstall() end
ArkadiaRadar = {url="https://bot.example.org/api/v1/map/position", token="CHANGE_ME", enabled=false, handlers={}, lastSent=0, seq=0}
local R=ArkadiaRadar
local function say(s) echo("\n[radar] "..s.."\n") end
local function failed(reason,status)
  if not R.lastError or R.lastErrorText~=reason or getEpoch()-R.lastError>=30 then
    say("Pozycja: "..reason);R.lastError=getEpoch();R.lastErrorText=reason
  end
  if R.enabled then R.lastRoom=nil;R.retryAt=getEpoch()+((status==401 or status==403 or status==404 or status==429) and 30 or 5) end
end
local function httpError(message)
  if ArkadiaBot and ArkadiaBot.httpError then return ArkadiaBot.httpError(message) end
  return "Blad HTTP."
end
local function post(active,room)
  local now=getEpoch()
  R.seq=math.max(math.floor(now*1000),R.seq+1)
  local url=R.url.."?seq="..string.format("%.0f",R.seq)
  local body=string.format('{"active":%s,"room_id":%.0f,"seq":%.0f}',tostring(active),room or 0,R.seq)
  local ok,ret,err=pcall(postHTTP,body,url,{["Content-Type"]="application/json",["Authorization"]="Bearer "..R.token,["X-Arkadia-Errors"]="json-v1"})
  if ArkadiaBot and ArkadiaBot.trace then
    ArkadiaBot.trace("RADAR",not active and "Koniec udostepniania" or (room==R.lastRoom and "Podtrzymanie pozycji" or "Wysylanie zmiany lokacji"))
  end
  R.lastSent=now
  if not ok or ret==false or (ret==nil and err~=nil) then failed(httpError(ok and err or ret));return false end
  return true
end
local function tick()
  R.timer=nil
  if not R.enabled then return end
  local _,_,connected=getConnectionInfo()
  if not connected then R.stop(true);return end
  local id=tonumber(getPlayerRoom())
  if id and id>0 then
    if (id~=R.lastRoom or getEpoch()-R.lastSent>=20) and getEpoch()>=(R.retryAt or 0) then if post(true,id) then R.lastRoom=id end end
  elseif R.lastRoom then post(false);R.lastRoom=nil end
  if R.enabled then R.timer=tempTimer(0.5,tick) end
end
function R.start()
  if R.enabled then say("Radar juz wlaczony.");return end
  if not R.url:match("^https://[^%s]+/api/v1/map/position$") or #R.token<32 or R.token=="CHANGE_ME" then say("Ustaw serwer i token przez /bot config.");return end
  local _,_,connected=getConnectionInfo()
  if not connected then say("Najpierw polacz sie z gra.");return end
  R.enabled=true;R.lastRoom=nil;R.lastSent=0;R.retryAt=0;R.lastError=nil;R.lastErrorText=nil
  say("Radar wlaczony. Udostepniasz pozycje w grze.");tick()
end
function R.stop(silent)
  local was=R.enabled;R.enabled=false
  if R.timer then killTimer(R.timer);R.timer=nil end
  if was then post(false) end
  R.lastRoom=nil
  if not silent then say("Radar wylaczony.") end
end
function R.status() say(R.enabled and ("Radar wlaczony. Lokacja: "..tostring(R.lastRoom or "nieznana")) or "Radar wylaczony.") end
function R.uninstall()
  R.stop(true)
  if R.alias then pcall(killAlias,R.alias);R.alias=nil end
  for _,id in pairs(R.handlers) do pcall(killAnonymousEventHandler,id) end
  R.handlers={}
end
-- Only the shared /bot alias is installed by arkadia_config.lua.
for _,event in ipairs({"sysDisconnectionEvent","sysExitEvent","sysConnectionEvent"}) do R.handlers[#R.handlers+1]=registerAnonymousEventHandler(event,function() R.stop(true) end) end
R.handlers[#R.handlers+1]=registerAnonymousEventHandler("sysPostHttpError",function(_,message,url)
  if R.url~="" and type(url)=="string" and url:sub(1,#R.url+5)==R.url.."?seq=" then
    failed(httpError(message))
  end
end)
R.handlers[#R.handlers+1]=registerAnonymousEventHandler("sysPostHttpDone",function(_,url,body)
  if R.url=="" or type(url)~="string" or url:sub(1,#R.url+5)~=R.url.."?seq=" then return end
  if ArkadiaBot and ArkadiaBot.applicationError then
    local ok,d=pcall(yajl.to_value,body)
    local reason=ok and ArkadiaBot.applicationError(d)
    if reason then failed(reason,tonumber(d.http_status))
    elseif not ok or type(d)~="table" or d.ok~=true then failed("Nieprawidlowa odpowiedz API Radaru.") end
  end
end)
