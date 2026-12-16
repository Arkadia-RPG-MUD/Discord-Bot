local output,colors,links = {},{},{}
local color = "default"
function echo(s) assert(not s:find('[\128-\255]'),s);output[#output+1]=s;colors[#colors+1]=color end
function cecho(s) echo(s) end
function setFgColor(r,g,b) color=r..','..g..','..b end
function resetFormat() color='default' end
function echoLink(s,fn,hint,keep) assert(keep);assert(not hint:find('[\128-\255]'));echo(s);links[#links+1]=fn end
function expandAlias(s) assert(s=='/idz 42') end
function registerAnonymousEventHandler() return 1 end
function killAnonymousEventHandler() end
local request,requestURL,requestHeaders
local timers={};local serial=0
function getEpoch() return 1700000000 end
function tempTimer(_,fn) serial=serial+1;timers[serial]=fn;return serial end
function killTimer(id) timers[id]=nil end
function postHTTP(body,url,headers) request=body;requestURL=url;requestHeaders=headers;return true end
yajl={to_value=function(x)return x end,to_string=function(x)return x end}
dofile('mudlet/arkadia_bot.lua')
ArkadiaBot.token=string.rep("a",64)
local function done(x)
 local url=ArkadiaBot.request("timer","list",{});ArkadiaBot.onDone(nil,url,x)
end
done({{id='a',kind='key',name='żółty klucz',status='active',expires_local='2026-12-15 12:00',remaining_hours=12,allies={'ŁO'},location='Łódź',use_location_id='42',use_description='drzwi żółte'},{id='b',kind='magic',name='Świetlista magia 🔮',status='active',expires_local='2026-12-16 12:00',remaining_hours=24,allies={},location='Świątynia'}})
local text=table.concat(output);assert(text:find('zolty klucz',1,true));assert(not text:find('Lodz',1,true));assert(not text:find('M/K',1,true));assert(not text:find(' | ID',1,true));assert(not text:find('LOK. WYJECIA',1,true));assert(text:find('POZOST. h',1,true));assert(text:find('Swietlista magia ?',1,true));assert(text:find('WSPOLNY',1,true));assert(colors[2]=='255,205,95');assert(table.concat(colors, ';'):find('100,190,255',1,true));assert(color=='default');links[1]()
done({error='Błąd – nie znaleziono klucza'});assert(table.concat(output):find('Blad - nie znaleziono klucza',1,true))
done({{name='żółty klucz',kind='key',region='Ishtar',description='Łódź',location_id='42',use_description='przejście'}})
assert(not table.concat(output):find('PRZEZNACZENIE',1,true))
assert(table.concat(output):find('REGION | OPIS',1,true))
done({id='a',name='żółty klucz',kind='key',status='active',owner='WKS',expires_local='2026-12-15 12:00'})
ArkadiaBot.command('other','list','');ArkadiaBot.command('timer','bad','');local failed=ArkadiaBot.request('timer','list',{});ArkadiaBot.onError(nil,'HTTP 401 unauthorized '..ArkadiaBot.token,failed)
assert(table.concat(output):find('HTTP 401',1,true) and not table.concat(output):find(ArkadiaBot.token,1,true))
assert(not ArkadiaBot.pendingRequests[failed])
assert(color=='default'); print('Lua ASCII, row colors, links, errors: PASS')
ArkadiaBot.command('info','version','')
assert(request.module=='info' and request.command=='version')
ArkadiaBot.onDone(nil,requestURL,'Arkadia Bot v0.7.1')
assert(table.concat(output):find('Mudlet script v'..ArkadiaBot.version,1,true))
assert(table.concat(output):find('Arkadia Bot v0.7.1',1,true))
print('Lua version request: PASS')

-- Requests use individual correlation IDs; stale callbacks and timeouts cannot
-- be mistaken for another command.
assert(requestHeaders["X-Arkadia-Errors"]=="json-v1")
local first=ArkadiaBot.request("timer","show",{id="a"})
local second=ArkadiaBot.request("timer","delete",{id="b"})
assert(first~=second)
ArkadiaBot.onDone(nil,second,{error="Nie znaleziono przedmiotu",code="command_failed",http_status=400})
assert(table.concat(output):find("timer delete: Nie znaleziono przedmiotu [command_failed]",1,true))
ArkadiaBot.onError(nil,"Error transferring - server replied: Not Found",first)
assert(table.concat(output):find("timer show: HTTP 404",1,true))
local n=#output;ArkadiaBot.onError(nil,"HTTP 500",first);assert(#output==n)
local expired=ArkadiaBot.request("timer","list",{})
local callback=timers[ArkadiaBot.pendingRequests[expired].timer];callback()
assert(not ArkadiaBot.pendingRequests[expired] and output[#output]:find("25 s",1,true))
local d,c=ArkadiaBot.httpError("Host not found");assert(not c and d:find("DNS",1,true))
d,c=ArkadiaBot.httpError("SSL handshake failed");assert(not c and d:find("TLS",1,true))
d,c=ArkadiaBot.httpError("server replied with status code 502");assert(c==502 and d:find("Bad Gateway",1,true))
d,c=ArkadiaBot.httpError("Connection refused");assert(not c and d:find("odrzucone",1,true))
assert(not table.concat(output):find(ArkadiaBot.token,1,true))
ArkadiaBot.clearRequests()
print("Diagnostic errors: server details, status, DNS, TLS, timeout, token redaction, request correlation PASS")

local key={kind="key",id="1234567890abcdef",name="zloty klucz",version=4,status="active",expires_local="2026-12-20 12:00",owner="WKS"}
local magic={kind="magic",id="abcdef1234567890",name="amulet",version=1,status="active",expires_local=key.expires_local}
local n=#links
done({magic,key})
assert(#links==n+1)
local listURL=requestURL
links[n+1]()
assert(requestURL==listURL and #links==n+2)
links[n+2]()
assert(request.command=="done" and request.params.id==key.id and request.params.version=="4")
ArkadiaBot.onDone(nil,requestURL,"Zrobiony - klucz przeniesiono do archiwum.")
assert(output[#output]:find("Zrobiony",1,true))
done(key)
assert(#links==n+3)
ArkadiaBot.clearRequests()
links[n+3]()
assert(#links==n+3 and output[#output]:find("Odswiez",1,true))
key.status="done"
done({key})
assert(#links==n+3 and table.concat(output):find(" | Zrobiony",1,true))
local prev=requestURL
ArkadiaBot.command("timer","done","")
assert(requestURL==prev)
ArkadiaBot.command("timer","done",key.id)
assert(request.command=="done" and request.params.id==key.id and not request.params.version)
print("Done action: key only, confirmation, version, session invalidation, archive and command PASS")
