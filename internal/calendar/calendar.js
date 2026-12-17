/* The server owns the calendar and event dates. The browser only extrapolates
 * a sampled game phase with a monotonic clock. No server request per tick. */
(function () {
  "use strict";
  const mod = (n, m) => ((n % m) + m) % m;
  const pad = n => String(n).padStart(2, "0");
  function sample(view, start, end) {
    // The sample's phase is at the integer server epoch. Also account for the
    // fractional second and half of the HTTP round-trip, not client wall time.
    const ms = Number.isFinite(view.server_now_ms) ? view.server_now_ms : view.server_now * 1000;
    const offset = Math.max(0, end - start) / 2000;
    return {view, at: end, serverTime: ms / 1000 + offset,
      phase: view.phase_seconds + (ms / 1000 - view.server_now) + offset};
  }
  function clock(model, now) {
    const v = model.view;
    const elapsed = Math.max(0, now - model.at) / 1000;
    const serverTime = model.serverTime + elapsed;
    if (!v.checked_at || !(v.year_seconds > 0) || !Array.isArray(v.periods)) {
      return {serverTime, hour: "--:--", date: "", status: v.status};
    }
    const phase = mod(model.phase + elapsed, v.year_seconds);
    const minute = Math.floor(phase / 2);
    let day = Math.floor(minute / 1440) + 1;
    let date = "";
    for (const p of v.periods) {
      if (day <= p.days) { date = p.days === 1 ? p.name : day + " " + p.name; break; }
      day -= p.days;
    }
    const hh = Math.floor((minute % 1440) / 60), mm = minute % 60;
    const stale = serverTime - v.checked_at > 6 * 3600 ||
      (!v.gmcp_at && serverTime - v.date_checked_at > 24 * 3600);
    const expiredLock = v.status === "locked" && (!v.gmcp_at || serverTime-v.gmcp_at > 6*3600);
    return {serverTime, hour: pad(hh) + ":" + pad(mm), date,
      status: expiredLock ? "holdover" : stale && v.status==="approximate" ? "stale" : v.status};
  }
  function solarAt(model, now) {
    const v=model.view;
    if (!v.checked_at || !(v.year_seconds > 0) || !Array.isArray(v.periods)) return null;
    const c=clock(model,now);
    const phase=mod(model.phase+Math.max(0,now-model.at)/1000,v.year_seconds);
    const dayIndex=Math.floor(phase/2880), dayPhase=phase%2880;
    function period(index) {
      let day=mod(index,v.year_seconds/2880)+1;
      for(const p of v.periods) {
        if(day<=p.days)return {p,date:p.days===1?p.name:day+" "+p.name};
        day-=p.days;
      }
    }
    const current=period(dayIndex);
    if(!current || !Number.isFinite(current.p.dawn)||!Number.isFinite(current.p.dusk))return null;
    function hours(i) {
      const loc=period(i), n=mod(i,v.year_seconds/2880);
      const [light,dark]=v.schedule?.[n] || [loc.p.dawn+1,loc.p.dusk+1];
      return {date:loc.date,light,dark,dawn:light-1,dusk:dark-1};
    }
    const today=hours(dayIndex);
    function next(kind) {
      let loc=today, diff=loc[kind]*120-dayPhase;
      if(diff<=0){loc=hours(dayIndex+1);diff=2880+loc[kind]*120-dayPhase;}
      return {hour:pad(loc[kind])+":00",date:loc.date,at:Math.round(c.serverTime+diff),left:Math.ceil(diff)};
    }
    let season=v.season || "";
    for(const key of Object.keys(v.seasons||{})) if(+key<=dayIndex+1) season=v.seasons[key];
    return {today,season,h:Math.floor(dayPhase/120),light:next("light"),dark:next("dark"),dawn:next("dawn"),dusk:next("dusk")};
  }
  function daylightAt(model,now,sun=solarAt(model,now)) {
    const v=model.view, age=clock(model,now).serverTime-v.daylight_at;
    const live=v.daylight_source==="gmcp" && age>=0 && age<=180 && ["day","night"].includes(v.daylight);
    if(!live&&!sun)return "Brak danych";
    const day=live?v.daylight==="day":sun.h>=sun.today.light&&sun.h<sun.today.dark;
    const part=day?(sun&&sun.h===sun.today.dusk?"Zmierzch":"Dzień"):(sun&&sun.h===sun.today.dawn?"Wschód":"Noc");
    return part+" · "+(day?"jasno":"ciemno")+(live?" (GMCP)":" (prognoza)");
  }
  function solarRemaining(sec) {const n=Math.max(0,Math.ceil(sec));return pad(Math.floor(n/60))+"m "+pad(n%60)+"s";}
  function eventState(e, now) {
    const active = e.start <= now && now < e.end;
    if (active) return {active, text: "trwa"};
    if (e.start < now) return {active, text: "zakończone"};
    const minutes = Math.ceil((e.start - now) / 60);
    const days = Math.floor(minutes / 1440), hours = Math.floor(minutes % 1440 / 60);
    return {active, text: (days ? days + "d " : "") + hours + "h " + pad(minutes % 60) + "m"};
  }

  // Testable without DOM or npm. In the browser, bootstrap the authenticated
  // page; the same functions are executed in the production UI.
  function worldUptime(seconds) {
    const s = Math.max(0, Math.floor(seconds));
    const days = Math.floor(s/86400);
    return (days ? days+(days===1 ? " dzień " : " dni ") : "")+
      [Math.floor(s/3600)%24, Math.floor(s/60)%60, s%60].map(pad).join(":");
  }
  if (typeof module === "object" && module.exports) {
    module.exports = {sample, clock, eventState, solarAt, solarRemaining, daylightAt, worldUptime};
    return;
  }
  const main = document.querySelector("[data-calendar-zone]");
  if (!main) return;
  const zone = main.dataset.calendarZone;
  const err = document.getElementById("calendar-error");
  const button = document.getElementById("calendar-sync");
  const labels = {waiting:"Brak synchronizacji", approximate:"Przybliżony",
    locked:"LOCK", holdover:"HOLDOVER", desync:"DESYNC", conflict:"Rozbieżność", stale:"Nieaktualny"};
  const cards = new Map(Array.from(main.querySelectorAll("[data-domain]"),
    el => [el.dataset.domain, {el, model:null, rows:[]}]));
  const dateTime = epoch => new Date(epoch * 1000).toLocaleString("pl-PL",
    {timeZone: zone, dateStyle:"short", timeStyle:"medium"});
  main.querySelectorAll("time[data-epoch]").forEach(t => {
    t.textContent = dateTime(Number(t.dataset.epoch));
  });
  const put = (el, text) => { if (el.textContent !== text) el.textContent = text; };

  const world = main.querySelector(".world");
  const field = name => world.querySelector('[data-w="'+name+'"]');
  const webDate = (at, withTime) => new Date(at * 1000).toLocaleString("pl-PL",
    {timeZone: zone, dateStyle:"medium", timeStyle: withTime ? "short" : undefined});
  const rate = value => value == null ? "—" : (value>0 ? "+" : "")+
    value.toFixed(2).replace(".",",")+" pkt proc./dobę";
  let worldKey, series = [];
  function plotWorld() {
    const svg = world.querySelector("svg");
    if (!world.querySelector("details").open || !series.length) return;
    svg.replaceChildren();
    const width = svg.clientWidth;
    const add = (tag, attrs, text) => {
      const el = document.createElementNS("http://www.w3.org/2000/svg",tag);
      for (const [key,value] of Object.entries(attrs)) el.setAttribute(key,value);
      if (text) el.textContent = text;
      svg.appendChild(el);
    };
    const values = series.map(p => p.percent);
    const lo = Math.max(0, Math.min(...values)-2), hi = Math.min(100, Math.max(...values)+2);
    const span = series[series.length-1].at-series[0].at;
    const x = p => span ? 44+(p.at-series[0].at)/span*(width-52) : width/2;
    const y = pct => 116-104*(pct-lo)/(hi-lo);
    for (const n of [lo,Math.round((hi+lo)/2),hi]) {
      add("line",{x1:40,x2:width,y1:y(n),y2:y(n)});
      add("text",{x:0,y:y(n)+4},n+"%");
    }
    add("path",{d:series.map((p,i)=>(i?"L":"M")+x(p)+" "+y(p.percent)).join(" ")});
    for (const p of series) add("circle",{cx:x(p),cy:y(p.percent),r:series.length<30?3:1.6,fill:"var(--magic)"});
  }
  if (world) {
    world.querySelector("details").addEventListener("toggle",plotWorld);
    window.addEventListener("resize",plotWorld);
  }

  function syncWorld(w) {
    const key = JSON.stringify(w);
    if (worldKey === key) return;
    worldKey = key;
    field("empty").hidden = !!w.born_at;
    world.querySelectorAll("[data-world-loaded]").forEach(el => el.hidden = !w.born_at);
    put(field("title"),w.born_at ? "Ciemność opanowała" : "Ciemność");
    put(field("value"),w.born_at ? w.percent+"% świata" : "—");
    if (!w.born_at) return;
    world.dataset.level = w.stale ? "stale" : w.percent>=94 ? "high" : w.percent>=90 ? "near" : "";
    world.querySelector("progress").value = w.percent;
    put(field("born"),dateTime(w.born_at));
    put(field("measured"),dateTime(w.measured_at));
    put(field("rateLabel"),w.estimated ? "Tempo od odrodzenia · szacunek" : "Tempo zmian");
    put(field("rate"),rate(w.rate));
    put(field("typical"),webDate(w.typical_from,false)+" – "+webDate(w.typical_to,false));
    put(field("note"),w.note);
    for (const t of w.targets) {
      put(world.querySelector('[data-target="'+t.percent+'"]'),t.at ? webDate(t.at,true) : t.label);
    }
    put(field("stats"),"Pomiary w cyklu: "+w.count+"  ·  maksimum: "+w.peak+
      "%  ·  pomiary w obliczeniach: "+w.trend_count+"  ·  okres: "+worldUptime(w.span));
    series = w.chart || [];
    put(field("first"),series.length ? dateTime(series[0].at)+" · "+series[0].percent+"%" : "");
    put(field("last"),series.length>1 ? dateTime(w.measured_at)+" · "+w.percent+"%" : "");
    plotWorld();
    const history = w.history || [];
    field("noHistory").hidden = history.length>0;
    field("history").hidden = !history.length;
    const tbody = field("history").querySelector("tbody");
    tbody.replaceChildren();
    for (const c of history) {
      const row = tbody.insertRow();
      [dateTime(c.born_at),dateTime(c.end_at),dateTime(c.last_at),c.peak+"%",rate(c.rate),c.count]
        .forEach(value => row.insertCell().textContent = value);
    }
  }

  function synchronize(v, started, received) {
    const card = cards.get(v.domain);
    if (!card) return;
    card.model = sample(v, started, received);
    if (world && v.world) syncWorld(v.world);
    const el = card.el;
    put(el.querySelector("[data-sync]"), v.checked_at ?
      "Ostatni pomiar: " + dateTime(v.checked_at) +
      (v.status === "approximate" && v.uncertainty_seconds > 0 ? " · do " + v.uncertainty_seconds + " s RL" : "") +
      (v.sync_source === "gmcp" ? " · kotwica GMCP" : v.sync_source === "czas" ? " · kotwica czas" : "") :
      "Ostatni pomiar: brak");
    put(el.querySelector("[data-edge]"), v.gmcp_at ?
      "Ostatnie GMCP: " + (v.gmcp_kind === "dawn" ? "jasno" : "ciemno") +
      " · " + dateTime(v.gmcp_at) : "");
    put(el.querySelector("[data-note]"), v.note || "");
    const st=v.stats||{};
    const num=k=>Number(st[k])||0;
    put(el.querySelector("[data-stats-since]"),st.since ? "Od "+dateTime(st.since) : "Jeszcze nie zebrano pomiarów");
    const stat=(key,text)=>put(el.querySelector('[data-stat="'+key+'"]'),String(text));
    stat("observations",[num("observations"),num("dates"),num("gmcp")].join(" / "));
    stat("accepted",[num("accepted"),num("duplicates")].join(" / "));
    stat("rejected",[num("pending"),num("rejected")].join(" / "));
    stat("conflicts",num("conflicts")+" / "+num("recalibrations"));
    stat("mismatches",num("hour_mismatch")+" / "+num("date_mismatch"));
    stat("holiday-ambiguity",num("holiday_ambiguity"));
    stat("locks",[num("dawn_locks"),num("dusk_locks")].join(" / "));
    stat("last-lock",st.last_lock_at?dateTime(st.last_lock_at):"—");
    stat("corrections",num("corrections"));
    stat("drift",num("corrections") ? (num("last_correction_seconds")>=0?"+":"")+num("last_correction_seconds")+
      " / "+num("mean_abs_correction_seconds").toFixed(1)+" / "+num("max_abs_correction_seconds")+" s RL":"—");
    // Rows change only on synchronization, never on a clock tick.
    const tbody = el.querySelector("[data-events]");
    const events = v.events || [];
    const key = JSON.stringify(events.map(e => [e.name,e.date,e.local,e.start,e.end]));
    if (card.key !== key) {
      card.key = key;
      card.rows = [];
      tbody.replaceChildren();
      if (!events.length) {
        const td = tbody.insertRow().insertCell();
        td.colSpan = 4;
        td.textContent = "Oczekiwanie na synchronizację";
      }
      events.forEach(e => {
        const tr = tbody.insertRow();
        [e.name,e.date,e.local].forEach(t => tr.insertCell().textContent = t);
        card.rows.push({tr, cell:tr.insertCell(), event:e});
      });
    }
  }
  function tick() {
    const now = performance.now();
    for (const card of cards.values()) {
      if (!card.model) continue;
      const c = clock(card.model, now), el = card.el;
      const w = card.model.view.world;
      if (world && w && w.born_at) put(field("uptime"),worldUptime(c.serverTime-w.born_at));
      put(el.querySelector("[data-clock]"), c.hour);
      put(el.querySelector("[data-date]"), c.date+(card.model.view.date_uncertain ? " (?)" : ""));
      const lockAge=Number(card.model.view.lock_uptime_seconds)||0;
      put(el.querySelector('[data-stat="lock-uptime"]'), (c.status==="locked"||c.status==="holdover") ? solarRemaining(lockAge+Math.max(0,c.serverTime-card.model.view.server_now)) : "—");
      const status = el.querySelector("[data-status]");
      put(status, labels[c.status] || c.status);
      status.className = "pill " + (c.status === "locked" ? "ok" : "warn");
      const sun=solarAt(card.model,now);
      put(el.querySelector("[data-daylight]"),daylightAt(card.model,now,sun));
      put(el.querySelector("[data-season]"),sun?.season||"");
      for(const kind of ["light","dark","dawn","dusk"]){
        const cell=el.querySelector('[data-solar="'+kind+'"]'), e=sun&&sun[kind];
        put(cell.querySelector("[data-solar-hour]"),e?e.hour+" IG":"--:--");
        put(cell.querySelector("[data-solar-date]"),e?e.date+" · "+dateTime(e.at)+" RL":"Brak danych");
        put(cell.querySelector("[data-solar-left]"),e?"za "+solarRemaining(e.left):"");
      }
      for (const row of card.rows) {
        const state = eventState(row.event, c.serverTime);
        row.tr.classList.toggle("active", state.active);
        put(row.cell, state.text);
      }
    }
  }

  let syncing = false, retry;
  async function refresh() {
    if (syncing) return;
    syncing = true;
    clearTimeout(retry);
    button.disabled = true;
    const started = performance.now();
    const controller = new AbortController();
    const abort = setTimeout(() => controller.abort(), 8000);
    try {
      const r = await fetch("/calendar/status", {cache:"no-store",redirect:"error",
        credentials:"same-origin",signal:controller.signal});
      if (!r.ok) throw Error("HTTP " + r.status);
      const data = await r.json();
      const received = performance.now();
      if (!Array.isArray(data)) throw Error("Invalid calendar");
      data.forEach(v => synchronize(v, started, received));
      tick();
      err.textContent = "";
    } catch (e) {
      err.textContent = "Nie udało się zsynchronizować z serwerem. Zegar kontynuuje lokalnie z ostatniej kotwicy.";
    } finally {
      clearTimeout(abort);
      syncing = false;
      button.disabled = false;
      retry = setTimeout(refresh,10000);
    }
  }
  button.addEventListener("click", refresh);
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) {tick();refresh();}
  });
  // Initial data comes from the authenticated HTML response, so even if
  // the immediate re-sync fails the page can continue from this sample.
  try {
    const initial = JSON.parse(main.dataset.calendarInitial);
    const nav = performance.getEntriesByType("navigation")[0];
    const received = nav && nav.responseStart > 0 ? nav.responseStart : performance.now();
    initial.forEach(v => synchronize(v, received, received));
    tick();
  } catch (_) { /* The immediate sync will supply a valid sample. */ }
  setInterval(tick,250);
  refresh();
})();
