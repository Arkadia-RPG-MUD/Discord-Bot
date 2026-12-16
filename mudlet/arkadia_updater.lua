-- Profile-load / manual updater. No periodic network polling and no account token.
local B=ArkadiaBot
local U={}
B.updater=U
local base='https://github.com/Arkadia-RPG-MUD/arkadia-bot-mudlet/releases/'
local asset='ArkadiaBot.mpackage'
local handlers, job={},nil
local function say(s) echo('\n[UPDATE] '..s..'\n') end
local function trace(s) if B.trace then B.trace("UPDATE",s) end end
local function version(s)
  if type(s)~='string' then return end
  local a,b,c=s:match('^(%d+)%.(%d+)%.(%d+)$')
  if not a or #a>8 or #b>8 or #c>8 then return end
  local v={tonumber(a),tonumber(b),tonumber(c)}
  if table.concat(v,'.')~=s then return end
  return v
end
local function newer(a,b)
  a,b=version(a),version(b);if not a or not b then return false end
  for i=1,3 do if a[i]~=b[i] then return a[i]>b[i] end end
  return false
end
-- SHA-256: prefer working native bit operations, but never require an external
-- library. The fallback uses only exact 32-bit arithmetic (also on Lua 5.1).
local function portableBits()
  local AND,XOR={},{}
  for a=0,15 do
    AND[a],XOR[a]={},{}
    for b=0,15 do
      local x,y,m,c,d=a,b,1,0,0
      for _=1,4 do
        local i,j=x%2,y%2
        if i==1 and j==1 then c=c+m end
        if i~=j then d=d+m end
        x,y,m=math.floor(x/2),math.floor(y/2),m*2
      end
      AND[a][b],XOR[a][b]=c,d
    end
  end
  local function op(a,b,t)
    a,b=a%4294967296,b%4294967296
    local n,m=0,1
    for _=1,8 do
      n=n+t[a%16][b%16]*m
      a,b,m=math.floor(a/16),math.floor(b/16),m*16
    end
    return n
  end
  local function xor(a,b,c)
    local n=op(a,b,XOR)
    if c~=nil then n=op(n,c,XOR) end
    return n
  end
  local function rshift(a,k) return math.floor((a%4294967296)/2^k) end
  local function rrotate(a,k)
    a=a%4294967296;local m=2^k
    return math.floor(a/m)+(a%m)*2^(32-k)
  end
  return {band=function(a,b) return op(a,b,AND) end,bxor=xor,
    bnot=function(a) return 4294967295-a%4294967296 end,
    rshift=rshift,rrotate=rrotate}
end
local function sha256With(data,bitlib)
  local band,bxor,bnot,rshift=bitlib.band,bitlib.bxor,bitlib.bnot,bitlib.rshift
  local rotr=bitlib.rrotate or bitlib.ror
  local function add(...) local n=0;for i=1,select('#',...) do n=n+select(i,...) end;return n%4294967296 end
  local function be(n) return string.char(math.floor(n/16777216)%256,math.floor(n/65536)%256,math.floor(n/256)%256,n%256) end
  local K={0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2}
  local H={0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19}
  local n=#data;data=data..'\128'..string.rep('\0',(55-n)%64)..be(math.floor(n/536870912))..be(n*8)
  for i=1,#data,64 do
    local w={};for j=0,15 do local a,b,c,d=data:byte(i+j*4,i+j*4+3);w[j]=((a*256+b)*256+c)*256+d end
    for j=16,63 do local x,y=w[j-15],w[j-2];w[j]=add(w[j-16],bxor(rotr(x,7),rotr(x,18),rshift(x,3)),w[j-7],bxor(rotr(y,17),rotr(y,19),rshift(y,10))) end
    local a,b,c,d,e,f,g,h=(table.unpack or unpack)(H)
    for j=0,63 do
      local t1=add(h,bxor(rotr(e,6),rotr(e,11),rotr(e,25)),bxor(band(e,f),band(bnot(e),g)),K[j+1],w[j])
      local t2=add(bxor(rotr(a,2),rotr(a,13),rotr(a,22)),bxor(band(a,b),band(a,c),band(b,c)))
      h,g,f,e,d,c,b,a=g,f,e,add(d,t1),c,b,a,add(t1,t2)
    end
    local v={a,b,c,d,e,f,g,h};for j=1,8 do H[j]=add(H[j],v[j]) end
  end
  local result={};for i=1,8 do result[i]=string.format('%08x',H[i]) end;return table.concat(result)
end
local hashBackend,hashBackendName
local function selectHashBackend()
  local function usable(lib)
    if type(lib)~='table' then return false end
    local ok,h=pcall(sha256With,'abc',lib)
    return ok and h=='ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad'
  end
  for _,name in ipairs({'bit32','bit'}) do
    local lib=_G[name]
    if usable(lib) then return lib,name end
    local ok,v=pcall(require,name)
    if ok and usable(v) then return v,name end
  end
  local lib=portableBits()
  if usable(lib) then return lib,'Lua' end
