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
  if (typeof module === "object" && module.exports) {
    module.exports = {sample, clock, eventState, solarAt, solarRemaining, daylightAt};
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

  function synchronize(v, started, received) {
    const card = cards.get(v.domain);
    if (!card) return;
    card.model = sample(v, started, received);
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
