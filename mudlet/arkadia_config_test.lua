-- Test shared configuration using a temporary profile; no real HTTP requests.
local profile=assert(arg[1]);local output={};local aliases={};local events={};local nextID=0
function echo(s) assert(not s:find('[\128-\255]'));output[#output+1]=s end
function cecho(s) echo(s) end
function getMudletHomeDir() return profile end
function tempAlias(regex,fn) nextID=nextID+1;aliases[nextID]=fn;return nextID end
function killAlias(i) aliases[i]=nil end
function registerAnonymousEventHandler(name,fn) nextID=nextID+1;events[nextID]={name,fn};return nextID end
function killAnonymousEventHandler(i) events[i]=nil end
function getConnectionInfo() return 'game',23,true end
function getEpoch() return 1700000000 end
function getPlayerRoom() return 42 end
function tempTimer() nextID=nextID+1;return nextID end
function killTimer() end
function updateMap() end
function table.load() end
function table.save() end
local posts={}
function postHTTP(data,url,headers) posts[#posts+1]={url=url,headers=headers};return true end
function getHTTP() return true end
-- Only configuration JSON is serialized as text in this mock.
yajl={to_string=function(d) if d.server~=nil then return string.format('{"server":"%s","token":"%s"}',d.server,d.token) end;return d end,to_value=function(s) if type(s)=="table" then return s end;return {server=s:match('"server":"([^"]*)"'),token=s:match('"token":"([^"]*)"')} end}
local function loadPackage()
 for _,f in ipairs({'arkadia_bot','arkadia_radar','arkadia_mob','arkadia_config'}) do dofile('mudlet/'..f..'.lua') end
end
loadPackage()
local B=ArkadiaBot;local token=string.rep('a',64)
B.command('config','token',token);assert(B.token=='CHANGE_ME')
B.command('config','server','http://bad.test');assert(B.url=='')
B.command('config','server','https://server.example.test/');assert(B.url=='https://server.example.test/api/v1/command')
B.command('config','token',token);assert(B.token==token and ArkadiaMob.token==token and ArkadiaRadar.token==token)
assert(ArkadiaMob.url=='https://server.example.test/api/v1/mob' and ArkadiaRadar.url=='https://server.example.test/api/v1/map/position')
B.command('timer','list','');assert(posts[1].headers.Authorization=='Bearer '..token)
loadPackage();assert(B.token==token and ArkadiaRadar.token==token and ArkadiaMob.token==token)
B.command('config','status','');assert(not table.concat(output):find(token,1,true))
B.command('config','server','https://new.example.test');assert(B.token=='CHANGE_ME' and ArkadiaRadar.token=='CHANGE_ME' and ArkadiaMob.token=='CHANGE_ME')
local before=#posts;B.command('timer','list','');assert(#posts==before)
B.command('config','token',token);B.command('config','clear','');loadPackage();assert(B.token=='CHANGE_ME' and B.url=='https://new.example.test/api/v1/command')
assert(not table.concat(output):find(token,1,true));print('Shared Mudlet config: persistence, all modules, origin changes and no token output PASS')