end
local function sha256(data)
  if not hashBackend then hashBackend,hashBackendName=selectHashBackend() end
  if not hashBackend then return nil end
  local ok,h=pcall(sha256With,data,hashBackend)
  if ok then return h end
  -- A broken native library must not bypass package verification.
  hashBackend,hashBackendName=portableBits(),'Lua'
  ok,h=pcall(sha256With,data,hashBackend)
  if ok then return h end
end
U.sha256=sha256 -- also used by regression tests
U.hashBackend=function() return hashBackendName end
local function read(path,limit)
  local f=io.open(path,'rb');if not f then return end
  local s=f:read(limit+1);f:close();if s and #s<=limit then return s end
end
local function packageNames()
  local names={};for _,name in pairs(getPackages()) do
    if name=='ArkadiaBot' or name=='ArkadiaBot.mpackage' then names[#names+1]=name end
  end;return names
end
local function cleanup(j,keep)
  if j.timeout then pcall(killTimer,j.timeout);j.timeout=nil end
  for _,p in ipairs(j.files) do if not keep or p~=j.backup then os.remove(p) end end
  if not keep then pcall(j.fs.rmdir,j.dir..'/old');pcall(j.fs.rmdir,j.dir..'/new');pcall(j.fs.rmdir,j.dir) end
end
local function finish(message,quietAuto)
  local j=job;job=nil;if j then cleanup(j) end
  U.lastResult=message
  if quietAuto and j and j.auto then trace(message) else say(message) end
end
local function fetch(j,stage,path,url)
  j.stage=stage;j.path=path;j.files[#j.files+1]=path
  if j.timeout then killTimer(j.timeout) end
  j.timeout=tempTimer(60,function() if job==j then finish('Limit czasu pobierania z GitHuba ('..stage..', 60 s). Pakiet bez zmian.') end end)
  local ok,result,err=pcall(downloadFile,path,url)
  if not ok or result==false or (result==nil and err~=nil) then
    local detail=B.httpError and B.httpError(ok and err or result) or "nie mozna rozpoczac pobierania"
    finish('GitHub ('..stage..'): '..detail..'. Pakiet bez zmian.')
  end
end
local function digest(path)
  local s=read(path,512);if not s then return end
  local h=s:match('^([a-fA-F0-9]+)  ArkadiaBot%.mpackage%s*$')
  if h and #h==64 then return h:lower() end
end
local function verified(path,expected)
  local s=read(path,2*1024*1024)
  return s and s:sub(1,4)=='PK\003\004' and expected and sha256(s)==expected
end
local function tagged(v,name) return base..'download/v'..v..'/'..name end
local function replace(j)
  -- Detach this job before uninstalling our own script (which kills its handlers).
  job=nil;if j.timeout then killTimer(j.timeout);j.timeout=nil end
  local names=packageNames()
  if #names~=1 then cleanup(j);say('Nie znaleziono jednego pakietu ArkadiaBot. Aktualizacja anulowana.');return end
  B.updateChecked=true -- self-install must not start a second automatic check
  say('Instalowanie v'..j.target..'...')
  local ok=pcall(uninstallPackage,names[1])
  if not ok or #packageNames()~=0 then cleanup(j);say('Nie udalo sie odinstalowac pakietu. Sprobuj ponownie recznie.');return end
  -- A successful install is confirmed by both package registry and initialized client.
  local function install(path,wanted)
    local success,result=pcall(installPackage,path)
    return success and result~=false and #packageNames()==1 and ArkadiaBot and ArkadiaBot.version==wanted and ArkadiaBot.configAlias~=nil
  end
  if install(j.package,j.target) then cleanup(j);ArkadiaBot.updater.latest=j.target;ArkadiaBot.updater.checkedAt=U.checkedAt;ArkadiaBot.updater.lastResult='Aktualizacja zakonczona: v'..j.target;say(ArkadiaBot.updater.lastResult);return end
  say('Instalacja nie powiodla sie. Przywracanie v'..j.current..'...')
  for _,name in ipairs(packageNames()) do pcall(uninstallPackage,name) end
  if #packageNames()==0 and install(j.backup,j.current) then cleanup(j);ArkadiaBot.updater.latest=j.target;ArkadiaBot.updater.checkedAt=U.checkedAt;ArkadiaBot.updater.lastResult='Przywrocono poprzednia wersje.';say(ArkadiaBot.updater.lastResult);return end
  cleanup(j,true);say('Nie udalo sie przywrocic pakietu. Kopia poprzedniej wersji: '..j.backup:gsub('[^ -~]','?'))
end
local function done(_,path)
  local j=job;if not j or path~=j.path then return end
  if j.timeout then killTimer(j.timeout);j.timeout=nil end
  if j.stage=='version' then
    local s=read(path,128);s=s and s:match('^%s*(.-)%s*$')
    if not version(s) then finish('Nieprawidlowa wersja w GitHub Release.');return end
    U.latest=s;U.checkedAt=os.date('%Y-%m-%d %H:%M:%S')
    if not newer(s,j.current) then finish('Brak nowszej wersji (lokalna v'..j.current..', GitHub v'..s..').',true);return end
    j.target=s;say('Dostepna wersja v'..s..' (lokalna v'..j.current..').')
    if not j.apply then finish('Aby zainstalowac: /bot update now');return end
    if sha256('abc')~='ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad' then finish('Blad autotestu SHA-256. Pakiet bez zmian.');return end
    trace('SHA-256: '..hashBackendName)
    fetch(j,'sum',j.dir..'/new/SHA256SUMS',tagged(s,'SHA256SUMS'))
  elseif j.stage=='sum' then
    j.hash=digest(path);if not j.hash then finish('Nieprawidlowa suma SHA-256. Pakiet bez zmian.');return end
    fetch(j,'package',j.package,tagged(j.target,asset))
  elseif j.stage=='package' then
    if not verified(path,j.hash) then finish('Weryfikacja SHA-256 nieudana. Pakiet bez zmian.');return end
    trace('SHA-256 OK. Pobieranie kopii poprzedniej wersji.')
    fetch(j,'oldsum',j.dir..'/old/SHA256SUMS',tagged(j.current,'SHA256SUMS'))
  elseif j.stage=='oldsum' then
    j.oldhash=digest(path);if not j.oldhash then finish('Brak poprawnej sumy kopii. Pakiet bez zmian.');return end
    fetch(j,'backup',j.backup,tagged(j.current,asset))
  elseif j.stage=='backup' then
    if not verified(path,j.oldhash) then finish('Kopia poprzedniej wersji niezweryfikowana. Pakiet bez zmian.');return end
    replace(j)
  end
end
function U.check(apply,auto)
  if job then say('Sprawdzanie aktualizacji juz trwa.');return end
  if not version(B.version) then say('Nieprawidlowa wersja lokalna.');return end
  if type(downloadFile)~='function' or type(getPackages)~='function' or type(installPackage)~='function' or type(uninstallPackage)~='function' then say('Wymagany aktualny Mudlet (4.20+).');return end
  local fs=lfs;if not fs then local ok,v=pcall(require,'lfs');if ok then fs=v end end
  if not fs then say('Brak LuaFileSystem.');return end
  local dir
  for i=1,100 do
    B.updateSerial=(B.updateSerial or 0)+1
    local candidate=getMudletHomeDir()..'/arkadia_update_'..os.time()..'_'..B.updateSerial
    if fs.mkdir(candidate) then dir=candidate;break end
  end
  if not dir then say('Nie mozna utworzyc katalogu aktualizacji.');return end
  if not fs.mkdir(dir..'/new') or not fs.mkdir(dir..'/old') then pcall(fs.rmdir,dir..'/new');pcall(fs.rmdir,dir..'/old');pcall(fs.rmdir,dir);say('Blad katalogu aktualizacji.');return end
  job={auto=auto,dir=dir,fs=fs,files={},apply=apply,current=B.version,package=dir..'/new/'..asset,backup=dir..'/old/'..asset}
  U.latest=nil;U.checkedAt=nil;U.lastResult=nil
  if auto then trace('Sprawdzanie aktualizacji na GitHubie...') else say('Sprawdzanie aktualizacji na GitHubie...') end
  fetch(job,'version',dir..'/VERSION',base..'latest/download/VERSION')
end
function U.command(cmd)
  if cmd=='check' then U.check(false)
  elseif cmd=='now' or cmd=='' then U.check(true)
  elseif cmd=='status' then
    say('Lokalna: v'..B.version..' | GitHub: '..(U.latest and 'v'..U.latest or (job and 'sprawdzanie' or 'nie sprawdzono'))..' | '..(job and 'w toku' or 'bezczynny')..' | Auto: '..(U.auto==false and 'OFF' or 'ON'))
    if U.checkedAt then say('Sprawdzono: '..U.checkedAt) end
    if U.lastResult then say('Wynik: '..U.lastResult) end
  else say('/bot update check - sprawdz\n/bot update now - sprawdz i zainstaluj\n/bot update status - status\n/bot update on|off - zapamietaj auto-update\nAutomatycznie: tylko przy ladowaniu profilu.') end
end
local function event(name,fn) handlers[#handlers+1]=registerAnonymousEventHandler(name,fn) end
event('sysDownloadDone',done)
event('sysDownloadError',function(_,message,path)
  if job and path==job.path then
    local detail=B.httpError and B.httpError(message) or "blad pobierania"
    finish('GitHub ('..job.stage..'): '..detail..'. Pakiet bez zmian.')
  end
end)
event('sysLoadEvent',function(_,fresh)
  if fresh==false or B.updateChecked then return end
  B.updateChecked=true;if U.auto~=false then U.check(true,true) end
end)
function U.stop()
  if job then local j=job;job=nil;cleanup(j) end
  for _,id in ipairs(handlers) do pcall(killAnonymousEventHandler,id) end
  handlers={}
end
