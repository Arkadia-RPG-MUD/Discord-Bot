-- Create a new Script OUTSIDE the Arkadia package. Paste this file there.
-- Set URL and token locally; do not share the token in exports/screenshots.
ArkadiaBot = ArkadiaBot or {}
ArkadiaBot.url = ArkadiaBot.url or "https://bot.example.org/api/v1/command"
ArkadiaBot.token = ArkadiaBot.token or "CHANGE_ME"

function ArkadiaBot.request(module, command, params)
  if ArkadiaBot.token == "CHANGE_ME" then
    cecho("\n<red>[bot] Ustaw token API w skrypcie.\n")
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
  local parts = {}
  for piece in ((raw or "") .. "|"):gmatch("(.-)|") do
    parts[#parts+1] = piece:match("^%s*(.-)%s*$")
  end
  if module ~= "timer" then cecho("\n<red>[bot] Nieznany moduł.\n"); return end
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
  else cecho("\n<red>[bot] Nieznana komenda.\n") end
end

local function utf8len(s)
  local _, n = s:gsub("[^\128-\191]", "")
  return n
end
local function pad(s, n) return s .. string.rep(" ", math.max(0, n-utf8len(s))) end
local function clean(s) return (tostring(s or ""):gsub("[%c]", " "):gsub("|", "/")) end
local function linkedName(name, id, desc)
  id=tostring(id or "")
  if id:match("^%d+$") and tonumber(id)>0 then
    echoLink(name, function() expandAlias("/idz " .. id) end, desc ~= "" and desc or ("/idz " .. id), false)
  else echo(name) end
end
local function showItem(item)
  echo("\n[bot] " .. item.kind .. " | ")
  linkedName(clean(item.name),item.use_location_id,item.use_description or "")
  echo(" | "..item.status.." | wygasa: "..(item.expires_local or item.expires_at).." | ID: "..item.id.."\n")
  echo("  Gildia: "..item.owner.." | sojusznicy: "..table.concat(item.allies or {}, ", ").." | "..(item.location or "").."\n")
end
local function showList(items)
  local width,sharedWidth,locWidth=38,7,13
  for _,item in ipairs(items) do
    width=math.max(width,utf8len(clean(item.name)))
    sharedWidth=math.max(sharedWidth,utf8len(clean(table.concat(item.allies or {}, ", "))))
    locWidth=math.max(locWidth,utf8len(clean(item.location)))
  end
  local header="M/K | "..pad("PRZEDMIOT",width).." |  POZOST. h | WYGASA           | "..pad("WSPÓLNY",sharedWidth).." | "..pad("LOK. WYJĘCIA",locWidth).." | ID"
  echo("\n"..header.."\n"..string.rep("-",utf8len(header)+14).."\n")
  for _,item in ipairs(items) do
    local name=clean(item.name)
    local shared=clean(table.concat(item.allies or {}, ", "));if shared=="" then shared="-" end
    local loc=clean(item.location);if loc=="" then loc="-" end
    echo((item.kind=="magic" and "M" or "K").."   | ")
    linkedName(name,item.use_location_id,item.use_description or "")
    echo(string.rep(" ",math.max(0,width-utf8len(name)))..string.format(" | %10.1f | %-16s | %s | %s | %s",item.remaining_hours or 0,item.expires_local or item.expires_at,pad(shared,sharedWidth),pad(loc,locWidth),item.id))
    if item.status~="active" then echo(" | "..item.status) end
    echo("\n")
  end
end
local function showCatalog(items)
  local width=38;for _,item in ipairs(items) do width=math.max(width,utf8len(clean(item.name))) end
  echo("\n"..pad("PRZEDMIOT",width).." | ID LOKACJI | REGION | OPIS | PRZEZNACZENIE\n")
  for _,item in ipairs(items) do
    local name=clean(item.name);linkedName(name,item.location_id,item.use_description or "")
    echo(string.rep(" ",math.max(0,width-utf8len(name))).." | "..(item.location_id or "-").." | "..clean(item.region).." | "..clean(item.description).." | "..clean(item.use_description).."\n")
  end
end
function ArkadiaBot.onDone(event, url, response)
  if url ~= ArkadiaBot.url then return end
  local ok, data = pcall(yajl.to_value, response)
  if ok and type(data) == "string" then echo("\n[bot] " .. data .. "\n"); return end
  if not ok or type(data) ~= "table" then echo("\n[bot] Nieprawidłowa odpowiedź API.\n"); return end
  if data.error then echo("\n[bot] Błąd: " .. data.error .. "\n")
  elseif data.id then showItem(data)
  elseif #data == 0 then echo("\n[bot] Brak rekordów.\n")
  elseif data[1].id then showList(data)
  else showCatalog(data) end
end
function ArkadiaBot.onError(event, message, url)
  if url == ArkadiaBot.url or message == ArkadiaBot.url then echo("\n[bot] Błąd HTTP; sprawdź konfigurację i log serwera.\n") end
end
if ArkadiaBot.doneHandler then killAnonymousEventHandler(ArkadiaBot.doneHandler) end
if ArkadiaBot.errorHandler then killAnonymousEventHandler(ArkadiaBot.errorHandler) end
ArkadiaBot.doneHandler=registerAnonymousEventHandler("sysPostHttpDone", "ArkadiaBot.onDone")
ArkadiaBot.errorHandler=registerAnonymousEventHandler("sysPostHttpError", "ArkadiaBot.onError")
-- Alias regex: ^/bot\s+(\w+)\s+(\w+)(?:\s+(.*))?$
-- Alias body: ArkadiaBot.command(matches[2], matches[3], matches[4] or "")
