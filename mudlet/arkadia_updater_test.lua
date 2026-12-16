-- Offline state-machine test, run with Lua + lfs. Optional third argument:
-- missing (no native bit library) or broken (invalid native bit library).
local mode=arg[3]
if mode=='missing' or mode=='broken' then
  bit32=nil;bit=nil
  if mode=='broken' then bit32={band=function() error('broken bit32') end} end
  local originalRequire=require
  function require(name)
    if name=='bit' or name=='bit32' then error('unavailable '..name) end
    return originalRequire(name)
  end
end
local profile=assert(arg[1]);local output,events,timers,downloads={}, {}, {}, {}
local ids,removed,installed=0,0,0
local names={'ArkadiaBot.mpackage'}
local failInstall,failUninstall=false,false
function echo(s) assert(not s:find('[\128-\255]'));output[#output+1]=s end
function getMudletHomeDir() return profile end
function registerAnonymousEventHandler(name,fn) ids=ids+1;events[ids]={name,fn};return ids end
function killAnonymousEventHandler(i) events[i]=nil end
function tempTimer(_,fn) ids=ids+1;timers[ids]=fn;return ids end
function killTimer(i) timers[i]=nil end
function downloadFile(path,url) downloads[#downloads+1]={path=path,url=url};return true end
function getPackages() return names end
function uninstallPackage(name)
  assert(name==names[1]);if failUninstall then return nil,'save in progress' end
  removed=removed+1;ArkadiaBot.updater.stop();names={};ArkadiaBot.configAlias=nil;return true
end
function installPackage(path)
  installed=installed+1
  if failInstall and path:find('/new/',1,true) then return nil,'bad package' end
  names={'ArkadiaBot'};ArkadiaBot.version=path:find('/old/',1,true) and '0.9.0' or '0.10.0';ArkadiaBot.configAlias=42
  dofile('mudlet/arkadia_updater.lua');return true
end
local function fire(name,...)
  local keys={};for id,e in pairs(events) do if e[1]==name then keys[#keys+1]=id end end
  for _,id in ipairs(keys) do if events[id] then events[id][2](name,...) end end
end
local function reply(data,expected)
  local d=downloads[#downloads];assert(d.url:sub(-#expected)==expected,d.url)
  local f=assert(io.open(d.path,'wb'));f:write(data);f:close();fire('sysDownloadDone',d.path,#data)
end
local function boot()
  if ArkadiaBot and ArkadiaBot.updater then ArkadiaBot.updater.stop() end
  ArkadiaBot={version='0.9.0',configAlias=1};names={'ArkadiaBot.mpackage'}
  dofile('mudlet/arkadia_updater.lua');return ArkadiaBot.updater
end
local u=boot()
assert(u.sha256('')=='e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855')
assert(u.sha256('abc')=='ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad')
if mode=='missing' or mode=='broken' then assert(u.hashBackend()=='Lua') end
assert(u.sha256(string.rep('a',1000))=='41edece42d63e8d9bf515a9ba6932e1c20cbc9f5a5d134645adb5db1b9737ea3')
local package='PK\003\004mock package for updater tests'
if arg[4] then local f=assert(io.open(arg[4],'rb'));package=f:read('*a');f:close() end
local sum=u.sha256(package)..'  ArkadiaBot.mpackage\n'
if arg[2] and arg[2]~='' then assert(u.sha256(package)==arg[2]) end
assert(#downloads==0);fire('sysLoadEvent',false);assert(#downloads==0)
local quiet=#output
fire('sysLoadEvent',true);assert(#downloads==1);fire('sysLoadEvent',true);assert(#downloads==1)
reply('0.9.0\n','latest/download/VERSION');assert(removed==0 and u.latest=='0.9.0' and u.checkedAt and u.lastResult)
assert(#output==quiet,'no new version on startup must be quiet')
fire('sysConnectionEvent');fire('sysLoadEvent',false);fire('sysLoadEvent',true);assert(#downloads==1)
u.command('status');u.command('help');assert(#downloads==1)
u.command('check');reply('0.10.0\n','latest/download/VERSION');assert(#downloads==2 and removed==0)
u.command('now');reply('0.8.9\n','latest/download/VERSION');assert(removed==0 and output[#output]:find('Brak nowszej wersji',1,true))
u.command('now');assert(u.latest==nil and u.checkedAt==nil);reply('bad\n','latest/download/VERSION');assert(removed==0 and u.latest==nil and u.lastResult:find('Nieprawidlowa',1,true))
u.command('now');local d=downloads[#downloads];fire('sysDownloadError','404','other');assert(#downloads==5);fire('sysDownloadError','404',d.path);assert(removed==0)
local function prepare(bad)
  u=ArkadiaBot.updater;u.command('now');local count=#downloads;u.command('now');assert(#downloads==count)
  reply('0.10.0\n','latest/download/VERSION');reply(sum,'download/v0.10.0/SHA256SUMS')
  reply(bad and package..'x' or package,'download/v0.10.0/ArkadiaBot.mpackage')
  if not bad then reply(sum,'download/v0.9.0/SHA256SUMS');reply(package,'download/v0.9.0/ArkadiaBot.mpackage') end
end
prepare(true);assert(removed==0 and installed==0)
failUninstall=true;prepare(false);assert(removed==0 and installed==0);failUninstall=false
failInstall=true;prepare(false);assert(removed==1 and installed==2 and ArkadiaBot.version=='0.9.0');failInstall=false
prepare(false);assert(removed==2 and installed==3 and ArkadiaBot.version=='0.10.0')
local n=#downloads;fire('sysLoadEvent',true);assert(#downloads==n)
assert(table.concat(output):find('Przywrocono poprzednia wersje.',1,true))
assert(table.concat(output):find('Aktualizacja zakonczona: v0.10.0',1,true))
-- Timeout and late events cannot restart the job.
u=boot();u.check(true);local path=downloads[#downloads].path;local t;for _,fn in pairs(timers) do t=fn end;assert(t);t();local count=#downloads;fire('sysDownloadDone',path);assert(#downloads==count)
u.stop();assert(next(events)==nil and next(timers)==nil)
u=boot();u.auto=false;local n2=#downloads;fire('sysLoadEvent',true);assert(#downloads==n2)
u.command('check');assert(#downloads==n2+1);reply('0.9.0\n','latest/download/VERSION');u.stop()
print('Updater: SHA-256 ('..(mode or 'native')..'), startup only, manual, status, no downgrade, errors, duplicate guard, rollback, cleanup PASS')
