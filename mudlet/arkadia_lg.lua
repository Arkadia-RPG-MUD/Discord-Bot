-- Integrated version of the supplied listy_goncze_v1 parser.
-- Only the settings and an optional one-time import use the old local files.
local B,R=ArkadiaBot,ArkadiaBot.registry
local L=R.lg
L.config={
    settings_file=getMudletHomeDir().."/listy_goncze_settings.lua",
    capture_start_timeout=5, capture_idle_seconds=1.8,
    reward_lookahead=9,description_words=3,token_prefix="arkadiabot_lg::",
    copper_per_silver=12,silver_per_gold=20
}
L.registered_tokens={}
L.db={posters={}}

L.palette = {
    { key = "fioletowy",    mudlet = "orchid",         label = "Fioletowy / orchid" },
    { key = "pomaranczowy", mudlet = "dark_orange",    label = "Pomaranczowy" },
    { key = "zolty",        mudlet = "yellow",         label = "Zolty" },
    { key = "zloty",        mudlet = "gold",           label = "Zloty" },
    { key = "zielony",      mudlet = "green",          label = "Zielony" },
    { key = "turkusowy",    mudlet = "cyan",           label = "Turkusowy" },
    { key = "niebieski",    mudlet = "LightSkyBlue",   label = "Niebieski" },
    { key = "rozowy",       mudlet = "magenta",        label = "Rozowy" },
    { key = "bialy",        mudlet = "white",          label = "Bialy" },
    { key = "szary",        mudlet = "grey",           label = "Szary" },
}

local function trim(s)
    if s == nil then return "" end
    return tostring(s):match("^%s*(.-)%s*$")
end

local function lower(s)
    return string.lower(tostring(s or ""))
end

local function starts_upper_ascii(s)
    local c = tostring(s or ""):sub(1, 1)
    return c:match("%u") ~= nil
end

local function normalize_spaces(s)
    s = tostring(s or ""):gsub("%s+", " ")
    return trim(s)
end

local function cecho(message)
    _G.cecho(B.ascii(message))
end

function L:msg(text, color)
    cecho(string.format("\n<%s>[LG]<reset> %s\n", color or "orchid", tostring(text)))
end

function L:get_color()
    local key = lower(self.settings.color_key or "fioletowy")
    for _, row in ipairs(self.palette) do
        if row.key == key or lower(row.mudlet) == key then
            return row
        end
    end
    return self.palette[1]
end

function L:get_color_by_arg(arg)
    arg = lower(trim(arg))
    for _, row in ipairs(self.palette) do
        if row.key == arg or lower(row.mudlet) == arg then
            return row
        end
    end
    return nil
end

function L:current_location()
    local room_id = nil
    local internal_id = nil
    local area = nil
    local room_name = nil

    if amap and amap.curr then
        room_id = tonumber(amap.curr.id)
        internal_id = amap.curr.internal_id and tostring(amap.curr.internal_id) or nil
        area = amap.curr.area and tostring(amap.curr.area) or nil
    end

    if room_id then
        if not internal_id or internal_id == "" then
            local v = getRoomUserData and getRoomUserData(room_id, "internal_id")
            if v and tostring(v) ~= "" then internal_id = tostring(v) end
        end

        if not area or area == "" or tonumber(area) then
            local ok_area, area_id = pcall(getRoomArea, room_id)
            if ok_area and area_id then
                local ok_name, n = pcall(getRoomAreaName, area_id)
                if ok_name and n then area = tostring(n) end
            end
        end

        if type(getRoomName) == "function" then
            local ok_name, n = pcall(getRoomName, room_id)
            if ok_name and n and tostring(n) ~= "" then
                room_name = tostring(n)
            end
        end
    end

    return {
        room_id = room_id,
        internal_id = internal_id,
        area = area or "?",
        room_name = room_name or "",
    }
end

function L:source_key(source)
    -- Komenda listu jest stala, wiec tozsamosc snapshotu = sama lokalizacja.
    return tostring(
        source.internal_id
        or (source.room_id and ("room:" .. tostring(source.room_id)))
        or "unknown"
    )
end

function L:load_settings()
    local defaults = {
        color_key = "fioletowy",
        mithril_value_gold = nil,
    }

    local f = io.open(self.config.settings_file, "r")
    if not f then
        self.settings = defaults
        return
    end
    f:close()

    local loaded = {}
    local ok = pcall(table.load, self.config.settings_file, loaded)
    if not ok or type(loaded) ~= "table" then
        self.settings = defaults
        return
    end

    self.settings = {
        color_key = tostring(loaded.color_key or defaults.color_key),
        mithril_value_gold = tonumber(loaded.mithril_value_gold),
    }

    if not self:get_color_by_arg(self.settings.color_key) then
        self.settings.color_key = defaults.color_key
    end
end

function L:save_settings()
    local ok, err = pcall(table.save, self.config.settings_file, self.settings)
    if not ok then
        self:msg("Nie moge zapisac ustawien: " .. tostring(err), "red")
        return false
    end
    return true
end

-- ============================================================================
-- BAZA POSTACI - MATCH OPISU DO IMIENIA
-- ============================================================================

