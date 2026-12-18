-- Projection of the central catalog into ArkadiaScripts' existing people table.
-- Never send a complete Mudlet database row to the server.
local B,R=ArkadiaBot,ArkadiaBot.registry
local P=R.bp

local function identity(p)
  local function norm(s)
    return tostring(s or ""):lower():gsub("%s+"," "):match("^%s*(.-)%s*$")
  end
  return norm(p.name).."\0"..norm(p.short)
end
local function database()
  local people=scripts and scripts.people
  if db and people and people.db and people.db.people then return people,people.db.people end
end

function P.valid(row)
  if type(row)=="table" and row.archived==true then return type(row.id)=="number" and row.id>0 end
  if type(row)~="table" or type(row.id)~="number" or row.id<=0 or type(row.name)~="string"
      or type(row.short)~="string" or type(row.title)~="string" or type(row.guild)~="string"
      or row.name=="" or row.short=="" or (row.previous and type(row.previous)~="table") then return false end
  for _,old in ipairs(row.previous or {}) do
    if type(old)~="table" or type(old.name)~="string" or type(old.short)~="string" then return false end
  end
  return true
end
function P:clear()
  self.rows,self.root,self.retry=nil,nil,nil
end

-- ArkadiaScripts builds callbacks with these exact keys and starter()
-- repopulates active rows. Remove only the obsolete callbacks for a change.
local function clearOldTokens(people,name,short)
  if type(people.starter)~="function" then return end
  local function callbacks(token)
    local node=scripts.tokens and scripts.tokens.registered
    for part in token:lower():gmatch("%S+") do node=node and node[part] end
    return node and node.callbacks
  end
  local shortKeys=callbacks(short)
  local nameKeys=callbacks(name)
  local prefix="people"..name
  if shortKeys then shortKeys[prefix]=nil end
  if nameKeys then
    local function remove(color)
      if color then nameKeys[prefix..tostring(color)]=nil end
    end
    remove(people.name_color)
    remove(people.enemy_color)
    remove((people.colored_people or {})[name])
    for _,color in pairs(people.colored_guilds or {}) do remove(color) end
  end
end

-- Fetch once for a full sync. For small deltas, use the indexed short column.
local function localIndex(sheet,items,full)
  local index={}
  local function add(rows)
    assert(type(rows)=="table")
    for _,row in pairs(rows) do
      local k=identity(row)
      index[k]=index[k] or {}
      table.insert(index[k],row)
    end
  end
  if full or #items>25 then
    add(db:fetch(sheet))
  else
    local seen={}
    local function lookup(short)
      if seen[short] then return end
      seen[short]=true
      add(db:fetch(sheet,db:eq(sheet.short,short)))
    end
    for _,p in ipairs(items) do
      if not p.archived then
        lookup(p.short)
        for _,previous in ipairs(p.previous or {}) do lookup(previous.short) end
      end
    end
  end
  return index
end

-- No per-entry calls to scripts.people:add_person or :update_person.
-- Those helpers would stamp the current player's room on every known person.
local function writeOne(sheet,people,row,localRows,owners)
  local guild=0
  if row.guild~="" then
    guild=people.guilds and people.guilds[row.guild]
    if not guild then return false end
  end
  local group=localRows[identity(row)]
  if not group then
    -- Follow previous exact pairs on rename. Never guess based on a name alone.
    for i=#(row.previous or {}),1,-1 do
      local k=identity(row.previous[i])
      if not owners[k] and localRows[k] then group=localRows[k];break end
    end
  end
  if not group then
    local ok=db:add(sheet,{name=row.name,short=row.short,title=row.title,guild=guild,
      updated=getTime(true,"dd/MM/yyyy hh:mm:ss"),room_id=-1})
    if not ok then return false end
    return true,1,0
  end
  local changed=0
  for _,old in ipairs(group) do
    if old.name~=row.name or old.short~=row.short or (old.title or "")~=row.title or tonumber(old.guild or 0)~=guild then
      -- Re-read by ID just before writing. A private note, enemy flag or
      -- last-seen room may have changed while an earlier batch was running.
      local fresh=people:retrieve_person_by_id(assert(tonumber(old._row_id)))
      local target=fresh and fresh[1]
      if not target or identity(target)~=identity(old) then return false end
      local oldName,oldShort=target.name,target.short
      target.name,target.short,target.title,target.guild=row.name,row.short,row.title,guild
      target.updated=getTime(true,"dd/MM/yyyy hh:mm:ss")
      if not db:update(sheet,target) then return false end
      clearOldTokens(people,oldName,oldShort)
      changed=changed+1
    end
  end
  return true,0,changed
