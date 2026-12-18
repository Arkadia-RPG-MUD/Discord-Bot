-- Shared, versioned synchronization for /lg and /bp. The config module
-- starts each independently after the server has returned the account ACL.
local B=ArkadiaBot
local R={lg={key="lg"},bp={key="bp"}}
B.registry=R

function R.say(m,message)
  echo("\n["..m.key:upper().."] "..B.safeMessage(message).."\n")
end

-- Every deferred action belongs to one login and one origin.
function R.after(m,seconds,fn)
  local session=m.session
  if not session then return end
  local id
  id=tempTimer(seconds,function()
    session[id]=nil
    if m.session==session then fn() end
  end)
  session[id]=true
  return id
end

function R.cancel(m,id)
  if id and m.session and m.session[id] then
    m.session[id]=nil
    pcall(killTimer,id)
  end
end

function R.stop(m)
  local session=m.session
  m.session=nil
  for id in pairs(session or {}) do pcall(killTimer,id) end
  if m.clear then m:clear() end
  m.busy,m.again,m.uploading,m.revision,m.count=nil,nil,nil,nil,0
end

function R.reset()
  R.admin=false
  R.stop(R.bp)
  R.stop(R.lg)
  R.bp.denied,R.lg.denied=nil,nil
end

function R.call(m,command,params,callback)
  local session=m.session
  if not session then return end
  B.request(m.key,command,params,function(result,err,status)
    if m.session~=session then return end
    if status==401 or status==403 or status==404 then
      R.stop(m)
      m.denied=true
      R.say(m,"Dostep wstrzymany. Sprawdz /bot config test.")
      return
    end
    callback(result,err)
  end)
end

function R.sync(m,manual)
  if not m.session then return end
  if m.busy or m.uploading then
    if manual then m.again=true;R.say(m,"Synchronizacja w kolejce.") end
    return
  end
  m.busy=true
  local since=manual and 0 or m.revision or 0
  local items,revision={},nil
  local function finish(err,summary)
    m.busy=nil
    if err then
      R.say(m,"Blad synchronizacji: "..err)
    else
      m.revision=revision
      if manual or since==0 or summary then
        R.say(m,"Synchronizacja OK. Wpisy: "..m.count..(summary or ""))
      end
    end
    if m.again then m.again=nil;R.sync(m,true) end
  end
  local function fetch(offset)
    local p={offset=string.format("%.0f",offset),since=string.format("%.0f",since),revision=string.format("%.0f",revision or 0)}
    R.call(m,"state",p,function(data,err)
      if not data then finish(err or "Brak odpowiedzi.");return end
      if type(data.revision)~="number" or data.revision<1 or (revision and revision~=data.revision)
          or type(data.next)~="number" or type(data.items)~="table" then
        finish("Niespojna strona danych. Ponow sync.");return
      end
      revision=data.revision
      if data.unchanged then
        if offset~=0 or since~=revision then finish("Niepoprawna wersja.");return end
        finish();return
      end
      for _,row in ipairs(data.items) do
        if not m.valid(row) then finish("Bledny wpis. Poprzedni stan zachowany.");return end
        items[#items+1]=row
      end
      if data.next==-1 then
        -- Only a complete, single revision is applied to scripts.people or tokens.
        local ok=pcall(m.apply,m,items,since==0,finish)
        if not ok and m.busy then finish("Nie udalo sie zastosowac danych. Sprawdz skrypty Arkadii i ponow sync.") end
      elseif data.next>offset and data.next==#items then
        fetch(data.next)
      else finish("Niepoprawna numeracja stron.") end
    end)
  end
  fetch(0)
end

function R.enable(m,wanted)
  if not wanted then
    if m.session then R.stop(m) end
    return
  end
  if m.session or m.denied then return end
  m.session={}
  m.count=0
  if m.init then m:init() end
  local function poll()
    if not m.session then return end
    R.after(m,60,poll)
    R.sync(m,false)
  end
  poll()
end

function R.command(m,cmd,arg)
  if cmd=="status" then
    R.say(m,(m.session and "ON" or "OFF").." | wersja: "..(m.revision or "-").." | wpisy: "..(m.count or 0)
      ..((m.busy or m.uploading) and " | trwa synchronizacja" or ""))
    return
  end
  if not m.session then R.say(m,"Modul wylaczony. /"..m.key.." on");return end
  if cmd=="sync" then R.sync(m,true);return end
  if cmd=="import" then
    if not R.admin then R.say(m,"Import wymaga konta administratora.");return end
    if m.busy or m.uploading or not m.revision then R.say(m,"Zaczekaj na zakonczenie synchronizacji.");return end
    m:import()
    return
  end
  m:command(cmd,arg or "")
end
