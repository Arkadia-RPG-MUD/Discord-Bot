-- Mock Mudlet networking, timers and mapper; texlua or lua.
local now,room,connected=1700000000,10,true
local posts,timers,events,logs={}, {}, {}, {}
function echo(s) assert(not s:find('[\128-\255]'));logs[#logs+1]=s end
function getEpoch() return now end
function getPlayerRoom() return room end
function getConnectionInfo() return 'arkadia',23,connected end
function tempTimer(_,f) timers[#timers+1]=f;return #timers end
function killTimer(id) timers[id]=false end
function tempAlias(_,f) return 1 end
function killAlias() end
function registerAnonymousEventHandler(e,f) events[e]=f;return e end
function killAnonymousEventHandler(e) events[e]=nil end
yajl={to_string=function(x)return x end}
function postHTTP(data,url,headers)
  local active,room,seq=data:match('{"active":(%a+),"room_id":(%d+),"seq":(%d+)}')
  assert(active and room and seq);posts[#posts+1]={data={active=active=="true",room_id=tonumber(room),seq=tonumber(seq)},url=url,headers=headers};return true end
dofile('mudlet/arkadia_bot.lua')
yajl.to_value=function(x)return x end
dofile('mudlet/arkadia_radar.lua')
local r=ArkadiaRadar;r.token=string.rep('x',32)
assert(#posts==0);r.start();assert(#posts==1 and posts[1].data.room_id==10)
now=now+.5;timers[r.timer]();assert(#posts==1)
room=11;now=now+.5;timers[r.timer]();assert(#posts==2 and posts[2].data.room_id==11)
now=now+20;timers[r.timer]();assert(#posts==3)
r.stop();assert(#posts==4 and not posts[4].data.active and not r.enabled)
r.start();events.sysDisconnectionEvent();assert(not r.enabled and not posts[#posts].data.active)
connected=false;local count=#posts;r.start();assert(not r.enabled and #posts==count)
connected=true;r.start()
events.sysPostHttpDone(nil,posts[#posts].url,{error="Roznica czasu klienta i serwera przekracza 2 minuty.",code="clock_difference",http_status=400})
assert(table.concat(logs):find("clock_difference",1,true))
events.sysPostHttpError(nil,"HTTP 401 Unauthorized",posts[#posts].url)
assert(table.concat(logs):find("HTTP 401",1,true) and r.retryAt==now+30)
print('radar Lua mock tests PASS')
