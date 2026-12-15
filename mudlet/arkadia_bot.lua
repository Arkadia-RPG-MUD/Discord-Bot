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
  end
end
ArkadiaBot = ArkadiaBot or {}
ArkadiaBot.url = ArkadiaBot.url or "https://bot.example.org/api/v1/command"
ArkadiaBot.token = ArkadiaBot.token or "CHANGE_ME"
ArkadiaBot.version = "0.8.3"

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
local function out(s) echo(ascii(s)) end
local function itemColor(kind)
  if kind == "magic" then setFgColor(100, 190, 255) -- blue
  else setFgColor(255, 205, 95) end -- gold
end

function ArkadiaBot.request(module, command, params)
  if ArkadiaBot.token == "CHANGE_ME" then
    cecho("<red>\n[bot] Ustaw token API: /bot config token TOKEN.\n<reset>")
    return
  end
  local data = {module=module, command=command, params=params or {}}
  -- yajl encodes an empty Lua table as an array in some versions: always pass a field.
  if next(data.params) == nil then data.params = {status="active"} end
  postHTTP(yajl.to_string(data), ArkadiaBot.url, {
    ["Content-Type"]="application/json", ["Authorization"]="Bearer " .. ArkadiaBot.token
  })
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
  if module ~= "timer" then cecho("<red>\n[bot] Nieznany modul.\n<reset>"); return end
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
  elseif command == "show" or command == "delete" then
    ArkadiaBot.request(module,command,{id=parts[1]})
  elseif command == "edit" then
    local p={id=parts[1]}
    if parts[2] and parts[2] ~= "" then p.taken_at=parts[2] end
    if parts[3] and parts[3] ~= "" then p.hours=parts[3] end
    if parts[4] ~= nil then p.allies=parts[4] end
    if parts[5] ~= nil then p.location=parts[5] end
    ArkadiaBot.request(module,command,p)
  else cecho("<red>\n[bot] Nieznana komenda.\n<reset>") end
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
local function showItem(item)
  itemColor(item.kind)
  out("\n[bot] " .. item.kind .. " | ")
  linkedName(clean(item.name),item.use_location_id,item.description or item.use_description or "")
  out(" | "..item.status.." | wygasa: "..(item.expires_local or item.expires_at).." | ID: "..item.id.."\n")
  out("  Gildia: "..item.owner.." | sojusznicy: "..table.concat(item.allies or {}, ", ").." | "..(item.location or "").."\n")
  resetFormat()
end
local function showList(items)
  local width,sharedWidth,locWidth=38,7,13
  for _,item in ipairs(items) do
    width=math.max(width,utf8len(clean(item.name)))
    sharedWidth=math.max(sharedWidth,utf8len(clean(table.concat(item.allies or {}, ", "))))
    locWidth=math.max(locWidth,utf8len(clean(item.location)))
  end
  local header="M/K | "..pad("PRZEDMIOT",width).." |  POZOST. h | WYGASA           | "..pad("WSPOLNY",sharedWidth).." | "..pad("LOK. WYJECIA",locWidth).." | ID"
  out("\n"..header.."\n"..string.rep("-",utf8len(header)+14).."\n")
  for _,item in ipairs(items) do
    local name=clean(item.name)
    local shared=clean(table.concat(item.allies or {}, ", "));if shared=="" then shared="-" end
    local loc=clean(item.location);if loc=="" then loc="-" end
    itemColor(item.kind)
    out((item.kind=="magic" and "M" or "K").."   | ")
    linkedName(name,item.use_location_id,item.description or item.use_description or "")
    out(string.rep(" ",math.max(0,width-utf8len(name)))..string.format(" | %10.1f | %-16s | %s | %s | %s",item.remaining_hours or 0,item.expires_local or item.expires_at,pad(shared,sharedWidth),pad(loc,locWidth),item.id))
    if item.status~="active" then out(" | "..item.status) end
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
  if url ~= ArkadiaBot.url then return end
  local ok, data = pcall(yajl.to_value, response)
  if ok and type(data) == "string" then out("\n[bot] " .. data .. "\n"); return end
  if not ok or type(data) ~= "table" then out("\n[bot] Nieprawidlowa odpowiedz API.\n"); return end
  if data.error then out("\n[bot] Blad: " .. data.error .. "\n")
  elseif data.id then showItem(data)
  elseif #data == 0 then out("\n[bot] Brak rekordow.\n")
  elseif data[1].id then showList(data)
  else showCatalog(data) end
end
function ArkadiaBot.onError(event, message, url)
  if url == ArkadiaBot.url or message == ArkadiaBot.url then out("\n[bot] Blad HTTP; sprawdz konfiguracje i log serwera.\n") end
end
if ArkadiaBot.doneHandler then killAnonymousEventHandler(ArkadiaBot.doneHandler) end
if ArkadiaBot.errorHandler then killAnonymousEventHandler(ArkadiaBot.errorHandler) end
ArkadiaBot.doneHandler=registerAnonymousEventHandler("sysPostHttpDone", "ArkadiaBot.onDone")
ArkadiaBot.errorHandler=registerAnonymousEventHandler("sysPostHttpError", "ArkadiaBot.onError")
-- The sole /bot alias is installed by arkadia_config.lua.
