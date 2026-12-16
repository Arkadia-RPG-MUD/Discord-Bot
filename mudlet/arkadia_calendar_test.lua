local sent,requests,out,handlers,triggers,timers={},{},{},{},{},{}
local serial,epoch=0,1700000000
local function handle(t,v) serial=serial+1;t[serial]=v;return serial end
function echo(s) out[#out+1]=s end
function setFgColor() end
function resetFormat() end
function getEpoch() return epoch end
function getConnectionInfo() return "game",23,true end
function send(s) sent[#sent+1]=s end
function registerAnonymousEventHandler(n,f)return handle(handlers,{n,f})end
function killAnonymousEventHandler(i)handlers[i]=nil end
function tempRegexTrigger(r,f)return handle(triggers,{r,f})end
function killTrigger(i)triggers[i]=nil end
function tempTimer(_,f)return handle(timers,f)end
function killTimer(i)timers[i]=nil end
ArkadiaBot={safeMessage=function(s)return tostring(s or "") end,request=function(m,c,p,callback)
  requests[#requests+1]={m,c,p,callback}
end}
gmcp={room={info={num=42,map={domain="Ishtar"}},time={daylight=false}}}
dofile("mudlet/arkadia_calendar.lua")
local K=ArkadiaCalendar
local function fire(event)
  for _,h in pairs(handlers) do if h[1]==event then h[2](event) end end
end
K.start()
assert(#sent==0 and #requests==1 and requests[1][3].domain=="ishtar")
-- Server clock sample corrects a deliberately offset local clock.
requests[1][4]({domain="ishtar",status="waiting",server_now_ms=1700000010000})
fire("gmcp.room.time")
assert(#requests==1,"first GMCP snapshot is not a transition")
gmcp.room.info.num=43;fire("gmcp.room.info")
gmcp.room.time.daylight=true;fire("gmcp.room.time")
assert(#requests==2 and requests[2][3].kind=="dawn" and requests[2][3].observed_at=="1700000010","move must not discard baseline; use corrected timestamp")
local function ack(i,d,message)
 requests[i][4]({accepted=true,message=message,view={domain=d,status="locked",date="1 Saovine",hour="06:00",uncertainty_seconds=2,server_now=1700000010,gmcp_at=1700000010}})
end
ack(2,"ishtar","GMCP LOCK")
fire("gmcp.room.info");fire("gmcp.objects.data");fire("gmcp.room.time")
assert(#requests==2,"repeated events must not resend transition")
gmcp.room.info.num=44;gmcp.room.time.daylight=false;fire("gmcp.objects.data")
assert(#requests==3 and requests[3][3].kind=="dusk","objects.data can deliver the changed flag")
ack(3,"ishtar","GMCP LOCK AGAIN")
assert(table.concat(out):find("GMCP LOCK AGAIN",1,true),"must acknowledge transition even while already locked")
gmcp.room.info.map.domain="Imperium";fire("gmcp.room.info")
gmcp.room.time.daylight=true;fire("gmcp.objects.data");fire("gmcp.room.time")
assert(#requests==4 and requests[4][3].domain=="imperium","cross-domain baseline is not sunrise")
K.onDate("Jest w przyblizeniu piata rano, trzeci dzien miesiaca Sigmarzeit wedlug Kalendarza Imperialnego.")
assert(#requests==5 and requests[5][3].kind=="date")
K.command("list","")
assert(#requests==6 and requests[6][3].domain=="imperium" and #sent==0)
requests[6][4]({domain="imperium",status="locked",date="3 Sigmarzeit",hour="05:10",uncertainty_seconds=5,server_now=1700000000,checked_at=1700000000,events={{name="Sigmarfest",date="18 Sigmarzeit",["local"]="16.12 01:23",remaining="11h 00m"}}})
assert(table.concat(out):find("Sigmarfest",1,true))
K.command("sync","");assert(#sent==1 and sent[1]=="czas")
local old=K.generation;K.stop()
assert(not K.enabled and next(handlers)==nil and next(triggers)==nil and next(timers)==nil and K.generation>old)
K.onDate("Jest w przyblizeniu piata rano, trzeci dzien miesiaca Sigmarzeit wedlug Kalendarza Imperialnego.")
assert(#requests==6)
print("Calendar Mudlet: GMCP room/time/objects, movement, domain switch, duplicate and timestamps PASS")
