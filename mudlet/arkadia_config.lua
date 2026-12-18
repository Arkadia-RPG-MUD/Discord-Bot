-- Shared profile configuration for all modules of the ArkadiaBot package.
-- This file is loaded after timer, radar and mob scripts.
local B=ArkadiaBot
local R=B.registry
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
local C={debug=false,server="",token="",mob_enabled=true,lg_enabled=true,bp_enabled=true,mob_map=true,mob_delay_ms=500,radar_enabled=false,auto_update=true,calendar_enabled=true,calendar_system_auto=false,calendar_clock=true,calendar_clock_x=-1,calendar_clock_y=-1}
local function copyConfig()
  local n={};for k,v in pairs(C) do n[k]=v end;return n
end
local f=io.open(file,"rb")
if f then
  local raw=f:read("*a");f:close()
  local ok,d=pcall(yajl.to_value,raw)
  if ok and type(d)=="table" then
    C.server=validServer(d.server) or "";C.token=(C.server~="" and validToken(d.token)) and d.token or ""
    local ms=d.mob_delay_ms
    if type(ms)=="number" and ms>=0 and ms<=5000 and ms%1==0 then C.mob_delay_ms=ms end
    for _,k in ipairs({"debug","mob_enabled","lg_enabled","bp_enabled","mob_map","radar_enabled","auto_update","calendar_enabled","calendar_system_auto","calendar_clock"}) do if type(d[k])=="boolean" then C[k]=d[k] end end
    for _,k in ipairs({"calendar_clock_x","calendar_clock_y"}) do
      if type(d[k])=="number" and d[k]>=-1 and d[k]<=10000 and d[k]==math.floor(d[k]) then C[k]=d[k] end
    end
  end
end
local function apply()
  B.debugEnabled=C.debug
  B.url=C.server~="" and C.server.."/api/v1/command" or ""
  B.token=C.token~="" and C.token or "CHANGE_ME"
  ArkadiaRadar.url=C.server~="" and C.server.."/api/v1/map/position" or ""
  ArkadiaRadar.token=B.token
  ArkadiaMob.url=C.server~="" and C.server.."/api/v1/mob" or ""
  ArkadiaMob.token=B.token
  ArkadiaMob.mapOn=C.mob_map
  ArkadiaMob.setDelay(C.mob_delay_ms)
  B.updater.auto=C.auto_update
  if ArkadiaCalendar then ArkadiaCalendar.autoSystem=C.calendar_system_auto end
  if ArkadiaCalendar and ArkadiaCalendar.configureClock then ArkadiaCalendar.configureClock(C.calendar_clock,C.calendar_clock_x,C.calendar_clock_y) end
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
local allowed, pending, timeout, readyRoom, manualAccess
local retryAt=0
local accessState="nie sprawdzono"
local function missingConfig()
  if C.server=="" then
    say("Nastepny krok: /bot config server https://ADRES_SERWERA.com\nNastepnie wygeneruj/skopiuj token w WWW -> Moje konto i wpisz /bot config token TOKEN.")
    return true
  elseif C.token=="" then
    say("Nastepny krok: wygeneruj/skopiuj token w WWW -> Moje konto ( "..C.server.."/account ) i wpisz /bot config token TOKEN.")
    return true
  end
  return false
end
local function cancelCheck()
  pending=nil;allowed=nil
  if timeout then killTimer(timeout);timeout=nil end
end
local function connected() local _,_,ok=getConnectionInfo();return ok==true end
local function currentRoom() return amap and amap.curr and tonumber(amap.curr.id) end
local function applyPreferences()
  if not allowed then return end
  if R then
    local online=connected()
    R.enable(R.bp,online and allowed.bp and C.bp_enabled)
    R.enable(R.lg,online and allowed.lg and C.lg_enabled)
  end
  if ArkadiaCalendar and not allowed.calendar and ArkadiaCalendar.enabled then ArkadiaCalendar.stop() end
  if connected() and allowed.calendar and C.calendar_enabled and ArkadiaCalendar and not ArkadiaCalendar.enabled then ArkadiaCalendar.start() end
  if not allowed.mob and ArkadiaMob.enabled then ArkadiaMob.stop(true) end
  if not allowed.map and ArkadiaRadar.enabled then ArkadiaRadar.stop(true) end
  if not readyRoom or readyRoom~=currentRoom() or not connected() then return end
  ArkadiaMob.mapOn=C.mob_map
  if allowed.mob and C.mob_enabled and not ArkadiaMob.enabled then ArkadiaMob.start(true) end
  if allowed.map and C.radar_enabled and not ArkadiaRadar.enabled then ArkadiaRadar.start() end
