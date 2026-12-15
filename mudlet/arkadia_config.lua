-- Shared profile configuration for all modules of the ArkadiaBot package.
-- This file is loaded after timer, radar and mob scripts.
local B=ArkadiaBot
if B.configAlias then pcall(killAlias,B.configAlias) end
for _,id in pairs(B.shortAliases or {}) do pcall(killAlias,id) end
B.shortAliases={}
if B.packageHandler then pcall(killAnonymousEventHandler,B.packageHandler) end
local file=getMudletHomeDir().."/arkadia_bot_config.json"
local function validServer(s)
  if type(s)~="string" then return nil end
  s=s:gsub("/+$","")
  -- Only a HTTPS origin, without credentials, path, query or fragment.
  local host=s:match("^https://([A-Za-z0-9.:%-]+)$")
  if not host or not host:match("^[A-Za-z0-9]") then return nil end
  local name,port=host:match("^([A-Za-z0-9.%-]+):(%d+)$")
  if not name then name=host:match("^([A-Za-z0-9.%-]+)$") end
  if not name or (port and (tonumber(port)<1 or tonumber(port)>65535)) then return nil end
  return s
end
local function validToken(s) return type(s)=="string" and #s==64 and s:match("^[a-f0-9]+$")~=nil end
local function say(s) echo("\n[bot] "..s.."\n") end
local C={server="",token="",mob_enabled=true,mob_map=true,radar_enabled=false,auto_update=true}
local function copyConfig()
  local n={};for k,v in pairs(C) do n[k]=v end;return n
end
local f=io.open(file,"rb")
if f then
  local raw=f:read("*a");f:close()
  local ok,d=pcall(yajl.to_value,raw)
  if ok and type(d)=="table" then
    C.server=validServer(d.server) or "";C.token=(C.server~="" and validToken(d.token)) and d.token or ""
    for _,k in ipairs({"mob_enabled","mob_map","radar_enabled","auto_update"}) do if type(d[k])=="boolean" then C[k]=d[k] end end
  end
end
local function apply()
  B.url=C.server~="" and C.server.."/api/v1/command" or ""
  B.token=C.token~="" and C.token or "CHANGE_ME"
  ArkadiaRadar.url=C.server~="" and C.server.."/api/v1/map/position" or ""
  ArkadiaRadar.token=B.token
  ArkadiaMob.url=C.server~="" and C.server.."/api/v1/mob" or ""
  ArkadiaMob.token=B.token
  ArkadiaMob.mapOn=C.mob_map
  B.updater.auto=C.auto_update
end
local function save(nextConfig)
  local tmp=file..".tmp"
  local ok,raw=pcall(yajl.to_string,nextConfig);if not ok then return false end
  local out=io.open(tmp,"wb");if not out then return false end
  local wrote=out:write(raw);local closed=out:close()
  if not wrote or not closed then os.remove(tmp);return false end
  -- On Windows rename cannot replace an existing file. Preserve old config until new one exists.
  if not os.rename(tmp,file) then
    local backup=file..".bak";os.remove(backup)
    if not os.rename(file,backup) then os.remove(tmp);return false end
    if not os.rename(tmp,file) then os.rename(backup,file);os.remove(tmp);return false end
    os.remove(backup)
  end
  return true
end
-- Desired settings are separate from live state: disconnect/uninstall never changes them.
local allowed, pending, timeout, readyRoom
local retryAt=0
local function cancelCheck()
  pending=nil;allowed=nil
  if timeout then killTimer(timeout);timeout=nil end
end
local function connected() local _,_,ok=getConnectionInfo();return ok==true end
local function currentRoom() return amap and amap.curr and tonumber(amap.curr.id) end
local function applyPreferences()
  if not allowed or not readyRoom or readyRoom~=currentRoom() or not connected() then return end
  ArkadiaMob.mapOn=C.mob_map
  if allowed.mob and C.mob_enabled and not ArkadiaMob.enabled then ArkadiaMob.start(true) end
  if allowed.map and C.radar_enabled and not ArkadiaRadar.enabled then ArkadiaRadar.start() end
end
local function ensure()
  if not connected() or not readyRoom or C.server=="" or C.token=="" then return end
  if allowed then applyPreferences();return end
  if pending or getEpoch()<retryAt then return end
  B.startupSerial=(B.startupSerial or 0)+1
  pending=B.url.."?startup="..tostring(getEpoch()).."-"..B.startupSerial
  local ok,ret=pcall(postHTTP,yajl.to_string({module="info",command="modules",params={status="active"}}),pending,{Authorization="Bearer "..C.token,["Content-Type"]="application/json"})
  if not ok or ret==false then pending=nil;retryAt=getEpoch()+30;say("Nie udalo sie sprawdzic dostepu do konta.");return end
  timeout=tempTimer(20,function() timeout=nil;pending=nil;retryAt=getEpoch()+30;say("Limit czasu sprawdzania dostepu do konta.") end)
