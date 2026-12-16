local sent,requests,out,handlers,triggers,timers={},{},{},{},{},{}
local serial=0
local function handle(t,v) serial=serial+1;t[serial]=v;return serial end
function echo(s) out[#out+1]=s end
function setFgColor() end
function resetFormat() end
function getEpoch() return 1700000000 end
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
K.start()
assert(#sent==0 and #requests==1 and requests[1][3].domain=="ishtar")
K.onTime() -- initial snapshot
assert(#requests==1)
gmcp.room.time.daylight=true;K.onTime()
assert(#requests==2 and requests[2][3].kind=="dawn")
gmcp.room.info.num=43;K.onRoom();gmcp.room.time.daylight=false;K.onTime()
assert(#requests==2,"movement must not be interpreted as sunset or query the API")
gmcp.room.info.map.domain="Imperium";K.onRoom();K.onTime()
assert(#requests==3 and requests[3][3].domain=="imperium")
K.onDate("Jest w przyblizeniu piata rano, trzeci dzien miesiaca Sigmarzeit wedlug Kalendarza Imperialnego.")
assert(#requests==4 and requests[4][3].kind=="date" and requests[4][3].observed_at=="1700000000")
K.command("list","")
assert(#requests==5 and requests[5][3].domain=="imperium" and #sent==0)
requests[5][4]({domain="imperium",status="locked",date="3 Sigmarzeit",hour="05:10",uncertainty_seconds=5,server_now=1700000000,checked_at=1700000000,events={{name="Sigmarfest",date="18 Sigmarzeit",["local"]="16.12 01:23",remaining="11h 00m"}}})
assert(table.concat(out):find("Sigmarfest",1,true))
K.command("sync","");assert(#sent==1 and sent[1]=="czas")
local old=K.generation;K.stop()
assert(not K.enabled and next(handlers)==nil and next(triggers)==nil and next(timers)==nil and K.generation>old)
K.onDate("Jest w przyblizeniu piata rano, trzeci dzien miesiaca Sigmarzeit wedlug Kalendarza Imperialnego.")
assert(#requests==5)
print("Calendar Mudlet: passive date and daylight, movement/domain, compact table, explicit sync, cleanup PASS")
