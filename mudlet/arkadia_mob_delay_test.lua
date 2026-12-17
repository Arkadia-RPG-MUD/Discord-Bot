-- Virtual time, real tracker handlers. Run from the repository root with Lua.
local handlers,timers,posts,log={},{},{},{}
local now,nextID,probes,writes,paint,redraws=0,0,0,0,0,0
local failure
function echo(s) log[#log+1]=s end
function registerAnonymousEventHandler(name,fn) handlers[name]=fn;return name end
function killAnonymousEventHandler(name) handlers[name]=nil end
function tempTimer(seconds,fn)
 assert(seconds>0)
 nextID=nextID+1
 timers[nextID]={at=now+seconds,fn=fn}
 return nextID
end
function killTimer(id) timers[id]=nil end
local function advance(ms)
 local limit=now+ms/1000
 local runs=0
 while true do
  local id
  for i,t in pairs(timers) do
   if t.at<=limit and (not id or t.at<timers[id].at) then id=i end
  end
  if not id then break end
  local t=timers[id];timers[id]=nil;now=t.at
  t.fn()
  runs=runs+1
  assert(runs<100,"timer loop")
 end
 now=limit
end
local function activeTimers()
 local count=0
 for _ in pairs(timers) do count=count+1 end
 return count
end
function getEpoch() return now end
os.time=function() return 1700000000+math.floor(now) end
function getMudletHomeDir() return "/nonexistent" end
function getConnectionInfo() return "game",23,true end
function getRoomArea(id) return id end
function getRoomAreaName(id) return "Area "..id end
function highlightRoom() paint=paint+1 end
function unHighlightRoom() paint=paint+1 end
function updateMap() redraws=redraws+1 end
function table.save() writes=writes+1 end
function getHTTP() return true end
function postHTTP(data,url)
 assert(not data.last_visit and not data.objects and not data.stats)
 posts[#posts+1]={data=data,url=url}
 return true
end
function sendGMCP(name)
 assert(name=="objects.nums")
 probes=probes+1
 if failure then return false,"unavailable" end
end
yajl={to_string=function(x)return x end,to_value=function(x)return x end}
amap={curr={id=10}}
gmcp={objects={nums={},data={}}}
ateam={objs={}}
ArkadiaBot={debugEnabled=true,trace=function(scope,s) log[#log+1]=scope.." "..s end}
dofile("mudlet/arkadia_mob.lua")
local M=ArkadiaMob
M.url="https://example.test/api/v1/mob"
M.token=string.rep("a",64)
local rules={{kind="wiwerna",mode="word",pattern="wiwerna"},
             {kind="gryf",mode="word",pattern="gryf"},
             {kind="alfa",mode="exact",pattern="zloty gryf"}}
local function sync(locations,revision)
 if not M.sync then M.command("sync","") end
 handlers.sysGetHttpDone(nil,M.sync.url,{revision=revision or 1,items=rules,next=-1})
 handlers.sysGetHttpDone(nil,M.sync.url,{revision=revision or 1,items=locations or {},next=-1})
end
local function start(locations)
 M.stop(true)
 assert(activeTimers()==0)
 M.visits={}
 assert(M.setDelay(500))
 now,probes,writes,paint,redraws=0,0,0,0,0
 failure=nil
 posts={};log={}
 amap.curr.id=10
 gmcp.objects={nums={},data={}}
 ateam.objs={[1]={desc="wielka wiwerna"},[2]={desc="wielka wiwerna"},
  [3]={desc="szary gryf"},[4]={desc="zloty gryf"},[5]={desc="wiwerna",avatar=true}}
 M.start()
 sync(locations)
 assert(activeTimers()==1) -- only the regular catalogue refresh
end
local function move(id)
 amap.curr.id=id
 handlers.amapNewLocation("amapNewLocation",id)
 handlers.setPosition("setPosition",id)
end
local function nums(...)
 gmcp.objects.nums={...}
 handlers["gmcp.objects.nums"]("gmcp.objects.nums")
end
local function done(added)
 handlers.sysPostHttpDone(nil,M.pendingPost.url,{added=added or 0})
end

-- Triggering the timer or receiving a partial GMCP update is not proof.
assert(M.delayMs==500)
start()
nums(1)
local check=M.verifyTimer
advance(499);nums(1);handlers.gmcp_parsing_finished()
assert(check==M.verifyTimer and probes==0 and #posts==0 and writes==0)
advance(1);assert(probes==1 and M.verifyTimer and #posts==0)
handlers["gmcp.objects.data"]();handlers.gmcp_parsing_finished()
sync()
assert(#posts==0 and writes==0 and paint==0)
advance(5);nums("1")
assert(#posts==1 and M.visits["wiwerna:10"] and writes==1 and paint==0)
assert(posts[1].data.room_id==10 and posts[1].data.descriptions[1]=="wielka wiwerna")
assert(not M.verifyTimer and M.stats.confirmed==1)
nums(1);done(1)
assert(M.sync and paint==0)
sync({{kind="wiwerna",room_id=10}})
assert(paint==1 and redraws==1 and M.highlighted[10])
sync({{kind="wiwerna",room_id=10}})
assert(paint==1 and redraws==1 and not M.verifyTimer)

-- A -> B -> A cannot reuse A's original timer. Following objects stay ignored.
start()
nums(1)
local stale=timers[M.verifyTimer].fn
advance(200);move(11);nums(1)
assert(not M.verifyTimer and M.stats.moved==1)
advance(200);move(10);nums(1);stale()
advance(110)
assert(probes==0 and #posts==0 and M.verifyTimer)
advance(400);assert(probes==1)
move(12);nums(1);advance(2000)
assert(#posts==0 and not next(M.visits) and M.stats.moved==2)
assert(table.concat(log):find("Pominieto: ruch",1,true))
nums(2);advance(501);nums(2)
assert(#posts==1 and posts[1].data.room_id==12)

-- Replacements of one kind have independent lifetimes, as do multiple kinds.
start()
nums(1,5)
advance(300);nums(2,3,4,5)
assert(M.stats.gone==1 and M.stats.detected==4)
advance(250);assert(probes==0 and #posts==0)
advance(251);assert(probes==1)
nums(2,4,5)
assert(#posts==1 and #posts[1].data.descriptions==2)
assert(M.visits["wiwerna:10"] and M.visits["alfa:10"] and not M.visits["gryf:10"])
assert(M.stats.confirmed==2 and M.stats.gone==2 and not M.verifyTimer)

-- A new mob joining just before the first confirmation waits its own 500 ms.
start()
nums(1);advance(450);nums(1,3)
advance(51);nums(1,3)
assert(probes==1 and #posts==1 and not M.visits["gryf:10"])
advance(440);assert(probes==1)
advance(11);nums(1,3)
assert(probes==2 and #M.queue==1 and M.visits["gryf:10"])
move(25);done()
assert(#posts==2 and posts[2].data.room_id==10 and posts[2].data.region=="Area 10")
done()

-- A delayed description starts the clock once, and only in the same room.
start()
nums(71)
advance(800);assert(probes==0)
gmcp.objects.data["71"]={living=true,desc="mloda wiwerna"}
handlers["gmcp.objects.data"]()
advance(300);nums(71)
assert(probes==0 and #posts==0)
advance(201);nums(71)
assert(#posts==1)
move(11);nums(72);move(12)
ateam.objs[72]={desc="inna wiwerna"}
handlers.gmcp_parsing_finished();advance(2000)
assert(not M.verifyTimer and not M.visits["wiwerna:11"])
start()
nums(1);advance(150);nums();advance(500)
assert(not M.verifyTimer and M.stats.gone==1 and probes==0)
nums(1);advance(501)
gmcp.objects.data["1"]={avatar=true};nums(1)
assert(#posts==0 and M.stats.gone==2 and not M.verifyTimer)

-- No confirmation, no write, no continuous retries, no stale callbacks.
start()
nums(1);advance(2100);nums(1);advance(4000)
assert(#posts==0 and not M.verifyTimer and probes==1 and M.stats.unconfirmed==1)
assert(table.concat(log):find("brak potwierdzenia GMCP",1,true))
assert(writes==0 and not next(M.visits))
nums();failure=true;nums(1);advance(500);nums(1)
assert(M.stats.unconfirmed==2 and #posts==0 and not M.verifyTimer)
start()
nums(1);advance(501)
local timeout=timers[M.verifyTimer].fn
handlers.sysDisconnectionEvent();timeout()
assert(activeTimers()==0 and #posts==0 and not M.enabled)
start()
nums(1);amap.curr.id=77;advance(501)
assert(not M.verifyTimer and probes==0 and #posts==0)
start()
nums(1);advance(200);sync({},2)
advance(310);assert(probes==0)
advance(200);assert(probes==1)
M.setDelay(750);advance(2000)
assert(not M.verifyTimer and #posts==0)
nums(1);advance(749);assert(probes==1)
advance(2);nums(1);assert(#posts==1)
-- The full list itself can confirm without another query. A very short
-- configured delay must not make the tracker send bursts of GMCP requests.
start()
assert(M.setDelay(10))
nums(1);advance(11);assert(probes==1)
nums(1,3);done()
advance(12);nums(1,3)
assert(probes==1 and #posts==2 and not M.verifyTimer)
done()
nums(1,3,4);advance(200)
assert(probes==1 and M.verifyTimer)
advance(40);assert(probes==2)
nums(1,3,4);assert(#posts==3 and not M.verifyTimer)
start()
for i=100,500 do nums(i) end
assert(next(M.missing)==500 and next(M.missing,500)==nil)
nums();assert(not next(M.missing) and not M.verifyTimer)
print("Mob delay: movement, replacement, late data, GMCP timeout, lifecycle and settings PASS")

-- At most one timer for the entire room. Unrelated combat data must not
-- create work proportional to the number of rules, locations or timers.
start()
local ids={}
for i=10,109 do ids[#ids+1]=i;ateam.objs[i]={desc="szary gryf"} end
local unpackIDs=table.unpack or unpack
local before=nextID
nums(unpackIDs(ids))
for i=1,10000 do handlers["gmcp.objects.data"]();handlers.gmcp_parsing_finished() end
assert(nextID==before+1 and activeTimers()==2)
advance(501);nums(unpackIDs(ids))
assert(probes==1 and #posts==1 and #posts[1].data.descriptions==1 and M.stats.confirmed==100)
print("100 matching objects and 20000 data/parser events: 1 delay timer, 1 probe, 1 POST PASS")
start()
before=nextID
for i=1,10000 do move(1000+i);nums(5) end
assert(nextID==before and activeTimers()==1 and probes==0 and #posts==0)
for i=1,1000 do
 move(1000+i);nums(1);advance(5);nums();move(2000+i)
end
assert(probes==0 and #posts==0 and activeTimers()==1 and writes==0)
print("10000 non-matching rooms and 1000 short encounters: no probes, reports or disk writes PASS")

-- Known locations need neither a probe nor another HTTP observation.
local catalog={}
for id=1,50000 do catalog[id]={room_id=id,kind="wiwerna"} end
start(catalog)
for i=1,1000 do
 move(100+i);nums(1)
 assert(M.visits["wiwerna:"..(100+i)] and not M.verifyTimer)
end
assert(writes==1 and #posts==0 and probes==0 and M.saveTimer)
M.stop(true)
assert(writes==2 and not next(timers))
print("50000 known rooms, 1000 visits: indexed lookup, 2 writes including stop, no probes PASS")