end
local function set(nextConfig)
  if not save(nextConfig) then say("Blad zapisu konfiguracji.");return false end
  -- Stop reporting to the old origin before switching credentials.
  ArkadiaRadar.stop(true);ArkadiaMob.stop(true);cancelCheck();retryAt=0
  C=nextConfig;apply();ensure();return true
end
local function preference(key,value)
  local n=copyConfig();n[key]=value
  if not save(n) then say("Blad zapisu konfiguracji.");return false end
  C=n;return true
end
local oldCommand=B.command
-- Re-loading the package recreates B.command in arkadia_bot.lua, so this is not nested.
local configHelp = "Konfiguracja:\n/bot config server URL\n/bot config token TOKEN\n/bot config status\n/bot config clear\n/bot config help\n/bot info version\n/bot update help"
function B.command(module,command,raw)
  module=(module or "help"):lower()
  command=(command or ""):lower()
  if module=="update" then
    if command=="on" or command=="off" then
      if preference("auto_update",command=="on") then
        B.updater.auto=C.auto_update
        say("Automatyczne aktualizacje: "..(C.auto_update and "ON" or "OFF"))
      end
    else B.updater.command(command) end
    return
  end
  if module=="config" and command=="help" then say(configHelp);return end
  if module=="help" or command=="help" then
    local target=module=="help" and "" or module
    if C.server=="" or C.token=="" then
      if target=="" or target=="info" then say(configHelp.."\n/bot help - pomoc po skonfigurowaniu konta")
      else say("Najpierw skonfiguruj konto: /bot config help") end
      return
    end
    return B.request("info","help",{module=target})
  end
  if module~="config" then
    if (module=="map" or module=="mob") and (command=="on" or command=="off" or command=="status" or (module=="mob" and command=="map")) then
      if allowed and not allowed[module] then say("Nieznana komenda.");return end
      local field=module=="map" and "radar_enabled" or "mob_enabled"
      local obj=module=="map" and ArkadiaRadar or ArkadiaMob
      if command=="status" then
        say((module=="map" and "Radar" or "Tracker")..(obj.enabled and " wlaczony" or " wylaczony").." | Auto-start: "..(C[field] and "ON" or "OFF"))
        if module=="mob" then say("Podswietlanie mapy: "..(C.mob_map and "ON" or "OFF")) elseif obj.enabled then say("Lokacja: "..tostring(obj.lastRoom or "nieznana")) end
        return
      end
      if command=="map" then
        raw=(raw or ""):match("^%s*(.-)%s*$"):lower()
        if raw~="on" and raw~="off" then say("Podswietlanie mapy: "..(C.mob_map and "ON" or "OFF"));return end
        if preference("mob_map",raw=="on") then ArkadiaMob.command("map",raw) end
        return
      end
      if not preference(field,command=="on") then return end
      if command=="off" then obj.stop(true);say("Wylaczono; auto-start OFF.")
      else say("Zapisano auto-start ON.");ensure() end
      return
    end
    if C.server=="" or C.token=="" then
      if module=="info" and command=="version" then say("Mudlet script v"..B.version) else say("Najpierw ustaw /bot config server oraz /bot config token.") end
      return
    end
    return oldCommand(module,command,raw)
  end
  raw=(raw or ""):match("^%s*(.-)%s*$")
  if command=="server" then
    local server=validServer(raw)
    if not server then say("Podaj adres HTTPS, np. https://bot.example.org");return end
    if server==C.server then say("Adres serwera bez zmian.");return end
    local n=copyConfig();n.server=server;n.token=""
    if set(n) then say("Zapisano serwer. Ustaw token poleceniem /bot config token TOKEN.") end
  elseif command=="token" then
    if C.server=="" then say("Najpierw ustaw adres serwera.");return end
    if not validToken(raw) then say("Nieprawidlowy token: wymagane 64 male znaki hex.");return end
    local n=copyConfig();n.token=raw
    if set(n) then say("Token zapisany dla wszystkich modulow.") end
  elseif command=="clear" then
    local n=copyConfig();n.token=""
    if set(n) then say("Usunieto lokalny token.") end
  elseif command=="status" then
    say("Serwer: "..(C.server~="" and C.server or "nieustawiony").." | Token: "..(C.token~="" and "ustawiony" or "brak"))
  else say("Komendy: /bot config server URL | token TOKEN | status | clear") end
