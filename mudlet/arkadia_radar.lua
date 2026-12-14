-- Separate Script outside Arkadia. Configure locally, never export the token.
if ArkadiaRadar and ArkadiaRadar.uninstall then ArkadiaRadar.uninstall() end
ArkadiaRadar = {url="https://bot.example.org/api/v1/map/position", token="CHANGE_ME", enabled=false, handlers={}, lastSent=0, seq=0}
local R=ArkadiaRadar
local function say(s) echo("\n[radar] "..s.."\n") end
local function post(active,room)
  local now=getEpoch()
  R.seq=math.max(math.floor(now*1000),R.seq+1)
  local url=R.url.."?seq="..string.format("%.0f",R.seq)
  local body=string.format('{"active":%s,"room_id":%.0f,"seq":%.0f}',tostring(active),room or 0,R.seq)
  local ok,ret=pcall(postHTTP,body,url,{["Content-Type"]="application/json",["Authorization"]="Bearer "..R.token})
  if not ok or ret==false then say("Nie udalo sie wyslac pozycji.") end
  R.lastSent=now
end
local function tick()
  R.timer=nil
  if not R.enabled then return end
  local _,_,connected=getConnectionInfo()
  if not connected then R.stop(true);return end
  local id=tonumber(getPlayerRoom())
  if id and id>0 then
    if (id~=R.lastRoom or getEpoch()-R.lastSent>=20) and getEpoch()>=(R.retryAt or 0) then post(true,id);R.lastRoom=id end
  elseif R.lastRoom then post(false);R.lastRoom=nil end
  if R.enabled then R.timer=tempTimer(0.5,tick) end
end
function R.start()
  if R.enabled then say("Radar juz wlaczony.");return end
  if not R.url:match("^https://[^%s]+/api/v1/map/position$") or #R.token<32 or R.token=="CHANGE_ME" then say("Ustaw adres HTTPS i indywidualny token radaru.");return end
  local _,_,connected=getConnectionInfo()
  if not connected then say("Najpierw polacz sie z gra.");return end
  R.enabled=true;R.lastRoom=nil;R.lastSent=0;R.retryAt=0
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
  if R.alias then killAlias(R.alias) end
  for _,id in ipairs(R.handlers) do killAnonymousEventHandler(id) end
end
R.alias=tempAlias("^/radar (on|off|status)$",function() local c=matches[2];if c=="on" then R.start() elseif c=="off" then R.stop() else R.status() end end)
for _,event in ipairs({"sysDisconnectionEvent","sysExitEvent","sysConnectionEvent"}) do R.handlers[#R.handlers+1]=registerAnonymousEventHandler(event,function() R.stop(true) end) end
R.handlers[#R.handlers+1]=registerAnonymousEventHandler("sysPostHttpError",function(_,_,url)
  if type(url)=="string" and url:sub(1,#R.url+5)==R.url.."?seq=" then
    if not R.lastError or getEpoch()-R.lastError>=30 then say("Blad wysylania pozycji. Sprawdz token, mape i polaczenie.");R.lastError=getEpoch() end
    if R.enabled then R.lastRoom=nil;R.retryAt=getEpoch()+5 end
  end
end)
