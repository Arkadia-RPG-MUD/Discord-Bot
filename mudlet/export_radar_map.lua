-- Paste into a temporary Script, then run: lua exportArkadiaRadarMap()
-- Exports installed map topology only, no player data or tokens.
function exportArkadiaRadarMap()
  local path=getMudletHomeDir().."/radar-map.json"
  local f=io.open(path..".tmp","w")
  if not f then echo("\n[radar] Nie mozna zapisac pliku.\n");return end
  local ok=pcall(function()
    f:write('{"areas":[');local first=true
    for id,name in pairs(getAreaTableSwap()) do
      id=tonumber(id)
      if id then if not first then f:write(',') end;first=false;f:write(yajl.to_string({id=id,name=tostring(name)})) end
    end
    f:write('],"rooms":[');first=true
    for id,name in pairs(getRooms()) do
      id=tonumber(id)
      if id and id>0 then
        local a=getRoomArea(id);local x,y,z=getRoomCoordinates(id)
        if type(a)=="number" and type(x)=="number" and type(y)=="number" and type(z)=="number" then
          local exits={}
          for _,dest in pairs(getRoomExits(id) or {}) do if tonumber(dest) and tonumber(dest)>0 then exits[#exits+1]=tonumber(dest) end end
          local r={id=id,area=a,x=x,y=y,z=z,name=tostring(name or "")}
          if #exits>0 then r.exits=exits end
          if not first then f:write(',') end;first=false;f:write(yajl.to_string(r))
        end
      end
    end
    f:write(']}')
  end)
  f:close()
  if not ok then os.remove(path..".tmp");echo("\n[radar] Blad eksportu mapy.\n");return end
  if not os.rename(path..".tmp",path) then echo("\n[radar] Nie mozna zastapic pliku. Usun stary plik i sprobuj ponownie.\n");return end
  echo("\n[radar] Eksport gotowy: "..path:gsub("[^\032-\126]","?").."\n")
end