function L:resolve_people_db(description)
    local result = {
        names = {},
        guilds = {},
    }

    if not scripts or not scripts.people or not scripts.people.db
        or not scripts.people.db.people or not db
    then
        return result
    end

    local ok, rows = pcall(function()
        return db:fetch(
            scripts.people.db.people,
            db:eq(scripts.people.db.people.short, lower(description))
        )
    end)

    if not ok or type(rows) ~= "table" then return result end

    local seen_names, seen_guilds = {}, {}

    for _, row in pairs(rows) do
        local name = trim(row.name)
        if name ~= "" and not seen_names[name] then
            seen_names[name] = true
            result.names[#result.names + 1] = name
        end

        if row.guild and scripts.people.get_guild_name then
            local ok_g, guild = pcall(function()
                return scripts.people:get_guild_name(row.guild)
            end)
            guild = ok_g and trim(guild) or ""
            if guild ~= "" and not seen_guilds[guild] then
                seen_guilds[guild] = true
                result.guilds[#result.guilds + 1] = guild
            end
        end
    end

    table.sort(result.names)
    table.sort(result.guilds)
    return result
end

function L:parse_parenthetical_hint(segment)
    local inside = tostring(segment or ""):match("%((.-)%)")
    if not inside then return nil, nil end

    inside = normalize_spaces(inside)
    inside = inside:gsub("^[Tt]o%s+[Cc]hyba%s+", "")
    inside = trim(inside)
    if inside == "" then return nil, nil end

    local words = {}
    for w in inside:gmatch("%S+") do words[#words + 1] = w end

    local guild_hint = nil
    if #words >= 2 and words[#words]:match("^[A-Z][A-Z0-9]+$") then
        guild_hint = words[#words]
        table.remove(words, #words)
    end

    local name_hint = table.concat(words, " ")
    if name_hint == "" then name_hint = nil end
    return name_hint, guild_hint
end

-- ============================================================================
-- PARSER KWOT
-- ============================================================================

L.number_words = {
    zero = 0,

    jeden = 1, jedna = 1, jedno = 1, jednego = 1, jednej = 1,
    dwa = 2, dwie = 2, dwoch = 2,
    trzy = 3, trzech = 3,
    cztery = 4, czterech = 4,
    piec = 5, pieciu = 5,
    szesc = 6, szesciu = 6,
    siedem = 7, siedmiu = 7,
    osiem = 8, osmiu = 8,
    dziewiec = 9, dziewieciu = 9,
    dziesiec = 10, dziesieciu = 10,
    jedenascie = 11, jedenastu = 11,
    dwanascie = 12, dwunastu = 12,
    trzynascie = 13, trzynastu = 13,
    czternascie = 14, czternastu = 14,
    pietnascie = 15, pietnastu = 15,
    szesnascie = 16, szesnastu = 16,
    siedemnascie = 17, siedemnastu = 17,
    osiemnascie = 18, osiemnastu = 18,
    dziewietnascie = 19, dziewietnastu = 19,

    dwadziescia = 20, dwudziestu = 20,
    trzydziesci = 30, trzydziestu = 30,
    czterdziesci = 40, czterdziestu = 40,
    piecdziesiat = 50, piecdziesieciu = 50,
    szescdziesiat = 60, szescdziesieciu = 60,
    siedemdziesiat = 70, siedemdziesieciu = 70,
    osiemdziesiat = 80, osiemdziesieciu = 80,
    dziewiecdziesiat = 90, dziewiecdziesieciu = 90,

    sto = 100, stu = 100,
}

function L:number_from_tokens_before(tokens, currency_index)
    local total = 0
    local found = false

    for i = currency_index - 1, math.max(1, currency_index - 4), -1 do
        local token = lower(tokens[i] or "")
        token = token:gsub("[^%w]", "")

        local digit = tonumber(token)
        local word_value = self.number_words[token]

        if digit ~= nil then
            total = total + digit
            found = true
            break
        elseif word_value ~= nil then
            total = total + word_value
            found = true
        else
            break
        end
    end

    return found and total or nil
end

function L:parse_reward(amount_text)
    local normalized = lower(amount_text)
    normalized = normalized:gsub("[,%.;:]", " ")
    normalized = normalize_spaces(normalized)

    local tokens = {}
    for token in normalized:gmatch("%S+") do tokens[#tokens + 1] = token end

    local mithril, gold, silver, copper = nil, nil, nil, nil

    for i, token in ipairs(tokens) do
        local t = token:gsub("[^%w]", "")

        -- Obslugujemy "mithryl..." oraz awaryjnie pisownie "mithril...".
        if t:match("^mithryl") or t:match("^mithril") then
            mithril = self:number_from_tokens_before(tokens, i)
        elseif t:match("^zlot") then
            gold = self:number_from_tokens_before(tokens, i)
        elseif t:match("^srebr") then
            silver = self:number_from_tokens_before(tokens, i)
        elseif t:match("^miedz") then
            copper = self:number_from_tokens_before(tokens, i)
        end
    end

    local parts = {}
    if mithril ~= nil then parts[#parts + 1] = tostring(mithril) .. " mith" end
    if gold ~= nil then parts[#parts + 1] = tostring(gold) .. " zl" end
    if silver ~= nil then parts[#parts + 1] = tostring(silver) .. " sr" end
    if copper ~= nil then parts[#parts + 1] = tostring(copper) .. " mdz" end

    return {
        mithril = mithril,
        gold = gold,
        silver = silver,
        copper = copper,
        display = #parts > 0 and table.concat(parts, " ") or normalize_spaces(amount_text),
        raw = normalize_spaces(amount_text),
    }
end

-- ============================================================================
-- PARSER LISTU - NIEZALEZNY OD RAMKI ASCII
-- ============================================================================

function L:clean_semantic_segment(segment)
    segment = tostring(segment or "")

    if type(ansi2string) == "function" then
        local ok, plain = pcall(ansi2string, segment)
        if ok and plain then segment = plain end
    end

    segment = trim(segment)

    -- Usuwamy pozostalosci ramek/separatorow tylko na brzegach.
    segment = segment:gsub("^[%s%*_=/%\\%-]+", "")
    segment = segment:gsub("[%s%*_=/%\\%-]+$", "")
    segment = trim(segment)

    if segment == "" then return nil end
    if segment:match("^%[linia%s+%d+/%d+") then return nil end

    return segment
end

function L:semantic_lines(raw_lines)
    local out = {}

    for _, raw in ipairs(raw_lines or {}) do
        local had_pipe = tostring(raw):find("|", 1, true) ~= nil

        if had_pipe then
            for segment in (tostring(raw) .. "|"):gmatch("(.-)|") do
                local clean = self:clean_semantic_segment(segment)
                if clean then out[#out + 1] = clean end
            end
        else
            local clean = self:clean_semantic_segment(raw)
            if clean then out[#out + 1] = clean end
        end
    end

    return out
end

L.bad_candidate_first_words = {
    ["sluchajcie"] = true,
    ["niniejszym"] = true,
    ["ustanawiamy"] = true,
    ["kazdy"] = true,
    ["taka"] = true,
    ["my"] = true,
    ["za"] = true,
    ["w"] = true,
    ["i"] = true,
    ["kto"] = true,
    ["ten"] = true,
}

function L:description_candidate(segment)
    local original = normalize_spaces(segment)
    if original == "" then return nil end

    local base = original:match("^(.-)%s*%(") or original
    base = trim(base)
    base = base:gsub("[%.!,;:]+$", "")
    base = normalize_spaces(base)

    local words = {}
    for word in base:gmatch("%S+") do words[#words + 1] = word end

    if #words ~= (tonumber(self.config.description_words) or 3) then
        return nil
    end

    if not starts_upper_ascii(words[1]) then return nil end
    if self.bad_candidate_first_words[lower(words[1])] then return nil end

    -- Odrzucamy oczywiste fragmenty narracji, ale NIE szukamy tu fragmentow
    -- nazw walut ("srebr", "zlot", "miedz") w calym opisie.
    --
    -- Poprzednia wersja przez b:find("srebr") odrzucala np.:
    --   "Srebrnowlosy dostojny elf"
    -- przez co nagroda Celebenora byla dolaczana do poprzedniego wpisu.
    local b = lower(base)
    if b:find("nagrod", 1, true) then
        return nil
    end

    local name_hint, guild_hint = self:parse_parenthetical_hint(original)

    return {
        description = base,
        desc_norm = lower(base),
        raw_header = original,
        name_hint = name_hint,
        guild_hint = guild_hint,
    }
end

-- Zwraca indeks nastepnego wpisu listu albo nil.
-- Dzieki temu nagroda jednego wpisu nie "przecieka" do nastepnej osoby.
function L:next_description_index(lines, start_index)
    for i = start_index + 1, #lines do
        if self:description_candidate(lines[i]) then
            return i
        end
    end
    return nil
end

function L:extract_reward_from_block(lines, start_index)
    local next_entry = self:next_description_index(lines, start_index)

    local hard_limit = start_index + (tonumber(self.config.reward_lookahead) or 9)
    local limit = math.min(
        #lines,
        next_entry and (next_entry - 1) or #lines,
        hard_limit
    )

    local chunks = {}
    for i = start_index + 1, limit do
        chunks[#chunks + 1] = lines[i]
    end

    local joined = normalize_spaces(table.concat(chunks, " "))
    local low = lower(joined)

    -- Najpierw upewniamy sie, ze to faktycznie blok nagrody.
    if not low:find("nagrod", 1, true) then
        return nil, "brak frazy 'nagrod'"
    end

    -- Nie uzalezniamy parsera od obecnosci slowa "monet".
    -- Wystarczy fragment od "wysokosci" do konca bloku. parse_reward()
    -- sam wyciagnie obecne waluty, rowniez gdy jednej z nich nie ma:
    --   "czterech zlotych i dwoch miedzianych monet"
    --   -> 4 zl 2 mdz
    local amount = joined:match("[Ww]%s+wysokosci%s+(.+)")
    if not amount then
        amount = joined:match("([Nn]agrod.+)")
    end

    if not amount then
        return nil, "nie znalazlem fragmentu kwoty"
    end

    amount = normalize_spaces(amount)
    local parsed = self:parse_reward(amount)

    if parsed.mithril == nil
        and parsed.gold == nil
        and parsed.silver == nil
        and parsed.copper == nil
    then
        return nil, "nie rozpoznalem zadnej waluty w: " .. amount
    end

    return parsed, nil
end

function L:parse_list(raw_lines)
    local lines = self:semantic_lines(raw_lines)
    local entries = {}
    local seen = {}
    local skipped = {}

    for i, segment in ipairs(lines) do
        local candidate = self:description_candidate(segment)

        if candidate then
            local reward, reward_err = self:extract_reward_from_block(lines, i)

            if reward then
                local people = self:resolve_people_db(candidate.description)

                local names = {}
                for _, name in ipairs(people.names or {}) do
                    names[#names + 1] = name
                end

                -- Keep the original hint even when several local rows match.
                if candidate.name_hint then
                    names[#names + 1] = candidate.name_hint
                end

                candidate.names = names
                candidate.guilds = people.guilds or {}

                if #candidate.guilds == 0 and candidate.guild_hint then
                    candidate.guilds = { candidate.guild_hint }
                end

                candidate.reward = reward

                if not seen[candidate.desc_norm] then
                    seen[candidate.desc_norm] = true
                    entries[#entries + 1] = candidate
                else
                    skipped[#skipped + 1] = {description=candidate.description,reason="powtorzony opis"}
                end
            else
                -- Nie gubimy juz wpisu po cichu. Zachowujemy diagnostyke.
                skipped[#skipped + 1] = {
                    description = candidate.description,
                    raw_header = candidate.raw_header,
                    reason = reward_err or "nieznany blad parsera nagrody",
                }
            end
        end
    end

    table.sort(entries, function(a, b)
        return a.desc_norm < b.desc_norm
    end)

    self.last_skipped = skipped
    return entries, lines, skipped
end

-- ============================================================================
-- POROWNYWANIE NAGROD / SNAPSHOTOW
-- ============================================================================

function L:reward_component(reward, key)
    if type(reward) ~= "table" then return 0 end
    return tonumber(reward[key]) or 0
end

function L:reward_equal(a, b)
    return self:reward_component(a, "mithril") == self:reward_component(b, "mithril")
        and self:reward_component(a, "gold") == self:reward_component(b, "gold")
        and self:reward_component(a, "silver") == self:reward_component(b, "silver")
        and self:reward_component(a, "copper") == self:reward_component(b, "copper")
end

function L:reward_base_copper(reward)
    local silver_value = tonumber(self.config.copper_per_silver) or 12
    local gold_value = silver_value * (tonumber(self.config.silver_per_gold) or 20)

    return self:reward_component(reward, "gold") * gold_value
        + self:reward_component(reward, "silver") * silver_value
        + self:reward_component(reward, "copper")
end

function L:reward_total_copper(reward)
    local mithril_value_gold = tonumber(self.settings.mithril_value_gold)
    if not mithril_value_gold then return nil end

    local silver_value = tonumber(self.config.copper_per_silver) or 12
    local gold_value = silver_value * (tonumber(self.config.silver_per_gold) or 20)
    local mithril_value = mithril_value_gold * gold_value

    return self:reward_component(reward, "mithril") * mithril_value
        + self:reward_base_copper(reward)
end

-- Zwraca:
--   -1 = nowa nagroda mniejsza
--    0 = taka sama
--    1 = nowa nagroda wieksza
-- oraz sposob porownania.
function L:compare_rewards(old_reward, new_reward)
    if self:reward_equal(old_reward, new_reward) then
        return 0, "equal"
    end

    local old_mith = self:reward_component(old_reward, "mithril")
    local new_mith = self:reward_component(new_reward, "mithril")

    -- Gdy liczba mithrylu sie nie zmienila, pozostala czesc daje sie porownac
    -- DOKLADNIE po przeliczeniu zl/sr/mdz.
    if old_mith == new_mith then
        local old_value = self:reward_base_copper(old_reward)
        local new_value = self:reward_base_copper(new_reward)

        if new_value > old_value then return 1, "exact_base" end
        if new_value < old_value then return -1, "exact_base" end
        return 0, "equal"
    end

    -- Jesli uzytkownik poda kurs mithrylu, porownujemy calosc dokladnie.
    local old_total = self:reward_total_copper(old_reward)
    local new_total = self:reward_total_copper(new_reward)
    if old_total and new_total then
        if new_total > old_total then return 1, "exact_with_mithril" end
        if new_total < old_total then return -1, "exact_with_mithril" end
        return 0, "equal"
    end

    -- Nie zgadujemy kursu mithrylu. Przy zmianie liczby monet mithrylowych
    -- traktujemy je jako wyzszy nominal i porownujemy hierarchicznie.
    local order = { "mithril", "gold", "silver", "copper" }
    for _, key in ipairs(order) do
        local old_v = self:reward_component(old_reward, key)
        local new_v = self:reward_component(new_reward, key)
        if new_v > old_v then return 1, "hierarchy" end
        if new_v < old_v then return -1, "hierarchy" end
    end

    return 0, "equal"
end

function L:entry_identity_keys(entry)
    return { "desc:" .. lower(entry.description) }
end

function L:index_entries(entries)
    local index = {}

    for _, entry in ipairs(entries or {}) do
        for _, key in ipairs(self:entry_identity_keys(entry)) do
            if not index[key] then index[key] = entry end
        end
    end

    return index
end

function L:find_matching_entry(index, entry)
    for _, key in ipairs(self:entry_identity_keys(entry)) do
        if index[key] then return index[key] end
    end
    return nil
end

function L:compare_snapshot(old_snapshot, new_entries)
    if not old_snapshot then
        return {
            first_scan = true,
            changed = {},
            added = {},
            removed = {},
            unchanged = 0,
        }
    end

    local old_entries = old_snapshot.entries or {}
    local old_index = self:index_entries(old_entries)
    local new_index = self:index_entries(new_entries)

    local result = {
        first_scan = false,
        changed = {},
        added = {},
        removed = {},
        unchanged = 0,
    }

    local matched_old = {}

    for _, new_entry in ipairs(new_entries or {}) do
        local old_entry = self:find_matching_entry(old_index, new_entry)

        if old_entry then
            matched_old[old_entry] = true

            local cmp, basis = self:compare_rewards(old_entry.reward, new_entry.reward)
            if cmp == 0 then
                result.unchanged = result.unchanged + 1
            else
                result.changed[#result.changed + 1] = {
                    direction = cmp,
                    basis = basis,
                    old = old_entry,
                    new = new_entry,
                }
            end
        else
            result.added[#result.added + 1] = new_entry
        end
    end

    for _, old_entry in ipairs(old_entries) do
        if not matched_old[old_entry] then
            local new_match = self:find_matching_entry(new_index, old_entry)
            if not new_match then
                result.removed[#result.removed + 1] = old_entry
            end
        end
    end

    return result
end

function L:entry_display_name(entry)
    local names = (entry and entry.names) or {}
    if #names > 0 then return table.concat(names, "/") end
    return entry and entry.description or "?"
end

function L:show_snapshot_changes(changes)
    if not changes or changes.first_scan then
        self:msg("Pierwszy skan tego listu - brak poprzedniej nagrody do porownania.", "cyan")
        return
    end

    if #changes.changed == 0
        and #changes.added == 0
        and #changes.removed == 0
    then
        self:msg(string.format(
            "Brak zmian wzgledem poprzedniego skanu. Bez zmian: %d.",
            changes.unchanged or 0
        ), "green")
        return
    end

    self:msg(string.format(
        "Zmiany od poprzedniego skanu: nagroda %d | nowe %d | usuniete %d | bez zmian %d.",
        #changes.changed,
        #changes.added,
        #changes.removed,
        changes.unchanged or 0
    ), "cyan")

    for _, row in ipairs(changes.changed) do
        local increased = row.direction > 0
        local status = increased and "WZROSLA" or "ZMALALA"
        local symbol = increased and "+" or "-"
        local color = increased and "green" or "red"

        local basis_note = ""
        if row.basis == "hierarchy" then
            basis_note = " <grey>(mithryl: porownanie wg hierarchii nominalow)<reset>"
        end

        cecho(string.format(
            "  <%s>%s %s<reset> <white>%s<reset> | <yellow>%s<reset> -> <yellow>%s<reset>%s\n",
            color,
            symbol,
            status,
            self:entry_display_name(row.new),
            row.old.reward and row.old.reward.display or "?",
            row.new.reward and row.new.reward.display or "?",
            basis_note
        ))
    end

    for _, entry in ipairs(changes.added) do
        cecho(string.format(
            "  <green>+ NOWA<reset> <white>%s<reset> | <yellow>%s<reset>\n",
            self:entry_display_name(entry),
            entry.reward and entry.reward.display or "?"
        ))
    end

    for _, entry in ipairs(changes.removed) do
        cecho(string.format(
            "  <orange>- USUNIETA<reset> <white>%s<reset> | poprzednio <yellow>%s<reset>\n",
            self:entry_display_name(entry),
            entry.reward and entry.reward.display or "?"
        ))
    end
end

function L:is_enemy_token(token)
    token = lower(token)
    if not scripts or not scripts.people then return false end

    local enemies=scripts.people.bind_enemies or {}
    if enemies[token] or enemies[token:gsub("^%l",string.upper)] then return true end
    for _, enemy in pairs(scripts.people.enemy_people or {}) do
        if lower(enemy) == token then return true end
    end

    return false
end

function L:wanted_tokens()
    local tokens = {}

    for _, snapshot in pairs(self.db.posters or {}) do
        for _, entry in ipairs(snapshot.entries or {}) do
            local desc = lower(entry.description)
            if desc ~= "" then tokens[desc] = true end

            for _, name in ipairs(entry.names or {}) do
                local n = lower(name)
                if n ~= "" then tokens[n] = true end
            end
        end
    end

    return tokens
end

function L:unregister_one_token(token)
    if not scripts or not scripts.tokens or not scripts.tokens.registered then return end

    local current = scripts.tokens.registered
    local words = {}

    for w in lower(token):gmatch("%S+") do words[#words + 1] = w end

    for _, word in ipairs(words) do
        current = current[word]
        if not current then return end
    end

    if current.callbacks then
        current.callbacks[self.config.token_prefix .. lower(token)] = nil
    end
end

function L:clear_color_tokens()
    for token in pairs(self.registered_tokens or {}) do
        self:unregister_one_token(token)
    end
    self.registered_tokens = {}
end

function L:show_locations()
    local rows = {}

    for key, snapshot in pairs(self.db.posters or {}) do
        rows[#rows + 1] = {
            key = key,
            area = snapshot.area or "?",
            room_id = snapshot.room_id,
            room_name = snapshot.room_name or "",
            scanned_at = snapshot.scanned_at or "?",
            count = #(snapshot.entries or {}),
        }
    end

    table.sort(rows, function(a, b)
        if a.area ~= b.area then return a.area < b.area end
        return (a.room_id or 0) < (b.room_id or 0)
    end)

    cecho(string.format(
        "\n<orchid>[LG]<reset> Zeskanowane listy: <white>%d<reset>\n",
        #rows
    ))

    for _, row in ipairs(rows) do
        cecho(string.format(
            "  <cyan>%-25s<reset> | ID <white>%-6s<reset> | osob <yellow>%-3d<reset> | %s\n",
            row.area,
            tostring(row.room_id or "?"),
            row.count,
            row.scanned_at
        ))
    end
end

function L:show_last_raw()
    cecho(string.format(
        "\n<orchid>[LG]<reset> Ostatni surowy skan: <white>%d<reset> linii | parser znalazl: <white>%d<reset> | pominiete: <orange>%d<reset>\n",
        #(self.last_raw_lines or {}),
        #(self.last_parsed or {}),
        #(self.last_skipped or {})
    ))

    if #(self.last_skipped or {}) > 0 then
        cecho("<orange>Potencjalne wpisy pominiete przez parser:<reset>\n")
        for _, row in ipairs(self.last_skipped or {}) do
            cecho(string.format(
                "  <white>%s<reset> -> <grey>%s<reset>\n",
                row.raw_header or row.description or "?",
                row.reason or "?"
            ))
        end
        cecho("\n")
    end

    for i, raw in ipairs(self.last_raw_lines or {}) do
        echo(string.format("%03d %s\n", i, B.safeMessage(raw)))
    end
end

-- ============================================================================
-- KOMENDY
-- ============================================================================

function L:set_color(arg)
    arg = trim(arg)

    if arg == "" then
        local current = self:get_color()
        cecho(string.format(
            "\n<orchid>[LG]<reset> Aktualny kolor: <%s>%s<reset>\n",
            current.mudlet,
            current.label
        ))

        cecho("<grey>Dostepne: <reset>")
        for i, row in ipairs(self.palette) do
            if i > 1 then cecho("<grey> | <reset>") end

            if type(cechoLink) == "function" then
                cechoLink(
                    string.format("<%s>%s<reset>", row.mudlet, row.key),
                    function() if L.session then L:set_color(row.key) end end,
                    "Ustaw kolor listow gonczych: " .. row.label,
                    true
                )
            else
                cecho(string.format("<%s>%s<reset>", row.mudlet, row.key))
            end
        end
        cecho("\n")
        return
    end

    local color = self:get_color_by_arg(arg)
    if not color then
        self:msg("Nieznany kolor. Uzyj /lg_kolor bez argumentu.", "red")
        return
    end

    self.settings.color_key = color.key
    self:save_settings()

    -- Callbacki tokenow czytaja kolor dynamicznie, wiec nie trzeba restartu.
    self:msg("Kolor poszukiwanych ustawiony na: " .. color.label .. ".", "green")
end

function L:set_mithril_rate(arg)
    arg = lower(trim(arg))

    if arg == "" then
        if tonumber(self.settings.mithril_value_gold) then
            self:msg(string.format(
                "Przelicznik mithrylu: 1 mith = %.2f zl.",
                tonumber(self.settings.mithril_value_gold)
            ), "cyan")
        else
            self:msg(
                "Przelicznik mithrylu: NIEZNANY. Przy zmianie mithrylu porownuje wg hierarchii nominalow. Ustaw: /lg_mithryl <ile_zl>",
                "orange"
            )
        end
        return
    end

    if arg == "off" or arg == "reset" then
        self.settings.mithril_value_gold = nil
        self:save_settings()
        self:msg("Usunieto przelicznik mithrylu. Wracam do porownania wg hierarchii nominalow.", "green")
        return
    end

    local value = tonumber(arg)
    if not value or value <= 0 then
        self:msg("Uzycie: /lg_mithryl <ile_zl> albo /lg_mithryl reset", "orange")
        return
    end

    self.settings.mithril_value_gold = value
    self:save_settings()

    self:msg(string.format(
        "Ustawiono: 1 mith = %.2f zl. Zmiany nagrod z mithrylem beda porownywane dokladnie.",
        value
    ), "green")
end

function L:self_test()
    -- Regresja na dokladnie ten typ listu, ktory ujawnil blad "Srebrnowlosy".
    -- Powinno wyjsc 10 osob, a nagrody Morbena i Celebenora musza pozostac
    -- w swoich osobnych blokach.
    local sample = {
        "| Dziki roznooki elf (to chyba Fartaillah) |",
        "| Za liczne mordy przewidziano nagrode za glowe w wysokosci dziesieciu zlotych, trzynastu srebrnych i szesciu miedzianych monet. |",

        "| Modrooki kasztanowowlosy elf (Morben LE) |",
        "| Za mordy przewidziano nagrode za glowe w wysokosci czterech zlotych, dziesieciu srebrnych i jednej miedzianej monety. |",

        "| Srebrnowlosy dostojny elf (to chyba Celebenor) |",
        "| Za mordy przewidziano nagrode za glowe w wysokosci czterech zlotych i dwoch miedzianych monet. |",

        "| Wysoki ciemnooki elf |",
        "| Za mordy przewidziano nagrode za glowe w wysokosci trzech zlotych, czternastu srebrnych i dwoch miedzianych monet. |",

        "| Lysy leciwy mutant (Xerks MC) |",
        "| Za mordy przewidziano nagrode za glowe w wysokosci dwoch zlotych i dwunastu srebrnych monet. |",

        "| Ogromny wielki ogr (Khurg MC) |",
        "| Za mordy przewidziano nagrode za glowe w wysokosci dwoch zlotych i dwunastu srebrnych monet. |",

        "| Masywny ciemnooki krasnolud (Dargoth MC) |",
        "| Za mordy przewidziano nagrode za glowe w wysokosci dwoch zlotych i dwunastu srebrnych monet. |",

        "| Szkieletowaty brudny mutant (to chyba Musin) |",
        "| Za mordy przewidziano nagrode za glowe w wysokosci dwoch zlotych i dwunastu srebrnych monet. |",

        "| Zgrzybialy ospowaty mutant (to chyba Chor) |",
        "| Za mordy przewidziano nagrode za glowe w wysokosci dwoch zlotych i dwunastu srebrnych monet. |",

        "| Ogromny powazny ogr (to chyba Grung) |",
        "| Za mord przewidziano nagrode za glowe w wysokosci pieciu srebrnych monet. |",
    }

    local entries, _, skipped = self:parse_list(sample)

    local by_desc = {}
    for _, entry in ipairs(entries or {}) do
        by_desc[entry.description] = entry
    end

    local morben = by_desc["Modrooki kasztanowowlosy elf"]
    local celebenor = by_desc["Srebrnowlosy dostojny elf"]

    local count_ok = #entries == 10
    local skipped_ok = #(skipped or {}) == 0

    local morben_ok = morben
        and morben.reward
        and morben.reward.gold == 4
        and morben.reward.silver == 10
        and morben.reward.copper == 1

    local celebenor_ok = celebenor
        and celebenor.reward
        and celebenor.reward.gold == 4
        and celebenor.reward.silver == nil
        and celebenor.reward.copper == 2

    local mith = self:parse_reward(
        "jednej mithrylowej, trzech zlotych i dwoch srebrnych monet"
    )
    local mith_ok = mith
        and mith.mithril == 1
        and mith.gold == 3
        and mith.silver == 2

    if count_ok and skipped_ok and morben_ok and celebenor_ok and mith_ok then
        self:msg(
            "TEST OK: 10/10 osob | Morben 4 zl 10 sr 1 mdz | Celebenor 4 zl 2 mdz | mithryl OK.",
            "green"
        )
    else
        self:msg(string.format(
            "TEST FAIL: osoby=%d/10 pominiete=%d Morben=%s Celebenor=%s mithryl=%s",
            #(entries or {}),
            #(skipped or {}),
            tostring(morben_ok),
            tostring(celebenor_ok),
            tostring(mith_ok)
        ), "red")
    end
end

-- Local display is rebuilt only after the last page. Never give a suggested
-- name a wanted marker. Direct enemies and enemy guilds keep their own colors.
function L:register_color_tokens()
    self:clear_color_tokens()
    if not self.session or not scripts or not scripts.tokens or type(scripts.tokens.register)~="function" then return end
    for token in pairs(self:wanted_tokens()) do
        if not self:is_enemy_token(token) then
            scripts.tokens:register(token,function(matched)
                if not L.session or L:is_enemy_token(matched) then return end
                scripts.tokens:process_token(matched,function() fg(L:get_color().mudlet);resetFormat() end)
            end,self.config.token_prefix..token)
            self.registered_tokens[token]=true
        end
    end
end

local function rewardText(r)
    local parts={}
    for i,k in ipairs({"mithril","gold","silver","copper"}) do
        if r[k] and r[k]>0 then parts[#parts+1]=r[k].." "..({"mith","zl","sr","mdz"})[i] end
    end
    return table.concat(parts," ")
end

function L.valid(row)
    if type(row)~="table" or type(row.room_id)~="number" or row.room_id<=0 or type(row.description)~="string"
        or type(row.name)~="string" or type(row.guild)~="string" or type(row.suggestions)~="table"
        or type(row.area)~="string" or type(row.room_name)~="string" or type(row.reward)~="table" then return false end
    for _,v in ipairs(row.suggestions) do if type(v)~="string" then return false end end
    for _,v in pairs(row.reward) do if type(v)~="number" or v<0 then return false end end
    return rewardText(row.reward)~=""
end

function L:apply(items,full,finish)
    local posters={}
    for _,e in ipairs(items) do
        local key=self:source_key(e)
        if not posters[key] then
            posters[key]={room_id=e.room_id,internal_id=e.internal_id,area=e.area,room_name=e.room_name,
                scanned_at=e.scanned_at,entries={}}
        end
        e.names=e.name~="" and {e.name} or {}
        e.reward.display=rewardText(e.reward)
        table.insert(posters[key].entries,e)
    end
    self.db.posters,self.rows,self.count=posters,items,#items
    self:register_color_tokens()
    finish()
end

function L:show_list(filter)
    local q=B.ascii(trim(filter)):lower()
    local count=0
    for _,row in ipairs(self.rows or {}) do
        local who=row.name
        if who=="" then
            who=#row.suggestions>0 and "? "..table.concat(row.suggestions,"/") or "?"
        elseif row.guild~="" then who=who.." ["..row.guild.."]" end
        local place=row.area.." #"..row.room_id
        local haystack=table.concat({row.description,who,row.reward.display,place,row.room_name}," ")
        if q=="" or B.ascii(haystack):lower():find(q,1,true) then
            if count==0 then cecho("\n<orchid>[LG]<reset> Opis | Imie (? sugestia) | Nagroda | Lokacja\n") end
            count=count+1
            local enemy=self:is_enemy_token(row.description) or (row.name~="" and self:is_enemy_token(row.name))
            cecho(string.format("<%s>%s<reset> | %s | <yellow>%s<reset> | %s%s\n",
                enemy and "red" or self:get_color().mudlet,row.description,who,row.reward.display,place,
                enemy and " [WROG]" or ""))
        end
    end
    if count==0 then R.say(self,"Brak wpisow. /lg sprawdz przy liscie lub /lg sync.") end
end

-- Strip parser-only metadata and raw lines. Suggestions are distinct from
-- the server's confirmed name, which a scan cannot supply or overwrite.
local function scanData(source,entries)
    local result={room_id=tonumber(source.room_id),internal_id=source.internal_id and tostring(source.internal_id) or nil,
        area=tostring(source.area or "?"),room_name=tostring(source.room_name or ""),scanned_at=source.scanned_at,entries={}}
    for _,e in ipairs(entries) do
        local hints,seen={},{}
        local function hint(name)
            name=trim(name)
            if name:match("^[%a\128-\255][%a\128-\255'%-]*$") and #name<=64 and not seen[lower(name)] and #hints<16 then
                hints[#hints+1]=name;seen[lower(name)]=true
            end
        end
        hint(e.name_hint)
        for _,name in ipairs(e.names or {}) do hint(name) end
        local r=e.reward or {}
        local reward={mithril=r.mithril,gold=r.gold,silver=r.silver,copper=r.copper}
        result.entries[#result.entries+1]={description=e.description,reward=reward,
            hints=#hints>0 and hints or nil,guild_hint=e.guild_hint}
    end
    return yajl.to_string(result)
end

function L:cancel_capture()
    local c=self.capture
    if not c then return end
    self.capture=nil
    if c.trigger then pcall(killTrigger,c.trigger) end
    R.cancel(self,c.timer)
    R.cancel(self,c.send)
    R.cancel(self,c.pager)
end

function L:finish_capture()
    local c=self.capture
    if not c then return end
    self:cancel_capture()
    self.last_raw_lines=c.lines
    if c.waiting or self:current_location().room_id~=c.source.room_id then
        R.say(self,"Przerwany skan lub zmiana lokacji. Poprzedni list zachowany.")
        return
    end
    local entries,_,skipped=self:parse_list(c.lines)
    self.last_parsed=entries
    if #entries==0 or #skipped>0 then
        R.say(self,"Pusty lub niepelny skan. Pominiete pozycje: "..#skipped..". Bez zmian. /lg ostatni")
        return
    end
    local previous=self.db.posters[self:source_key(c.source)]
    local changes=self:compare_snapshot(previous,entries)
    self.uploading=true
    R.call(self,"scan",{revision=string.format("%.0f",c.revision),data=scanData(c.source,entries)},function(reply,err)
        self.uploading=nil
        if not reply or not reply.revision then
            R.say(self,"Nie potwierdzono zapisu. "..(err or "Sprawdz /lg sync."))
        else
            R.say(self,"Zapisano list dla wszystkich. ID "..c.source.room_id.." | wpisy: "..#entries)
            self:show_snapshot_changes(changes)
        end
        self.again=nil
        R.sync(self,true)
    end)
end

function L:start_capture()
    if self.capture or self.uploading or not self.revision then
        R.say(self,"Zaczekaj na zakonczenie skanu lub pierwszej synchronizacji.");return
    end
    local source=self:current_location()
    if not source.room_id or source.room_id<=0 then R.say(self,"Brak lokacji mappera.");return end
    local c={source=source,lines={},revision=self.revision}
    self.capture=c
    local function arm(delay)
        R.cancel(self,c.timer)
        c.timer=R.after(self,delay,function() if self.capture==c then self:finish_capture() end end)
    end
    c.send=R.after(self,0.05,function()
        if self.capture~=c then return end
        c.trigger=tempRegexTrigger("^.*$",function()
            if self.capture~=c then return end
            local text=tostring(line or "")
            if text:find("[LG]",1,true) then return end
            if #c.lines>=3000 or #text>8192 then
                self:cancel_capture();R.say(self,"Przekroczono limit skanu. Bez zmian.");return
            end
            c.lines[#c.lines+1]=text
            if trim(text):match("^%[linia%s+%d+/%d+%s*%-") then
                c.waiting=true
                R.cancel(self,c.pager)
                c.pager=R.after(self,0.05,function() if self.capture==c and c.waiting then send("",false) end end)
            elseif trim(text)~="" then c.waiting=false end
            arm(c.waiting and self.config.capture_start_timeout or self.config.capture_idle_seconds)
        end)
        arm(self.config.capture_start_timeout)
        send("przeczytaj list gonczy",true)
    end)
end

function L:import()
    if self.capture then R.say(self,"Zaczekaj na zakonczenie skanu.");return end
    local old={}
    local ok=pcall(table.load,getMudletHomeDir().."/listy_goncze_db.lua",old)
    if not ok or type(old.posters)~="table" then R.say(self,"Brak lokalnej bazy listow.");return end
    local queue={}
    for _,p in pairs(old.posters) do
        if tonumber(p.room_id) and type(p.entries)=="table" and #p.entries>0 then queue[#queue+1]=p end
    end
    table.sort(queue,function(a,b) return tostring(a.scanned_at)>tostring(b.scanned_at) end)
    local rev,i,added=self.revision,1,0
    self.uploading=true
    local function upload()
        local p=queue[i]
        if not p then
            self.uploading=nil;self.again=nil
            R.say(self,"Zaimportowano brakujace listy: "..added)
            R.sync(self,true)
            return
        end
        R.call(self,"import",{data=scanData(p,p.entries),revision=string.format("%.0f",rev)},function(reply,err)
            if not reply or not reply.revision then
                self.uploading=nil
                R.say(self,"Przerwano import: "..(err or "niepoprawna odpowiedz"))
                R.sync(self,true)
                return
            end
            if rev~=reply.revision then added=added+1 end
            rev,i=reply.revision,i+1
            upload()
        end)
    end
    upload()
end

function L:init()
    self:load_settings()
    local old=listy_goncze
    if type(old)=="table" and type(old.clear_runtime)=="function" and type(old.config)=="table"
        and old.config.token_prefix=="listy_goncze::" then
        pcall(old.clear_runtime,old)
        R.say(self,"Wylacz stary skrypt listy_goncze_v1 w edytorze Mudleta.")
    end
end
function L:clear()
    self:cancel_capture()
    self:clear_color_tokens()
    self.db.posters,self.rows={},{}
    self.last_raw_lines,self.last_parsed,self.last_skipped={},{},{}
end
function L:command(cmd,arg)
    if cmd=="sprawdz" or cmd=="scan" then self:start_capture()
    elseif cmd=="list" then self:show_list(arg)
    elseif cmd=="kolor" then self:set_color(arg)
    elseif cmd=="mithryl" then self:set_mithril_rate(arg)
    elseif cmd=="lokacje" then self:show_locations()
    elseif cmd=="ostatni" then self:show_last_raw()
    elseif cmd=="test" then self:self_test()
    elseif cmd=="usun_lokacje" then R.say(self,"Administrator moze usunac caly list na WWW w zakladce Listy goncze.")
    else R.say(self,"Uzyj /lg help.") end
end
