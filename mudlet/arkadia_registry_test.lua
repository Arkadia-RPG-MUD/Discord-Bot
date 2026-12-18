-- lua mudlet/arkadia_registry_test.lua [optional path to ArkadiaScripts checkout]
local queue,timers,triggers,out={}, {}, {}, {}
local id,added,updates,rebuilds,reads=0,0,0,0,0
function echo(s) assert(not s:find("[\128-\255]"));out[#out+1]=s end
cecho=echo
function getTime() return "18/12/2026 18:30:00" end
function getMudletHomeDir() return "/nonexistent/registry-test" end
function tempTimer(delay,fn) id=id+1;timers[id]={delay,fn};return id end
function killTimer(i) timers[i]=nil end
function tempRegexTrigger(_,fn) id=id+1;triggers[id]=fn;return id end
function killTrigger(i) triggers[i]=nil end
function registerAnonymousEventHandler() id=id+1;return id end
function getEpoch() return 123 end
function getRoomName() return "Rynek" end
local sent={}
function send(what) sent[#sent+1]=what end
local function fire(delay)
  for i,t in pairs(timers) do
    if t[1]==delay then timers[i]=nil;t[2]();return end
  end
  error("missing timer "..delay)
end
local function feed(s)
  line=s;local _,fn=next(triggers);assert(fn);fn()
end
amap={curr={id=12,area="Oxenfurt",internal_id="i12"}}
local rows={
  {_row_id=1,name="Nora",short="dziki roznooki elf",guild=9,title="Old",note="private",enemy=1,room_id=333},
  {_row_id=2,name="Nora",short="inny stary elf",guild=4,title="Another"},
}
local sheet={name="name",short="short"}
db={}
function db:eq(column,value) return {column,value} end
function db:fetch(s,filter)
  assert(s==sheet)
  reads=reads+1
  if not filter then return rows end
  local found={}
  for _,row in ipairs(rows) do if row[filter[1]]==filter[2] then found[#found+1]=row end end
  return found
end
function db:fetch_sql(s,sql)
  assert(s==sheet)
  return {rows[tonumber(sql:match("_row_id = (%d+)$"))]}
end
function db:update(s,row)
  assert(s==sheet and row._row_id)
  rows[row._row_id]=row;updates=updates+1;return true
end
function db:add(s,row)
  assert(s==sheet and not row._row_id and row.room_id==-1)
  row._row_id=#rows+1;rows[#rows+1]=row;added=added+1;return true
end
scripts={people={db={people=sheet},guilds={LE=11,WKS=10},enemy_people={"Krag"},bind_enemies={}},tokens={registered={}}}
function scripts.people:starter() rebuilds=rebuilds+1 end
function scripts.people:retrieve_person_by_id(i) return {rows[i]} end
function string:split()
  local words={}
  for item in self:gmatch("%S+") do words[#words+1]=item end
  return words
end
function scripts.tokens:register(token,cb,key)
  local node=self.registered
  for w in token:gmatch("%S+") do node[w]=node[w] or {};node=node[w] end
  node.callbacks=node.callbacks or {};node.callbacks[key]=cb
end
if arg[1] then
  for _,file in ipairs({"people/guild","people/tools","tokens"}) do dofile(arg[1].."/skrypty/"..file..".lua") end
end
yajl={to_string=function(x)return x end,to_value=function(x)return x end}
function postHTTP(data,url,headers)
  assert(headers.Authorization=="Bearer token")
  if data.command=="scan" or data.command=="import" then assert(headers["X-Arkadia-Batch"]==data.module) end
  queue[#queue+1]={url=url,data=data};return true
end
for _,file in ipairs({"bot","registry","bp","lg"}) do dofile("mudlet/arkadia_"..file..".lua") end
local B=ArkadiaBot
B.token="token";B.url="https://example.test/api/v1/command"
local R,L,P=B.registry,B.registry.lg,B.registry.bp
local function respond(command,reply)
  local x=assert(table.remove(queue,1));assert(x.data.command==command)
  B.onDone(nil,x.url,reply)
end
local original={id=1,name="Nora",short="dziki roznooki elf",guild="LE",title="Nowy"}
local second={id=2,name="Mira",short="dziki roznooki elf",guild="WKS",title=""}
R.enable(P,true)
respond("state",{revision=2,next=1,items={original}})
assert(updates==0 and queue[1].data.params.revision=="2")
respond("state",{revision=3,next=-1,items={second}})
assert(not P.revision and updates==0 and added==0)
R.sync(P,true)
respond("state",{revision=3,next=-1,items={original,second}})
assert(P.count==2 and P.revision==3 and updates==1 and added==1 and rebuilds==1)
assert(rows[1].title=="Nowy" and rows[1].guild==11 and rows[1].note=="private" and rows[1].enemy==1 and rows[1].room_id==333)
assert(rows[2].title=="Another" and rows[3].name=="Mira")
local before=reads
fire(60)
assert(queue[1].data.params.since=="3")
respond("state",{revision=3,next=-1,items={},unchanged=true})
assert(reads==before and rebuilds==1)
local edit={id=1,name="Nera",short="siwy niski elf",guild="",title="",previous={{name="Nora",short="dziki roznooki elf"}}}
scripts.tokens:register("dziki roznooki elf",function()end,"peopleNora")
scripts.tokens:register("dziki roznooki elf",function()end,"unrelated")
fire(60);respond("state",{revision=4,next=-1,items={edit}})
local keys=scripts.tokens.registered.dziki.roznooki.elf.callbacks
assert(not keys.peopleNora and keys.unrelated)
assert(P.count==2 and rows[1].name=="Nera" and rows[1].guild==0 and rows[1].note=="private" and #rows==3)
R.command(P,"list","siwy")
assert(out[#out]:find("Nera",1,true))
R.command(P,"import","");assert(#queue==0)
R.admin=true
R.command(P,"import","")
local imp=queue[1].data.params.data
assert(#imp==3 and imp[1].name=="Nera" and not imp[1].enemy and not imp[1].room_id and not imp[1].note and not imp[1]._row_id)
respond("import",{added=1,invalid=0})
respond("state",{revision=5,next=-1,items={edit,second}})
assert(added==1 and updates==2)
fire(60);respond("state",{revision=6,next=-1,items={{archived=true,id=1,version=6}}})
assert(P.count==1 and not P.rows[1] and #rows==3)
P:reloaded(true);fire(0.3)
assert(queue[1].data.params.since=="0")
respond("state",{revision=6,next=-1,items={second}})
R.stop(P)
R.enable(L,true);respond("state",{revision=2,next=-1,items={}})
L:self_test()
assert(out[#out]:find("TEST OK",1,true),out[#out])
L:start_capture();fire(0.05)
assert(sent[1]=="przeczytaj list gonczy")
feed("| Dziki roznooki elf (to chyba Nora) |")
feed("[linia 1/2 - cd]")
fire(0.05);assert(sent[2]=="")
feed("| Za mord przewidziano nagrode za glowe w wysokosci czterech zlotych i dwoch miedzianych monet. |")
fire(1.8)
assert(not next(triggers))
local data=queue[1].data.params.data
assert(data.room_id==12 and data.internal_id=="i12" and data.entries[1].reward.copper==2)
assert(table.concat(data.entries[1].hints,",")=="Nora,Mira")
assert(not data.entries[1].name and not data.entries[1].raw_header)
respond("scan",{revision=3})
local wanted={room_id=12,internal_id="i12",area="Oxenfurt",room_name="Rynek",description="Dziki roznooki elf",name="",guild="",suggestions={"Nora","Mira"},reward={gold=4,copper=2}}
respond("state",{revision=3,next=-1,items={wanted}})
assert(L.registered_tokens["dziki roznooki elf"] and not L.registered_tokens.nora and not L.registered_tokens.mira)
wanted.name="Mira";wanted.guild="WKS";wanted.reward={gold=5}
fire(60);respond("state",{revision=4,next=-1,items={wanted}})
assert(L.registered_tokens.mira and not L.registered_tokens.nora)
R.command(L,"list","Mira")
assert(out[#out]:find("Mira [WKS]",1,true))
L:start_capture();fire(0.05);feed("Brak listu.");fire(1.8)
assert(#queue==0 and L.count==1)
L:start_capture();fire(0.05);feed("| Dziki roznooki elf |");feed("| Nagroda w wysokosci dwoch zlotych monet. |");feed("| Siwy niski elf |");fire(1.8)
assert(#queue==0 and L.count==1)
L:start_capture();fire(0.05);feed("| Dziki roznooki elf |");feed("| Nagroda w wysokosci dwoch zlotych monet. |")
amap.curr.id=13;fire(1.8)
assert(#queue==0 and not next(triggers))
R.sync(L,true)
L:start_capture();fire(0.05);R.reset()
respond("state",{revision=6,next=-1,items={wanted}})
assert(not L.revision and L.count==0 and not next(timers) and not next(triggers))
assert(not next(scripts.tokens.registered.mira.callbacks))
print("Registry: paging, BP updates, local privacy, parser, shared LG, pager, movement, token cleanup and stale replies PASS")
