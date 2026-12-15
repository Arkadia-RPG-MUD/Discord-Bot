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
local C={server="",token=""}
local f=io.open(file,"rb")
if f then
  local raw=f:read("*a");f:close()
  local ok,d=pcall(yajl.to_value,raw)
  if ok and type(d)=="table" then C.server=validServer(d.server) or "";C.token=(C.server~="" and validToken(d.token)) and d.token or "" end
end
local function apply()
  B.url=C.server~="" and C.server.."/api/v1/command" or ""
  B.token=C.token~="" and C.token or "CHANGE_ME"
  ArkadiaRadar.url=C.server~="" and C.server.."/api/v1/map/position" or ""
  ArkadiaRadar.token=B.token
  ArkadiaMob.url=C.server~="" and C.server.."/api/v1/mob" or ""
  ArkadiaMob.token=B.token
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
local function set(nextConfig)
  if not save(nextConfig) then say("Blad zapisu konfiguracji.");return false end
  -- Stop reporting to the old origin before switching credentials.
  if ArkadiaRadar.enabled then ArkadiaRadar.stop(true) end
  if ArkadiaMob.enabled then ArkadiaMob.command("off","") end
  C=nextConfig;apply();return true
end
local oldCommand=B.command
-- Re-loading the package recreates B.command in arkadia_bot.lua, so this is not nested.
local configHelp = "Konfiguracja:\n/bot config server URL\n/bot config token TOKEN\n/bot config status\n/bot config clear\n/bot config help\n/bot info version"
function B.command(module,command,raw)
  module=(module or "help"):lower()
  command=(command or ""):lower()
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
    if set({server=server,token=""}) then say("Zapisano serwer. Ustaw token poleceniem /bot config token TOKEN.") end
  elseif command=="token" then
    if C.server=="" then say("Najpierw ustaw adres serwera.");return end
    if not validToken(raw) then say("Nieprawidlowy token: wymagane 64 male znaki hex.");return end
    if set({server=C.server,token=raw}) then say("Token zapisany dla wszystkich modulow. Wlacz ponownie udostepnianie, jesli potrzebne.") end
  elseif command=="clear" then
    if set({server=C.server,token=""}) then say("Usunieto lokalny token.") end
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
function B.uninstall()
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
  B.command(module,command or "help",args or "")
end)
B.shortAliases.radar=tempAlias("^/radar(?:\\s+(.*))?$",function()
  local raw=(matches[2] or ""):match("^%s*(.-)%s*$")
  B.command("map",raw=="" and "status" or raw,"")
end)
B.shortAliases.mob=tempAlias("^/mob(?:\\s+(.*))?$",function()
  local raw=(matches[2] or ""):match("^%s*(.-)%s*$")
  local cmd,args=raw:match("^(%S+)%s*(.*)$")
  local commands={on=true,off=true,list=true,sync=true,map=true,reset=true,import=true,help=true}
  if cmd and commands[cmd] then B.command("mob",cmd,args)
  else B.command("mob","list",raw) end
end)
B.packageHandler=registerAnonymousEventHandler("sysUninstallPackage",function(_,name)
  if name=="ArkadiaBot" then B.uninstall() end
end)
say("Arkadia Bot v"..B.version..". /bot help")