end
-- Retire only the known legacy Mob Tracker supplied with the migration.
-- Never delete saved files, nor disable aliases/scripts belonging to Arkadia itself.
-- A permanent old script must still be disabled in the Script editor, otherwise
-- it can re-register its handlers on the next profile reload.
local function retireLegacyMob()
  local old=mob_tracker
  if type(old)~="table" or type(old.auto_scan_current_room)~="function"
      or type(old.config)~="table" or type(old.aliases)~="table"
      or type(old.handlers)~="table" or type(old.runtime)~="table" then return false end
  old.config.auto_add_enabled=false
  for _,id in pairs(old.aliases) do pcall(killAlias,id) end
  for _,id in pairs(old.handlers) do pcall(killAnonymousEventHandler,id) end
  if old.runtime.scan_timer then pcall(killTimer,old.runtime.scan_timer) end
  old.runtime.scan_timer=nil;old.aliases={};old.handlers={}
  if type(old.map_unhighlight_all)=="function" then pcall(old.map_unhighlight_all,old) end
  -- Its delayed callbacks consult this global, so they become no-ops.
  mob_tracker=nil
  return true
end
if retireLegacyMob() then
  say("Stary Mob Tracker zatrzymany. Wylacz jego skrypt w edytorze Mudleta, aby nie uruchomil sie ponownie.")
end
apply()
B.lifecycleHandlers={}
local function event(name,fn) B.lifecycleHandlers[#B.lifecycleHandlers+1]=registerAnonymousEventHandler(name,fn) end
local function resetSession() readyRoom=nil;cancelCheck();retryAt=0 end
for _,name in ipairs({"sysConnectionEvent","sysDisconnectionEvent","sysExitEvent"}) do event(name,resetSession) end
event("amapNewLocation",function() readyRoom=nil end)
event("gmcp.objects.nums",function() readyRoom=currentRoom();ensure() end)
event("sysPostHttpDone",function(_,url,body)
  if not pending or url~=pending then return end
  cancelCheck()
  local ok,d=pcall(yajl.to_value,body)
  if not ok or type(d)~="table" or type(d.modules)~="table" then retryAt=getEpoch()+30;say("Nie udalo sie sprawdzic dostepu do konta.");return end
  allowed={};for _,m in ipairs(d.modules) do allowed[m]=true end
  applyPreferences()
end)
event("sysPostHttpError",function(_,_,url) if pending and url==pending then cancelCheck();retryAt=getEpoch()+30;say("Nie udalo sie sprawdzic dostepu do konta.") end end)
function B.uninstall()
  if B.updater then B.updater.stop() end
  cancelCheck()
  for _,id in pairs(B.lifecycleHandlers or {}) do pcall(killAnonymousEventHandler,id) end
  B.lifecycleHandlers={}
  if ArkadiaRadar and ArkadiaRadar.uninstall then ArkadiaRadar.uninstall() end
  if ArkadiaMob and ArkadiaMob.uninstall then ArkadiaMob.uninstall() end
  for _,field in ipairs({"doneHandler","errorHandler","packageHandler"}) do
    local id=B[field];if id then pcall(killAnonymousEventHandler,id) end
    B[field]=nil
  end
  if B.configAlias then pcall(killAlias,B.configAlias);B.configAlias=nil end
  for _,id in pairs(B.shortAliases or {}) do pcall(killAlias,id) end
  B.shortAliases={}
  B.uninstall=nil
end
-- Three disjoint aliases, all dispatch through B.command. No second module handler.
-- Keep old manual aliases disabled in the profile.
B.configAlias=tempAlias("^/bot(?:\\s+(.*))?\\s*$",function()
  local raw=(matches[2] or ""):match("^%s*(.-)%s*$")
  local module,rest=raw:match("^(%S+)%s*(.*)$")
  if not module or module=="help" then B.command("help","","");return end
  local command,args=rest:match("^(%S+)%s*(.*)$")
  B.command(module,command or (module=="update" and "now" or "help"),args or "")
end)
B.shortAliases.radar=tempAlias("^/radar(?:\\s+(.*))?$",function()
  local raw=(matches[2] or ""):match("^%s*(.-)%s*$")
  B.command("map",raw=="" and "status" or raw,"")
end)
B.shortAliases.mob=tempAlias("^/mob(?:\\s+(.*))?$",function()
  local raw=(matches[2] or ""):match("^%s*(.-)%s*$")
  local cmd,args=raw:match("^(%S+)%s*(.*)$")
  local commands={on=true,off=true,list=true,sync=true,map=true,reset=true,import=true,help=true,status=true}
  if cmd and commands[cmd] then B.command("mob",cmd,args)
  else B.command("mob","list",raw) end
end)
B.packageHandler=registerAnonymousEventHandler("sysUninstallPackage",function(_,name)
  if name=="ArkadiaBot" or name=="ArkadiaBot.mpackage" then B.uninstall() end
end)
say("Arkadia Bot v"..B.version..". /bot help")

-- Installing/reloading while already in the game: reuse the current mapper snapshot.
if connected() and gmcp and gmcp.objects and type(gmcp.objects.nums)=="table" then readyRoom=currentRoom();ensure() end