end

function P:apply(items,full,finish)
  local nextRows={}
  if not full then for k,v in pairs(self.rows or {}) do nextRows[k]=v end end
  for _,row in ipairs(items) do
    if row.archived then nextRows[row.id]=nil else nextRows[row.id]=row end
  end
  local owners,total={},0
  for _,row in pairs(nextRows) do owners[identity(row)]=row.id;total=total+1 end
  local people,sheet=database()
  -- Some Mudlet builds construct a new sheet proxy on each .people lookup.
  local root=people and people.db
  local function commit(summary)
    self.rows,self.count,self.root=nextRows,total,root
    finish(nil,summary)
  end
  if total==0 then commit();return end
  if not sheet then
    commit(" | Brak scripts.people. Zapis lokalny po zaladowaniu skryptow.")
    return
  end
  local ok,localRows=pcall(localIndex,sheet,items,full)
  if not ok then finish("Nie mozna odczytac scripts.people.");return end
  local added,updated,i=0,0,1
  local function batch()
    local current=database()
    if not current or current.db~=root then finish("Zmiana bazy Arkadii. Ponow /bp sync.");return end
    local writes=0
    local last=math.min(i+199,#items)
    while i<=last and writes<12 do
      local row=items[i]
      i=i+1
      if not row.archived then
        local success,written,a,u=pcall(writeOne,sheet,people,row,localRows,owners)
        if not success or not written then
          finish("Blad zapisu scripts.people dla "..row.name..". Ponow /bp sync.")
          return
        end
        added,updated,writes=added+a,updated+u,writes+a+u
      end
    end
    if i<=#items then R.after(self,0.02,batch);return end
    if added+updated>0 and type(people.starter)=="function" then
      self.root=root
      if not pcall(people.starter,people) then R.say(self,"Baza zapisana. Nie udalo sie odswiezyc kolorowania Arkadii.") end
    end
    commit(" | dodane: "..added.." | poprawione: "..updated)
  end
  batch()
end

function P:reloaded(force)
  local people=database()
  if not self.session or not people or self.retry or not self.revision then return end
  if not force and self.root==people.db then return end
  self.retry=R.after(self,0.3,function()
    self.retry=nil
    R.sync(self,true)
  end)
end

function P:import()
  local people,sheet=database()
  if not sheet then R.say(self,"Brak scripts.people.");return end
  local ok,rows=pcall(db.fetch,db,sheet)
  if not ok or type(rows)~="table" then R.say(self,"Nie mozna odczytac scripts.people.");return end
  local codes={}
  for name,id in pairs(people.guilds or {}) do codes[id]=name end
  codes[9]="BK" -- BK and PE use the same code in ArkadiaScripts.
  local data={}
  for _,row in pairs(rows) do
    data[#data+1]={name=row.name or "",short=row.short or "",title=row.title or "",guild=codes[tonumber(row.guild)] or ""}
  end
  local pos,added,invalid=1,0,0
  self.uploading=true
  local function upload()
    if pos>#data then
      self.uploading=nil
      R.say(self,"Import zakonczony. Dodano: "..added.." | pominieto blednych: "..invalid.." | razem: "..#data)
      self.again=nil
      R.sync(self,true)
      return
    end
    local pack={}
    for i=pos,math.min(pos+199,#data) do pack[#pack+1]=data[i] end
    R.call(self,"import",{data=yajl.to_string(pack)},function(reply,err)
      if not reply or not reply.added or not reply.invalid then
        self.uploading=nil
        R.say(self,"Import przerwany. Zapisano "..added..". "..(err or "Bledna odpowiedz."))
        return
      end
      added,invalid,pos=added+reply.added,invalid+reply.invalid,pos+#pack
      upload()
    end)
  end
  upload()
end

function P:command(cmd,arg)
  if cmd~="list" and cmd~="search" then R.say(self,"Uzyj /bp help.");return end
  if not self.revision then R.say(self,"Oczekiwanie na dane. /bp sync");return end
  local q=B.safeMessage(arg):lower()
  local hits={}
  for _,row in pairs(self.rows or {}) do
    local line=row.name..(row.guild~="" and " ["..row.guild.."]" or "").." | "..row.short
        ..(row.title~="" and " | "..row.title or "")
    if q=="" or B.safeMessage(line):lower():find(q,1,true) then hits[#hits+1]=line end
  end
  table.sort(hits)
  R.say(self,"Wyniki: "..#hits..(#hits>25 and " | Pierwsze 25. Zawez filtr." or ""))
  for i=1,math.min(#hits,25) do echo(B.safeMessage(hits[i]).."\n") end
end
