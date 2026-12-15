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
yajl={to_value=function(x)return x end}
dofile('mudlet/arkadia_bot.lua')
local function done(x) ArkadiaBot.onDone(nil,ArkadiaBot.url,x) end
done({{id='a',kind='key',name='żółty klucz',status='active',expires_local='2026-12-15 12:00',remaining_hours=12,allies={'ŁO'},location='Łódź',use_location_id='42',use_description='drzwi żółte'},{id='b',kind='magic',name='Świetlista magia 🔮',status='active',expires_local='2026-12-16 12:00',remaining_hours=24,allies={},location='Świątynia'}})
local text=table.concat(output);assert(text:find('zolty klucz',1,true));assert(not text:find('Lodz',1,true));assert(not text:find('M/K',1,true));assert(not text:find(' | ID',1,true));assert(not text:find('LOK. WYJECIA',1,true));assert(text:find('POZOST. h',1,true));assert(text:find('Swietlista magia ?',1,true));assert(text:find('WSPOLNY',1,true));assert(colors[2]=='255,205,95');assert(table.concat(colors, ';'):find('100,190,255',1,true));assert(color=='default');links[1]()
done({error='Błąd – nie znaleziono klucza'});assert(table.concat(output):find('Blad - nie znaleziono klucza',1,true))
done({{name='żółty klucz',kind='key',region='Ishtar',description='Łódź',location_id='42',use_description='przejście'}})
assert(not table.concat(output):find('PRZEZNACZENIE',1,true))
assert(table.concat(output):find('REGION | OPIS',1,true))
done({id='a',name='żółty klucz',kind='key',status='active',owner='WKS',expires_local='2026-12-15 12:00'})
ArkadiaBot.command('other','list','');ArkadiaBot.command('timer','bad','');ArkadiaBot.request('timer','list',{});ArkadiaBot.onError(nil,'err',ArkadiaBot.url)
assert(color=='default'); print('Lua ASCII, row colors, links, errors: PASS')
local request
function postHTTP(body,url,headers) request=body end
yajl.to_string=function(data) return data end
ArkadiaBot.token='test-token'
ArkadiaBot.command('info','version','')
assert(request.module=='info' and request.command=='version')
done('Arkadia Bot v0.7.1')
assert(table.concat(output):find('Mudlet script v'..ArkadiaBot.version,1,true))
assert(table.concat(output):find('Arkadia Bot v0.7.1',1,true))
print('Lua version request: PASS')
