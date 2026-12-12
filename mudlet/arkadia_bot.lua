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
    ArkadiaBot.request(module,command,{raw=raw or ""})
  elseif command == "check" then
    ArkadiaBot.request(module,command,{name=raw or ""})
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

local function showItem(item)
  echo(string.format("\n[bot] %s | %s | %s | wygasa: %s | ID: %s\n",item.kind,item.name,item.status,item.expires_local or item.expires_at,item.id))
  echo("  Gildia: " .. item.owner .. " | sojusznicy: " .. table.concat(item.allies or {}, ", ") .. " | " .. (item.location or "") .. "\n")
end
local function utf8len(s)
  local _, n = s:gsub("[^\128-\191]", "")
  return n
end
local function pad(s, n) return s .. string.rep(" ", math.max(0, n-utf8len(s))) end
local function showList(items)
  local width = 38
  for _,item in ipairs(items) do width = math.max(width, utf8len(item.name)) end
  local fmt = "%-3s | %s | %10s | %-16s | %s\n"
  echo("\n" .. string.format(fmt, "M/K", pad("PRZEDMIOT", width), "POZOST. h", "WYGASA", "ID"))
  echo(string.rep("-", 3+width+10+16+16+12) .. "\n")
  for _,item in ipairs(items) do
    echo(string.format(fmt, item.kind == "magic" and "M" or "K", pad(item.name, width),
      string.format("%.1f", item.remaining_hours or 0), item.expires_local or item.expires_at, item.id))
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
  else for _,item in ipairs(data) do
    if not item.id then echo("\n[bot] " .. item.kind .. " | " .. item.name .. " | " .. (item.region or "") .. " | " .. (item.description or "") .. "\n") end
  end end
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