end
local function failedAccess(reason,status)
  cancelCheck()
  accessState=reason
  if status==401 or status==403 or status==404 then
    -- Wait for the user to fix configuration or explicitly retry.
    retryAt=math.huge
    if R then R.reset() end
    ArkadiaRadar.stop(true);ArkadiaMob.stop(true);if ArkadiaCalendar then ArkadiaCalendar.stop() end
  else retryAt=getEpoch()+30 end
  say("Test serwera i tokenu: "..reason)
end
local function checkAccess(manual)
  if C.server=="" or C.token=="" then if manual then missingConfig() end;return end
  if pending then if manual then manualAccess=true;say("Test serwera i tokenu juz trwa.") end;return end
  if not manual and getEpoch()<retryAt then return end
  if manual then retryAt=0 end
  manualAccess=manual==true
  B.startupSerial=(B.startupSerial or 0)+1
  pending=B.url.."?startup="..string.format("%.0f",getEpoch()*1000).."-"..B.startupSerial
  accessState="sprawdzanie"
  if manual then say("Sprawdzam polaczenie i token: "..C.server) end
  local ok,ret,err=pcall(function()
    return postHTTP(yajl.to_string({module="info",command="modules",params={status="active"}}),pending,B.headers(C.token))
  end)
  local reason,status=B.startError(ok,ret,err)
  if reason then failedAccess(reason,status);return end
  timeout=tempTimer(20,function() timeout=nil;failedAccess("Limit czasu odpowiedzi API (20 s). Sprawdz serwer i proxy.") end)
end
local function ensure()
  if not connected() or C.server=="" or C.token=="" then return end
  if allowed then applyPreferences();return end
  checkAccess(false)
end
local function set(nextConfig)
  if not save(nextConfig) then say("Blad zapisu konfiguracji. Sprawdz prawa zapisu profilu Mudleta.");return false end
  -- Stop reporting to the old origin before switching credentials.
  if R then R.reset() end
  ArkadiaRadar.stop(true);ArkadiaMob.stop(true);if ArkadiaCalendar then ArkadiaCalendar.stop() end;cancelCheck();B.clearRequests();retryAt=0;accessState="nie sprawdzono"
  C=nextConfig;apply();return true
end
local function preference(key,value)
  local n=copyConfig();n[key]=value
  if not save(n) then say("Blad zapisu konfiguracji.");return false end
  C=n;return true
