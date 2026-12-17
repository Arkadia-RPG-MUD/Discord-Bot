local sent,requests,out,handlers,triggers,timers={},{},{},{},{},{}
local skyRequests={}
local serial,epoch=0,1700000000
local function handle(t,v) serial=serial+1;t[serial]=v;return serial end
local widgetText,widgetExists,widgetPos
function echo(s,html) if html then widgetText=html else out[#out+1]=s end end
function createLabel(n,x,y,w,h,fill) assert(n=="ArkadiaBotCalendarClock");widgetExists=true;return true end
function deleteLabel(n) widgetExists=false end
function getMainWindowSize() return 1000,700 end
function moveWindow(n,x,y) widgetPos={x,y} end
function resizeWindow() end
local style,click
function setLabelStyleSheet(_,s) style=s end
function setLabelClickCallback(_,fn) click=fn end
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
  if p.kind=="daylight" then skyRequests[#skyRequests+1]={m,c,p,callback};return end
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
assert(widgetExists and widgetText:find("BRAK SYNC",1,true) and widgetText:find("NOC",1,true))
assert(#skyRequests==1 and skyRequests[1][3].daylight=="night")
assert(widgetPos[1]==672 and widgetPos[2]==8)
-- Server clock sample corrects a deliberately offset local clock.
requests[1][4]({domain="ishtar",status="waiting",server_now_ms=1700000010000})
fire("gmcp.room.time")
assert(#requests==1,"first GMCP snapshot is not a transition")
gmcp.room.info.num=43;gmcp.room.info.map=nil;fire("gmcp.room.info")
gmcp.room.time.daylight=true;fire("gmcp.room.time")
assert(#requests==2 and requests[2][3].kind=="dawn" and requests[2][3].observed_at=="1700000010","move must not discard baseline; use corrected timestamp")
local function ack(i,d,message)
 requests[i][4]({accepted=true,message=message,view={domain=d,status="locked",date="1 Saovine",hour="06:00",uncertainty_seconds=2,server_now=1700000010,gmcp_at=1700000010,checked_at=1700000010,date_checked_at=1700000010,
 phase_seconds=720,year_seconds=360*2880,periods={{name="Saovine",days=360,dawn=6,dusk=17}}}})
end
ack(2,"ishtar","GMCP LOCK")
assert(not table.concat(out):find("GMCP LOCK",1,true),"routine edge should be quiet")
assert(widgetText:find("LOCK",1,true) and widgetText:find("06:00",1,true))
assert(not table.concat(out):find("+/-",1,true))
local n=#requests
epoch=epoch+2;K.renderClock()
assert(widgetText:find("06:01",1,true) and #requests==n,"local clock must tick without HTTP")
epoch=epoch-2
local clock=K.clockState("ishtar",epoch+11*120)
assert(clock.daylight==true and clock.dawn.hour=="06:00" and clock.dusk.left==2880)
local model=K.models.ishtar.view
model.schedule={{8,20},{9,21}}
model.seasons={["1"]="Lato",["2"]="Zima"}
gmcp.room.time.daylight=nil
for _,x in ipairs({{7,"Wschod",false},{8,"Dzien",true},{19,"Zmierzch",true},{20,"Noc",false}}) do
 local v=K.clockState("ishtar",epoch+(x[1]-6)*120)
 assert(v.source=="prognoza" and v.part==x[2] and v.daylight==x[3] and v.season=="Lato")
end
assert(K.clockState("ishtar",epoch+2880).season=="Zima")
assert(K.clockState("ishtar",epoch+90000).status=="holdover")
gmcp.room.time.daylight=true;K.renderClock()
assert(widgetText:find("JASNO",1,true) and widgetText:find("Ciemno od 20:00",1,true))
K.configureClock(true,20,40);assert(widgetPos[1]==20 and widgetPos[2]==40)
fire("gmcp.room.info");fire("gmcp.objects.data");fire("gmcp.room.time")
assert(#requests==2,"repeated events must not resend transition")
gmcp.room.info.num=44;gmcp.room.time.daylight=false;fire("gmcp.objects.data")
assert(#requests==3 and requests[3][3].kind=="dusk","objects.data can deliver the changed flag")
ArkadiaBot.trace=function(scope,msg) out[#out+1]="[DEBUG]["..scope.."] "..msg end
ack(3,"ishtar","GMCP LOCK AGAIN")
ArkadiaBot.trace=nil
assert(table.concat(out):find("GMCP LOCK AGAIN",1,true),"debug should show routine confirmations")
gmcp.room.info.map={domain="Imperium"};fire("gmcp.room.info")
gmcp.room.time.daylight=true;fire("gmcp.objects.data");fire("gmcp.room.time")
assert(#requests==4 and requests[4][3].domain=="imperium","cross-domain baseline is not sunrise")
assert(#skyRequests==2 and skyRequests[2][3].daylight=="day")
K.onDate("Jest w przyblizeniu piata rano, trzeci dzien miesiaca Sigmarzeit wedlug Kalendarza Imperialnego.")
assert(#requests==5 and requests[5][3].kind=="date")
gmcp.room.info.map=nil;fire("gmcp.room.info")
K.command("list","")
assert(#requests==6 and requests[6][3].domain=="imperium" and #sent==0)
requests[6][4]({domain="imperium",status="locked",date="3 Sigmarzeit",hour="05:10",uncertainty_seconds=5,server_now=1700000000,checked_at=1700000000,events={{name="Sigmarfest",date="18 Sigmarzeit",["local"]="16.12 01:23",remaining="11h 00m"}}})
assert(table.concat(out):find("Sigmarfest",1,true))
K.command("sync","");assert(#sent==1 and sent[1]=="czas")
local old=K.generation;K.stop()
assert(not widgetExists and not K.enabled and next(handlers)==nil and next(triggers)==nil and next(timers)==nil and K.generation>old)
K.onDate("Jest w przyblizeniu piata rano, trzeci dzien miesiaca Sigmarzeit wedlug Kalendarza Imperialnego.")
assert(#requests==6)
gmcp.room.info.map={domain="Imperium"}
K.configureClock(false,20,40);K.start();assert(not widgetExists)
K.configureClock(true,-1,-1);assert(widgetExists and widgetPos[1]==672)
K.stop();assert(not widgetExists and next(timers)==nil)
print("Calendar Mudlet: GMCP room/time/objects, movement, domain switch, duplicate and timestamps PASS")

-- Login underground: no map/domain or clock, but daylight is available.
gmcp={room={info={exits={"zachod"}},time={daylight=true,season=2}}}
local start=#requests
local skies=#skyRequests
K.start()
assert(widgetText:find("DZIEN",1,true) and widgetText:find("BRAK SYNC",1,true))
K.command("list","")
assert(out[#out]:find("DZIEN (GMCP)",1,true))
gmcp.room.time.daylight=false;fire("gmcp.room.time")
assert(widgetText:find("NOC",1,true) and #requests==start+2 and #skyRequests==skies)
gmcp.room.info.map={domain="Ishtar"};fire("gmcp.room.info")
assert(#skyRequests==skies+1 and skyRequests[#skyRequests][3].daylight=="night")
K.command("list","")
requests[#requests][4]({domain="ishtar",status="waiting",events={},daylight="day",daylight_source="forecast"})
assert(out[#out]:find("NOC (GMCP)",1,true))
gmcp.room.time.daylight=nil;fire("gmcp.room.time");K.renderClock()
assert(not widgetText:find("NOC",1,true) and not widgetText:find("DZIEN",1,true))
K.stop()
print("GMCP-only daylight without domain or clock, false, missing, domain recovery PASS")

-- Restart with no map.domain: server has only Ishtar, local GMCP says night.
gmcp={room={info={},time={daylight=false}}}
local beforeSent,beforeSky=#sent,#skyRequests
K.start()
local list=requests[#requests]
assert(list[3].domain=="all" and #sent==beforeSent)
click()
assert(#sent==beforeSent+1 and sent[#sent]=="czas" and requests[#requests]==list)
local function serverClock(d,h)
 return {domain=d,status="locked",server_now=epoch,checked_at=epoch,gmcp_at=epoch,
  phase_seconds=h*120+14,year_seconds=360*2880,season="Jesien",
  periods={{name="Velen",days=360,dawn=7,dusk=18}},events={}}
end
list[4]({serverClock("ishtar",19),{domain="imperium",status="waiting",server_now=epoch,events={}}})
assert(widgetText:find("ISHTAR?",1,true) and widgetText:find("19:07",1,true))
assert(widgetText:find("CIEMNO",1,true) and not widgetText:find("BRAK SYNC",1,true))
local night=style
click()
assert(#sent==beforeSent+2 and sent[#sent]=="czas" and requests[#requests]==list)
gmcp.room.time.daylight=true;fire("gmcp.room.time")
assert(#skyRequests==beforeSky and #requests>0 and requests[#requests]==list and K.domain==nil)
local dayStyle=style
assert(dayStyle~=night)
K.fetch(nil,false,false)
requests[#requests][4]({serverClock("imperium",7),serverClock("ishtar",19)})
assert(widgetText:find("IMPERIUM",1,true) and widgetText:find("19:07",1,true) and widgetText:find("07:07",1,true))
assert(K.domain==nil and K.observedDomain==nil)
K.onDate("Jest w przyblizeniu siodma poznym wieczorem, trzydziesty trzeci dzien pory Velen wedlug rachuby czasu Starszego Ludu.")
assert(K.domain=="ishtar" and not widgetText:find("IMPERIUM",1,true))
assert(requests[#requests][3].kind=="date" and requests[#requests][3].domain=="ishtar")
gmcp.room.time.daylight=nil
local colors={}
for _,h in ipairs({7,8,18,19}) do
 K.models.ishtar.phase=h*120
 K.renderClock()
 assert(not colors[style],"each phase needs a different background")
 colors[style]=true
end
assert(style==night and colors[dayStyle])
K.stop()
click()
assert(#sent==beforeSent+2 and next(timers)==nil)
print("Restart without domain, single and dual server clocks, date confirmation, click and four colors PASS")

-- Match the four system lines even outside the mapper, independently of GMCP time.
gmcp={char={info={name="player"}}}
K.start()
local before=#sent
local function receiveWorld(due)
  local r=requests[#requests]
  assert(r[2]=="list")
  r[4]({{domain="ishtar",status="waiting",server_now=epoch,world={due=due}}})
end
local function systemLine(s)
  line=s
  triggers[K.systemTrigger][2]()
  line=nil
end
local born="Swiat odrodzil sie  : Cz, 10 XII 2026, 09:11:14"
local localTime="Lokalny czas        : Cz, 17 XII 2026, 13:49:46"
local uptime="Swiat istnieje      : 7 dni 4 godziny 38 minut 32 sekundy"
local dark="56% swiata zostalo opanowane przez Ciemnosc."
receiveWorld(true)
assert(#sent==before and requests[#requests][2]=="list","default must be passive")
local original=#requests
systemLine(born);systemLine(uptime);systemLine(dark)
systemLine(born);systemLine(localTime);epoch=epoch+9;systemLine(uptime);systemLine(dark)
systemLine(born);systemLine(localTime);systemLine(uptime);systemLine("101% swiata zostalo opanowane przez Ciemnosc.")
assert(#requests==original)
systemLine(born);systemLine(localTime);systemLine(uptime);systemLine(dark);systemLine(dark)
local last=requests[#requests]
assert(#requests==original+1 and last[1]=="calendar" and last[2]=="system")
assert(last[3].born=="Cz, 10 XII 2026, 09:11:14" and last[3].local_time=="Cz, 17 XII 2026, 13:49:46")
assert(last[3].darkness=="56" and last[3].uptime=="7 dni 4 godziny 38 minut 32 sekundy")
last[4]({percent=56})
K.command("system","")
assert(#sent==before+1 and sent[#sent]=="system")
systemLine("Świat odrodził się  : Cz, 10 XII 2026, 09:11:14")
systemLine(localTime);systemLine("Świat istnieje : 7 dni 4 godziny 38 minut 32 sekundy")
systemLine("100% świata zostało opanowane przez Ciemność.")
assert(#requests==original+2 and requests[#requests][3].darkness=="100")
systemLine(born);systemLine(localTime);systemLine(dark)
assert(#requests==original+3 and requests[#requests][3].uptime==nil and requests[#requests][3].darkness=="56")
K.autoSystem=true
epoch=epoch+1800
K.fetch(nil,false,false);receiveWorld(false)
assert(requests[#requests][2]=="list")
K.fetch(nil,false,false);receiveWorld(true)
assert(requests[#requests][2]=="system-claim")
requests[#requests][4]({granted=false})
assert(#sent==before+1)
epoch=epoch+61
K.fetch(nil,false,false);receiveWorld(true)
requests[#requests][4]({granted=true})
assert(#sent==before+2 and sent[#sent]=="system")
epoch=epoch+61
K.fetch(nil,false,false);receiveWorld(true)
assert(requests[#requests][2]=="list","do not keep sending if a reply is missing")
epoch=epoch+1800
K.fetch(nil,false,false);receiveWorld(true)
assert(requests[#requests][2]=="system-claim")
K.stop()
requests[#requests][4]({granted=true})
assert(#sent==before+2 and not K.systemBlock and next(triggers)==nil and next(timers)==nil)
print("Calendar system: passive and manual input, invalid sequences, Polish text, shared measurement lease and stop PASS")
