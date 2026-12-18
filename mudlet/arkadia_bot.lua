-- Timer module of the unified ArkadiaBot package. Do not install separately.
-- Clean up the previous package instance before creating any new handlers.
if ArkadiaBot then
  if type(ArkadiaBot.uninstall) == "function" then
    ArkadiaBot.uninstall()
  else
    -- Upgrade from v0.8.1/v0.8.2 (which did not expose a common uninstall).
    if ArkadiaBot.configAlias then pcall(killAlias, ArkadiaBot.configAlias) end
    for _,field in ipairs({"doneHandler", "errorHandler", "packageHandler"}) do
      local id = ArkadiaBot[field]
      if id then pcall(killAnonymousEventHandler, id) end
      ArkadiaBot[field] = nil
    end
    ArkadiaBot.configAlias = nil
    for _,id in pairs(ArkadiaBot.shortAliases or {}) do pcall(killAlias,id) end
    ArkadiaBot.shortAliases = {}
  end
end
ArkadiaBot = ArkadiaBot or {}
ArkadiaBot.url = ArkadiaBot.url or "https://bot.example.org/api/v1/command"
ArkadiaBot.token = ArkadiaBot.token or "CHANGE_ME"
ArkadiaBot.version = "0.11.0"

-- Convert all displayed text, including API data, to printable ASCII.
local asciiMap = {
  ["\196\133"] = "a",
  ["\196\135"] = "c",
  ["\196\153"] = "e",
  ["\197\130"] = "l",
  ["\197\132"] = "n",
  ["\195\179"] = "o",
  ["\197\155"] = "s",
  ["\197\186"] = "z",
  ["\197\188"] = "z",
  ["\196\132"] = "A",
  ["\196\134"] = "C",
  ["\196\152"] = "E",
  ["\197\129"] = "L",
  ["\197\131"] = "N",
  ["\195\147"] = "O",
  ["\197\154"] = "S",
  ["\197\185"] = "Z",
  ["\197\187"] = "Z",
  ["\226\128\147"] = "-",
  ["\226\128\148"] = "-",
  ["\226\128\166"] = "...",
  ["\226\128\153"] = "'",
  ["\226\128\152"] = "'",
  ["\226\128\156"] = "\"",
  ["\226\128\157"] = "\"",
  ["\194\160"] = " ",
}
local function ascii(s)
  s = tostring(s or "")
  s = s:gsub("[\194-\244][\128-\191]*", function(c) return asciiMap[c] or "?" end)
  return (s:gsub("[^\032-\126\n\t]", "?"))
end
ArkadiaBot.ascii=ascii
local function out(s) echo(ascii(s)) end
local function itemColor(kind)
  if kind == "magic" then setFgColor(100, 190, 255) -- blue
  else setFgColor(255, 205, 95) end -- gold
end