end
local oldCommand=B.command
-- Re-loading the package recreates B.command in arkadia_bot.lua, so this is not nested.
local debugHelp="/bot debug on|off|status - diagnostyka wszystkich modulow (zapis w profilu)"
local configHelp = debugHelp.."\nKonfiguracja:\n/bot config server URL\n/bot config token TOKEN\n/bot config status\n/bot config test - sprawdz serwer i token\n/bot config clear\n/bot config help\n/bot info version\n/bot update help"
function B.command(module,command,raw)
  module=(module or "help"):lower()
  command=(command or ""):lower()
  if module=="debug" then
    if (raw or ""):find("%S") then say(debugHelp);return end
    if command=="on" or command=="off" then
      if not preference("debug",command=="on") then return end
      B.debugEnabled=C.debug
    elseif command~="" and command~="status" then say(debugHelp);return end
    say("Debug: "..(C.debug and "ON" or "OFF"))
    return
  end
  local known={help=true,config=true,info=true,update=true,map=true,mob=true,timer=true,calendar=true,lg=true,bp=true}
  if not known[module] then
    local hint=(module=="updat" or module=="udpate") and " Czy chodzilo o /bot update?" or " Uzyj /bot help."
    say("Nieznana komenda: /bot "..B.safeMessage(module).."."..hint)
    return
  end
  if allowed and (module=="timer" or module=="map" or module=="mob" or module=="calendar" or module=="lg" or module=="bp") and not allowed[module] then
    say("Brak dostepu do tej funkcji dla Twojego konta. Sprawdz uprawnienia u administratora lub /bot config test.")
    return
  end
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
      else missingConfig() end
      return
    end
    return B.request("info","help",{module=target})
  end
  if module~="config" then
    if C.server=="" or C.token=="" then
      if module=="info" and command=="version" then say("Mudlet script v"..B.version) else missingConfig() end
      return
    end
    if module=="lg" or module=="bp" then
      if not R then say("Zaktualizuj paczke Mudleta.");return end
      if not allowed then checkAccess(true);say("Sprobuj ponownie po sprawdzeniu dostepu.");return end
      local m=R[module]
      if command=="on" or command=="off" then
        if preference(module.."_enabled",command=="on") then
          m.denied=nil
          applyPreferences()
          R.say(m,"Auto-start "..command:upper())
        end
        return
      end
      return R.command(m,command,raw)
    end
    if module=="calendar" then
      if not ArkadiaCalendar then say("Zaktualizuj paczke Mudleta.");return end
      if not allowed then checkAccess(true);say("Sprobuj ponownie po sprawdzeniu dostepu.");return end
      if command=="system" and (raw or ""):find("%S") then
        local mode=raw:lower():match("^%s*auto%s+(%a+)%s*$")
        if mode=="on" or mode=="off" then
          if not preference("calendar_system_auto",mode=="on") then return end
          ArkadiaCalendar.autoSystem=C.calendar_system_auto
          if C.calendar_system_auto and ArkadiaCalendar.enabled then ArkadiaCalendar.fetch(nil,false,false) end
        elseif mode~="status" then say("Uzyj /kal system lub /kal system auto on|off|status.");return end
        say("Automatyczny pomiar Ciemnosci: "..(C.calendar_system_auto and "ON" or "OFF")..(C.calendar_enabled and "" or " | /kal off"))
        return
      end
      if command=="on" or command=="off" then
        if preference("calendar_enabled",command=="on") then
          if command=="off" then ArkadiaCalendar.stop();say("Synchronizacja kalendarza OFF.")
          else say("Synchronizacja kalendarza ON.");applyPreferences() end
        end
        return
      end
      if command=="zegar" or command=="clock" then
        local arg=(raw or ""):match("^%s*(.-)%s*$"):lower()
        if arg=="" or arg=="status" then
          say("Zegar: "..(C.calendar_clock and "ON" or "OFF").." | Pozycja: "..(C.calendar_clock_x<0 and "auto" or (C.calendar_clock_x..", "..C.calendar_clock_y)).." | /kal zegar on|off|pozycja X Y|reset")
          return
        end
        local n=copyConfig()
        if arg=="on" or arg=="off" then n.calendar_clock=arg=="on"
        elseif arg=="reset" then n.calendar_clock_x=-1;n.calendar_clock_y=-1
        else
          local x,y=arg:match("^pozycja%s+(%d+)%s+(%d+)$")
          x,y=tonumber(x),tonumber(y)
          if not x or not y or x>10000 or y>10000 then say("Uzyj /kal zegar on|off|status|pozycja X Y|reset (0-10000 px).");return end
          n.calendar_clock_x=x;n.calendar_clock_y=y
        end
        if not save(n) then say("Blad zapisu konfiguracji.");return end
        C=n;ArkadiaCalendar.configureClock(C.calendar_clock,C.calendar_clock_x,C.calendar_clock_y)
        say("Zegar: "..(C.calendar_clock and "ON" or "OFF").." | Zapisano ustawienia."..(C.calendar_clock and not C.calendar_enabled and " Wlacz modul: /kal on." or ""))
        return
      end
      return ArkadiaCalendar.command(command,raw)
    end
    if module=="mob" and command=="delay" then
      local arg=(raw or ""):match("^%s*(.-)%s*$")
      if arg~="" then
        local ms=arg:match("^%d+$") and tonumber(arg)
        if not ms or ms>5000 then say("Uzyj /mob delay [0-5000]. Podaj calkowita liczbe milisekund.");return end
        if ms~=C.mob_delay_ms then
          if not preference("mob_delay_ms",ms) then return end
          ArkadiaMob.setDelay(ms)
        end
      end
      say("Potwierdzenie moba: "..C.mob_delay_ms.." ms"..(C.mob_delay_ms==0 and " (wylaczone)" or "")..". /mob delay [0-5000]")
      return
    end
    if (module=="map" or module=="mob") and (command=="on" or command=="off" or command=="status" or (module=="mob" and command=="map")) then
      local field=module=="map" and "radar_enabled" or "mob_enabled"
      local obj=module=="map" and ArkadiaRadar or ArkadiaMob
      if command=="status" then
        say((module=="map" and "Radar" or "Tracker")..(obj.enabled and " wlaczony" or " wylaczony").." | Auto-start: "..(C[field] and "ON" or "OFF"))
        if module=="mob" then say("Podswietlanie mapy: "..(C.mob_map and "ON" or "OFF").." | Potwierdzenie: "..C.mob_delay_ms.." ms | /mob stats") elseif obj.enabled then say("Lokacja: "..tostring(obj.lastRoom or "nieznana")) end
        return
      end
      if command=="map" then
        raw=(raw or ""):match("^%s*(.-)%s*$"):lower()
        if raw~="on" and raw~="off" then
          say("Podswietlanie mapy: "..(C.mob_map and "ON" or "OFF")..". Uzyj /bot mob map on|off|status.");return
        end
        if preference("mob_map",raw=="on") then ArkadiaMob.command("map",raw) end
        return
      end
      if not preference(field,command=="on") then return end
      if command=="off" then obj.stop(true);say("Wylaczono; auto-start OFF.")
      else say("Zapisano auto-start ON.");ensure() end
      return
    end
    return oldCommand(module,command,raw)
  end
  raw=(raw or ""):match("^%s*(.-)%s*$")
  if command=="server" then
    local server=validServer(raw)
    if not server then say("Podaj adres HTTPS, np. https://bot.example.org");return end
    if server==C.server then say("Adres serwera bez zmian.");if not missingConfig() then say("Sprawdz polaczenie: /bot config test.") end;return end
    local n=copyConfig();n.server=server;n.token=""
    if set(n) then say("Zapisano serwer. Ustaw token poleceniem /bot config token TOKEN.") end
  elseif command=="token" then
    if C.server=="" then missingConfig();return end
    if not validToken(raw) then say("Nieprawidlowy token: wymagane 64 male znaki hex.");return end
    local n=copyConfig();n.token=raw
    if set(n) then say("Token zapisany dla wszystkich modulow.");checkAccess(true) end
  elseif command=="clear" then
    local n=copyConfig();n.token=""
    if set(n) then say("Usunieto lokalny token.");missingConfig() end
  elseif command=="status" then
    say("Serwer: "..(C.server~="" and C.server or "nieustawiony").." | Token: "..(C.token~="" and "ustawiony" or "brak").." | Debug: "..(C.debug and "ON" or "OFF").." | Test: "..accessState)
    if C.server=="" or C.token=="" then missingConfig() end
  elseif command=="test" then checkAccess(true)
  else say("Nieznana komenda konfiguracji. Uzyj /bot config help (server, token, status, test, clear).") end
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
local function resetSession() if R then R.reset() end;if ArkadiaCalendar then ArkadiaCalendar.stop() end;readyRoom=nil;cancelCheck();retryAt=0;accessState="nie sprawdzono" end
for _,name in ipairs({"sysConnectionEvent","sysDisconnectionEvent","sysExitEvent"}) do event(name,resetSession) end
event("amapNewLocation",function()
  readyRoom=nil
  if R and R.lg.capture then
    R.lg:cancel_capture()
    R.say(R.lg,"Zmiana lokacji. Przerwano skan.")
  end
end)
event("sysDownloadDone",function(_,path)
  if R and type(path)=="string" and path:match("Database_people%.db$") then R.bp:reloaded(true) end
end)
event("colorPeopleBuild",function()
  if not R then return end
  R.bp:reloaded(false)
  if R.lg.session then R.lg:register_color_tokens() end
end)
event("gmcp.room.info",ensure)
event("gmcp.room.time",ensure)
event("gmcp.objects.nums",function() readyRoom=currentRoom();ensure() end)
event("sysPostHttpDone",function(_,url,body)
  if not pending or url~=pending then return end
  cancelCheck()
  local ok,d=pcall(yajl.to_value,body)
  if not ok or type(d)~="table" or type(d.modules)~="table" then
    local detail=ok and B.applicationError(d)
    if not detail then detail=type(body)=="string" and body:match("^%s*<") and "Otrzymano HTML zamiast JSON. Sprawdz adres API/proxy." or "Nieprawidlowa odpowiedz API (brak listy modulow). Sprawdz wersje backendu." end
    failedAccess(detail);return
  end
  allowed={}
  if R then R.bp.denied,R.lg.denied=nil,nil;R.admin=d.admin==true end
  local names={}
  for _,m in ipairs(d.modules) do
    if type(m)=="string" and not allowed[m] then allowed[m]=true;names[#names+1]=B.safeMessage(m) end
  end
  table.sort(names)
  accessState="OK"
  if type(d.version)=="string" then accessState=accessState.." | Backend: "..B.safeMessage(d.version)
  else accessState=accessState.." | Wersja backendu: /bot info version" end
  if type(d.account)=="string" then accessState=accessState.." | Konto: "..B.safeMessage(d.account) end
  local result="Test serwera i tokenu: "..accessState.." | Dostep: "..(#names>0 and table.concat(names,", ") or "brak przydzielonych modulow")
  if manualAccess or #names==0 then say(result)
  else B.trace("BOT","Dostep OK | moduly: "..table.concat(names,", ")) end
  applyPreferences()
end)
event("sysPostHttpError",function(_,message,url)
  if pending and url==pending then local reason,status=B.httpError(message);failedAccess(reason,status) end
end)
function B.uninstall()
  if R then R.reset() end
  if B.updater then B.updater.stop() end
  cancelCheck();B.clearRequests()
  for _,id in pairs(B.lifecycleHandlers or {}) do pcall(killAnonymousEventHandler,id) end
  B.lifecycleHandlers={}
  if ArkadiaRadar and ArkadiaRadar.uninstall then ArkadiaRadar.uninstall() end
  if ArkadiaMob and ArkadiaMob.uninstall then ArkadiaMob.uninstall() end
  if ArkadiaCalendar then ArkadiaCalendar.stop() end
  for _,field in ipairs({"doneHandler","errorHandler","packageHandler"}) do
    local id=B[field];if id then pcall(killAnonymousEventHandler,id) end
    B[field]=nil
  end
  if B.configAlias then pcall(killAlias,B.configAlias);B.configAlias=nil end
  for _,id in pairs(B.shortAliases or {}) do pcall(killAlias,id) end
  B.shortAliases={}
  B.uninstall=nil
end
-- Disjoint aliases, all dispatch through B.command. No second module handler.
-- Keep old manual aliases disabled in the profile.
B.configAlias=tempAlias("^/bot(?:\\s+(.*))?\\s*$",function()
  local raw=(matches[2] or ""):match("^%s*(.-)%s*$")
  local module,rest=raw:match("^(%S+)%s*(.*)$")
  if not module or module=="help" then B.command("help","","");return end
  local command,args=rest:match("^(%S+)%s*(.*)$")
  B.command(module,command or (module=="debug" and "status" or module=="update" and "now" or module=="calendar" and "list" or "help"),args or "")
end)
B.shortAliases.radar=tempAlias("^/radar(?:\\s+(.*))?$",function()
  local raw=(matches[2] or ""):match("^%s*(.-)%s*$")
  B.command("map",raw=="" and "status" or raw,"")
end)
B.shortAliases.mob=tempAlias("^/mob(?:\\s+(.*))?$",function()
  local raw=(matches[2] or ""):match("^%s*(.-)%s*$")
  local cmd,args=raw:match("^(%S+)%s*(.*)$")
  local commands={on=true,off=true,list=true,sync=true,map=true,reset=true,import=true,help=true,status=true,delay=true,stats=true}
  if cmd and commands[cmd] then B.command("mob",cmd,args)
  else B.command("mob","list",raw) end
end)
B.shortAliases.calendar=tempAlias("^/kal(?:\\s+(.*))?$",function()
  local raw=(matches[2] or ""):match("^%s*(.-)%s*$"):lower()
  if raw=="" or raw=="ishtar" or raw=="imperium" or raw=="all" then B.command("calendar","list",raw)
  else local cmd,args=raw:match("^(%S+)%s*(.*)$");B.command("calendar",cmd,args) end
end)
local function registryAlias(module,regex,commands)
  B.shortAliases[module]=tempAlias(regex,function()
    local raw=(matches[2] or ""):match("^%s*(.-)%s*$")
    local cmd,args=raw:match("^(%S+)%s*(.*)$")
    if cmd and commands[cmd:lower()] then B.command(module,cmd,args)
    else B.command(module,"list",raw) end
  end)
end
registryAlias("lg","^/lg(?:[ _](.*))?$",{on=true,off=true,status=true,help=true,list=true,sync=true,sprawdz=true,
  scan=true,import=true,kolor=true,mithryl=true,lokacje=true,ostatni=true,test=true,usun_lokacje=true})
registryAlias("bp","^/bp(?:\\s+(.*))?$",{on=true,off=true,status=true,help=true,list=true,sync=true,search=true,import=true})
B.packageHandler=registerAnonymousEventHandler("sysUninstallPackage",function(_,name)
  if name=="ArkadiaBot" or name=="ArkadiaBot.mpackage" then B.uninstall() end
end)
say("Arkadia Bot v"..B.version..". /bot help"..(C.debug and " | Debug ON" or ""))
missingConfig()

-- Installing/reloading while already in the game: reuse the current mapper snapshot.
if connected() and gmcp then
  if gmcp.objects and type(gmcp.objects.nums)=="table" then readyRoom=currentRoom();ensure()
  elseif gmcp.room and (gmcp.room.info or gmcp.room.time) then ensure() end
end