-- Mudlet exposes the error message and URL, not the HTTP error body. Keep
-- transport details visible, but never echo API credentials or control codes.
function ArkadiaBot.safeMessage(value)
  local s=ascii(value):gsub("[%c]"," ")
  s=s:gsub("[Bb][Ee][Aa][Rr][Ee][Rr]%s+[^%s]+","Bearer [UKRYTO]")
  s=s:gsub("[a-fA-F0-9]+",function(v) return #v>=64 and "[UKRYTO]" or v end)
  local token=ArkadiaBot.token
  if type(token)=="string" and token~="" and token~="CHANGE_ME" then
    local escaped=token:gsub("([^%w])","%%%1")
    s=s:gsub(escaped,"[UKRYTO]")
  end
  if #s>400 then s=s:sub(1,400).."..." end
  return s
end

-- Only pass operational metadata here. Never log bodies, URLs or headers.
ArkadiaBot.debugEnabled=false
function ArkadiaBot.trace(scope,message)
  if not ArkadiaBot.debugEnabled then return end
  echo("\n[DEBUG]["..ArkadiaBot.safeMessage(scope).."] "..ArkadiaBot.safeMessage(message).."\n")
end

function ArkadiaBot.headers(token)
  return {["Content-Type"]="application/json",Authorization="Bearer "..token,["X-Arkadia-Errors"]="json-v1"}
end

local reasons={
  [400]="Nieprawidlowe zadanie. Sprawdz skladnie i parametry.",
  [401]="Token odrzucony. Wygeneruj lub skopiuj poprawny token z konta WWW i ustaw /bot config token TOKEN.",
  [403]="Brak uprawnien. Sprawdz dostep do modulu lub konfiguracje proxy.",
  [404]="Funkcja niedostepna dla konta lub nie znaleziono endpointu. Sprawdz URL, wersje backendu i /bot config test.",
  [405]="Nieprawidlowa metoda HTTP. Sprawdz adres API oraz wersje backendu.",
  [409]="Konflikt danych. Odswiez stan i sprobuj ponownie.",
  [429]="Za duzo zadan. Odczekaj przed ponowna proba.",
  [500]="Blad wewnetrzny backendu. Sprawdz log uslugi.",
  [502]="Proxy nie moze polaczyc sie z backendem (Bad Gateway).",
  [503]="Serwis niedostepny lub chwilowo wylaczony.",
  [504]="Proxy nie otrzymalo odpowiedzi backendu w czasie."
}
function ArkadiaBot.httpError(message)
  local safe=ArkadiaBot.safeMessage(message)
  local low=safe:lower()
  local status=tonumber(low:match("status code:?%s*(%d%d%d)") or low:match("http[%s/:%.%d]*%s+(%d%d%d)") or low:match("status:?%s*(%d%d%d)"))
  if not status then
    -- Qt often provides the HTTP reason phrase rather than a numeric code.
    local phrases={{"unauthorized",401},{"authentication required",401},{"requires authentication",401},{"forbidden",403},{"not found",404},{"bad request",400},{"method not allowed",405},{"conflict",409},{"too many requests",429},{"internal server error",500},{"bad gateway",502},{"service unavailable",503},{"gateway timeout",504}}
    if not low:find("host",1,true) or low:find("server replied",1,true) then
      for _,pair in ipairs(phrases) do if low:find(pair[1],1,true) then status=pair[2];break end end
    end
  end
  local reason
  if status and status>=400 and status<=599 then
    reason="HTTP "..status..": "..(reasons[status] or (status>=500 and "Blad serwera." or "Zadanie odrzucone."))
  else
    status=nil
    if low:find("host not found",1,true) or low:find("could not resolve",1,true) or low:find("dns",1,true) then reason="DNS: nie mozna znalezc adresu serwera."
    elseif low:find("certificate",1,true) or low:find("ssl",1,true) or low:find("tls",1,true) then reason="TLS: blad certyfikatu lub szyfrowania HTTPS."
    elseif low:find("refused",1,true) then reason="Polaczenie odrzucone. Sprawdz serwis, port i proxy."
    elseif low:find("timed out",1,true) or low:find("timeout",1,true) then reason="Timeout polaczenia z serwerem."
    elseif low:find("network",1,true) or low:find("connection",1,true) then reason="Blad polaczenia sieciowego."
    else reason="Blad HTTP/transportu (brak kodu odpowiedzi)." end
  end
  if safe~="" then reason=reason.." | "..safe end
  return reason,status
end
function ArkadiaBot.applicationError(data)
  if type(data)~="table" or type(data.error)~="string" then return nil end
  local code=type(data.code)=="string" and " ["..ArkadiaBot.safeMessage(data.code).."]" or ""
  return ArkadiaBot.safeMessage(data.error)..code
end
function ArkadiaBot.startError(ok,result,err)
  if not ok then return ArkadiaBot.httpError(result) end
  if result==false or (result==nil and err~=nil) then return ArkadiaBot.httpError(err or "Mudlet odrzucil zadanie.") end
end

-- Correlate requests by a unique URL; expired/configuration-old replies are
-- ignored, so concurrent commands can report the correct operation.
ArkadiaBot.pendingRequests={}
ArkadiaBot.actionSession={}
function ArkadiaBot.clearRequests()
  ArkadiaBot.actionSession={}
  for _,p in pairs(ArkadiaBot.pendingRequests) do if p.timer then pcall(killTimer,p.timer) end end
  ArkadiaBot.pendingRequests={}
end
local function takeRequest(url)
  local p=ArkadiaBot.pendingRequests[url]
  if not p then return nil end
  ArkadiaBot.pendingRequests[url]=nil
  if p.timer then pcall(killTimer,p.timer) end
  return p
end
local function operation(p) return p.module.." "..p.command end
local function traceRequest(p,result)
  if not ArkadiaBot.debugEnabled then return end
  local ms=math.max(0,math.floor(1000*(getEpoch()-p.started)+0.5))
  ArkadiaBot.trace("API","#"..p.serial.." "..operation(p).." | "..result.." | "..ms.." ms")
end
function ArkadiaBot.request(module, command, params, callback)
  if ArkadiaBot.url=="" or ArkadiaBot.token=="CHANGE_ME" or ArkadiaBot.token=="" then
    out("\n[bot] Ustaw serwer i token API: /bot config help.\n")
    return
  end
  local data = {module=module, command=command, params=params or {}}
  if next(data.params) == nil then data.params = {status="active"} end
  ArkadiaBot.requestSerial=(ArkadiaBot.requestSerial or 0)+1
  local url=ArkadiaBot.url.."?request="..string.format("%.0f",getEpoch()*1000).."-"..ArkadiaBot.requestSerial
  local p={module=module,command=command,callback=callback,started=getEpoch(),serial=ArkadiaBot.requestSerial}
  ArkadiaBot.pendingRequests[url]=p
  local headers=ArkadiaBot.headers(ArkadiaBot.token)
  if (module=="lg" or module=="bp") and (command=="scan" or command=="import") then
    headers["X-Arkadia-Batch"]=module
  end
  local ok,ret,err=pcall(function() return postHTTP(yajl.to_string(data), url, headers) end)
  local failure=ArkadiaBot.startError(ok,ret,err)
  if failure then takeRequest(url);traceRequest(p,"blad wysylania");if callback then callback(nil,failure);return end;out("\n[bot] "..operation(p)..": "..failure.."\n");return end
  p.timer=tempTimer(25,function()
    if ArkadiaBot.pendingRequests[url]==p then
      ArkadiaBot.pendingRequests[url]=nil
      traceRequest(p,"timeout")
      if callback then callback(nil,"Limit czasu odpowiedzi API (25 s).");return end
      out("\n[bot] "..operation(p)..": Limit czasu odpowiedzi API (25 s). Operacja mogla zostac wykonana; przed ponowieniem sprawdz stan.\n")
    end
  end)
  return url
end

function ArkadiaBot.add(kind, name, taken_at, hours, allies, location)
  ArkadiaBot.request("timer", "add", {kind=kind,name=name,taken_at=taken_at or "",
    hours=tostring(hours or ""),allies=allies or "",location=location or ""})
end

function ArkadiaBot.command(module, command, raw)
  if module == "info" and command == "version" then
    out("\n[bot] Mudlet script v" .. ArkadiaBot.version .. "\n")
    ArkadiaBot.request("info", "version", {})
    return
  end
  if module == "mob" then
    if ArkadiaMob then ArkadiaMob.command(command,raw or "") else echo("\n[bot] Nieznana komenda.\n") end
    return
  end
  if module == "map" then
    if not ArkadiaRadar then echo("\n[radar] Zainstaluj arkadia_radar.lua.\n"); return end
    if command == "on" then ArkadiaRadar.start()
    elseif command == "off" then ArkadiaRadar.stop()
    elseif command == "status" then ArkadiaRadar.status()
    else echo("\n[radar] Komendy: on, off, status.\n") end
    return
  end
  local parts = {}
  for piece in ((raw or "") .. "|"):gmatch("(.-)|") do
    parts[#parts+1] = piece:match("^%s*(.-)%s*$")
  end
  if module ~= "timer" then cecho("<red>\n[bot] Nieznany modul. Uzyj /bot help.\n<reset>"); return end
  if command == "add" then
    ArkadiaBot.request(module,command,{raw=parts[1] or "",location=parts[2] or ""})
  elseif command == "check" then
    ArkadiaBot.request(module,command,{name=raw or ""})
  elseif command == "keys" then
    ArkadiaBot.request(module,command,{})
  elseif command == "archive" then
    ArkadiaBot.request(module,"list",{status="archive"})
  elseif command == "list" then
    local kind = parts[1] or ""
    if kind == "active" or kind == "all" then kind = parts[2] or "" end
    ArkadiaBot.request(module,command,{kind=kind})
  elseif command == "done" then
    local id=(raw or ""):match("^%s*(%x+)%s*$")
    if not id or #id~=16 then out("\n[bot] Uzyj /bot timer done ID lub kliknij [Zrobiony] na liscie.\n");return end
    ArkadiaBot.request(module,"done",{id=id:lower()})
  elseif command == "show" or command == "delete" then
    ArkadiaBot.request(module,command,{id=parts[1]})
  elseif command == "edit" then
    local p={id=parts[1]}
    if parts[2] and parts[2] ~= "" then p.taken_at=parts[2] end
    if parts[3] and parts[3] ~= "" then p.hours=parts[3] end
    if parts[4] ~= nil then p.allies=parts[4] end
    if parts[5] ~= nil then p.location=parts[5] end
    ArkadiaBot.request(module,command,p)
  else cecho("<red>\n[bot] Nieznana komenda timer. Uzyj /bot timer help.\n<reset>") end
end

local function utf8len(s)
  local _, n = s:gsub("[^\128-\191]", "")
  return n
end
local function pad(s, n) return s .. string.rep(" ", math.max(0, n-utf8len(s))) end
local function clean(s) return (ascii(s):gsub("[%c]", " "):gsub("|", "/")) end
local function linkedName(name, id, desc)
  id=tostring(id or "")
  if id:match("^%d+$") and tonumber(id)>0 then
    echoLink(ascii(name), function() expandAlias("/idz " .. id) end, ascii(desc ~= "" and desc or ("/idz " .. id)), true)
  else out(name) end
end
local function doneLink(item)
  local revision=tonumber(item.version)
  if item.kind~="key" or item.status~="active" or not revision then return end
  local id,version,name=item.id,string.format("%.0f",revision),clean(item.name)
  local session=ArkadiaBot.actionSession
  local function valid()
    if ArkadiaBot and session==ArkadiaBot.actionSession then return true end
    out("\n[bot] Zmieniono konfiguracje. Odswiez /bot timer list.\n")
  end
  out(" ")
  echoLink("[Zrobiony]",function()
    if not valid() then return end
    out("\n[bot] "..name.." ("..id..") - przeniesc do archiwum? ")
    echoLink("[Potwierdz]",function()
      if valid() then ArkadiaBot.request("timer","done",{id=id,version=version}) end
    end,"Oznacz jako Zrobiony",true)
    out("\n")
  end,"Oznacz klucz jako zrobiony (wymaga potwierdzenia)",true)
end
local function showItem(item)
  itemColor(item.kind)
  out("\n[bot] " .. item.kind .. " | ")
  linkedName(clean(item.name),item.use_location_id,item.description or item.use_description or "")
  out(" | "..item.status.." | wygasa: "..(item.expires_local or item.expires_at).." | ID: "..item.id)
  doneLink(item)
  out("\n  Gildia: "..item.owner.." | sojusznicy: "..table.concat(item.allies or {}, ", ").." | "..(item.location or "").."\n")
  resetFormat()
end
local function showList(items)
  local width,sharedWidth=#"PRZEDMIOT",#"WSPOLNY"
  for _,item in ipairs(items) do
    width=math.max(width,#clean(item.name))
    sharedWidth=math.max(sharedWidth,#clean(table.concat(item.allies or {}, ", ")))
  end
  local header=pad("PRZEDMIOT",width).." | POZOST. h | WYGASA           | "..pad("WSPOLNY",sharedWidth)
  out("\n"..header.."\n"..string.rep("-",#header).."\n")
  for _,item in ipairs(items) do
    local name=clean(item.name)
    local shared=clean(table.concat(item.allies or {}, ", "));if shared=="" then shared="-" end
    itemColor(item.kind)
    linkedName(name,item.use_location_id,item.description or item.use_description or "")
    out(string.rep(" ",math.max(0,width-#name))..string.format(" | %9.1f | %-16s | %s",item.remaining_hours or 0,item.expires_local or item.expires_at,pad(shared,sharedWidth)))
    if item.status=="done" then out(" | Zrobiony")
    elseif item.status~="active" then out(" | "..item.status)
    else doneLink(item) end
    out("\n")
    resetFormat()
  end
end
local function showCatalog(items)
  local width=38;for _,item in ipairs(items) do width=math.max(width,utf8len(clean(item.name))) end
  out("\n"..pad("PRZEDMIOT",width).." | ID LOKACJI | REGION | OPIS\n")
  for _,item in ipairs(items) do
    itemColor(item.kind)
    local name=clean(item.name);linkedName(name,item.location_id,item.description or item.use_description or "")
    out(string.rep(" ",math.max(0,width-utf8len(name))).." | "..(item.location_id or "-").." | "..clean(item.region).." | "..clean(item.description or item.use_description).."\n")
    resetFormat()
  end
end
function ArkadiaBot.onDone(event, url, response)
  local p=takeRequest(url);if not p then return end
  local ok, data = pcall(yajl.to_value, response)
  traceRequest(p,not ok and "blad JSON" or (type(data)=="table" and ArkadiaBot.applicationError(data) and "blad API" or "odpowiedz"))
  if p.callback then
    if not ok or type(data)~="table" then p.callback(nil,"Nieprawidlowa odpowiedz API (JSON).");return end
    local failure=ArkadiaBot.applicationError(data)
    if failure then p.callback(nil,failure);return end
    p.callback(data,nil);return
  end
  if ok and type(data) == "string" then out("\n[bot] " .. data .. "\n"); return end
  if not ok or type(data) ~= "table" then
    local hint=type(response)=="string" and response:match("^%s*<") and "Otrzymano HTML zamiast JSON. Sprawdz adres API i proxy." or "Brak poprawnego JSON (lub odpowiedz za duza dla Mudleta)."
    out("\n[bot] "..operation(p)..": "..hint.."\n");return
  end
  local failure=ArkadiaBot.applicationError(data)
  if failure then out("\n[bot] "..operation(p)..": "..failure.."\n");return end
  local rendered=pcall(function()
    if data.id then showItem(data)
    elseif #data == 0 then
      if next(data)~=nil then out("\n[bot] "..operation(p)..": Nieoczekiwana struktura odpowiedzi API.\n")
      else out("\n[bot] Brak rekordow.\n") end
    elseif type(data[1])~="table" then out("\n[bot] "..operation(p)..": Nieoczekiwany format listy.\n")
    elseif data[1].id then showList(data)
    else showCatalog(data) end
  end)
  if not rendered then resetFormat();out("\n[bot] "..operation(p)..": Niekompletna odpowiedz API; sprawdz wersje backendu i skryptow.\n") end
end
function ArkadiaBot.onError(event, message, url)
  local p=takeRequest(url);if not p then return end
  traceRequest(p,"blad HTTP")
  if p.callback then local detail,status=ArkadiaBot.httpError(message);p.callback(nil,detail,status);return end
  out("\n[bot] "..operation(p)..": "..ArkadiaBot.httpError(message).."\n")
end
if ArkadiaBot.doneHandler then killAnonymousEventHandler(ArkadiaBot.doneHandler) end
if ArkadiaBot.errorHandler then killAnonymousEventHandler(ArkadiaBot.errorHandler) end
ArkadiaBot.doneHandler=registerAnonymousEventHandler("sysPostHttpDone", "ArkadiaBot.onDone")
ArkadiaBot.errorHandler=registerAnonymousEventHandler("sysPostHttpError", "ArkadiaBot.onError")
-- The sole /bot alias is installed by arkadia_config.lua.
