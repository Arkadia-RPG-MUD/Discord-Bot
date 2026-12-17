// Public, read-only snapshot. Calendar permissions and the detailed status stay private.
(function () {
  "use strict";
  const pad = n => String(n).padStart(2, "0");
  function age(seconds) {
    const s = Math.max(0, Math.floor(seconds)), days = Math.floor(s/86400);
    const prefix = days ? days+(days===1 ? " dzień " : " dni ") : "";
    return prefix+[Math.floor(s/3600)%24,Math.floor(s/60)%60,s%60].map(pad).join(":");
  }
  function clock(region, elapsed) {
    if (!region.hour) return ["--:--", "Brak synchronizacji"];
    // The server phase is in real seconds, 2 s per game minute. A snapshot
    // includes tomorrow's label for a seamless midnight and year rollover.
    const minute = Math.floor((region.day_second + elapsed)/2);
    const day = Math.floor(minute/1440);
    const date = day === 0 ? region.date : day === 1 ? region.tomorrow : "Data nieaktualna";
    return [(region.approx ? "≈ " : "")+pad(Math.floor(minute/60)%24)+":"+pad(minute%60),date];
  }
  if (typeof module === "object" && module.exports) {
    module.exports = {clock,age};
    return;
  }
  if (window.arkadiaWorldReady) return;
  let bar, snapshot, sampledAt, refreshing = false, retry, sequence = 0;
  const put = (el,text) => {if (el.textContent !== text) el.textContent = text;};
  const get = selector => bar.querySelector(selector);
  function update(data, received, rtt) {
    snapshot = data;
    sampledAt = received-Math.max(0,rtt)/2;
    const available = !!data.born_at;
    put(get("[data-restart]"),data.restart || "—");
    put(get("[data-dark-label]"),available ? "Ciemność opanowała" : "Ciemność");
    put(get("[data-darkness]"),available ? data.darkness+"% świata" : "Brak pomiaru");
    put(get("[data-reading]"),available ? (data.stale ? "Nieaktualny pomiar " : "Pomiar ")+data.reading : "");
    const progress = get("progress");
    progress.hidden = !available;
    progress.value = data.darkness;
    bar.dataset.state = data.stale ? "stale" : data.darkness>=94 ? "high" : data.darkness>=90 ? "near" : "";
    put(get("[data-window]"),data.window);
    put(get("[data-basis]"),data.basis);
    get(".ws-offline").hidden = true;
  }
  function tick() {
    // Inline form saves replace <main>. Rebind without creating extra timers.
    const target = document.querySelector("[data-world-strip]");
    if (!target || document.hidden) return;
    if (bar !== target) {
      bar = target;
      sequence++;
      const nav = performance.getEntriesByType("navigation")[0];
      const at = !snapshot && nav && nav.responseStart > 0 ? nav.responseStart : performance.now();
      update(JSON.parse(bar.dataset.worldStrip),at,0);
    }
    const now = Math.floor((snapshot.now_ms+Math.max(0,performance.now()-sampledAt))/1000);
    const elapsed = now-Math.floor(snapshot.now_ms/1000);
    put(get("[data-age]"),snapshot.born_at ? age(now-snapshot.born_at) : "—");
    snapshot.clocks.forEach((region,i) => {
      const area = get('[data-region="'+i+'"]');
      const [time,date] = clock(region,elapsed);
      put(area.querySelector("[data-time]"),time);
      put(area.querySelector("[data-date]"),date);
    });
  }
  async function refresh() {
    clearTimeout(retry);
    if (document.hidden || refreshing || !bar) return;
    refreshing = true;
    const abort = new AbortController();
    const timeout = setTimeout(()=>abort.abort(),8000);
    const start = performance.now(), generation = sequence;
    try {
      const res = await fetch("/ui/world.json",{signal:abort.signal,cache:"no-store",credentials:"omit",redirect:"error"});
      if (!res.ok) throw Error("HTTP "+res.status);
      const data = await res.json(), received = performance.now();
      if (generation !== sequence) return;
      if (!Number.isFinite(data.now_ms) || data.clocks?.length !== 2) throw Error("Invalid world status");
      update(data,received,received-start);
      tick();
    } catch (_) {
      if (generation === sequence) get(".ws-offline").hidden = false;
    } finally {
      clearTimeout(timeout);
      refreshing = false;
      retry = setTimeout(refresh,30000);
    }
  }
  if (!document.querySelector("[data-world-strip]")) return;
  window.arkadiaWorldReady = true;
  tick();
  setInterval(tick,500);
  retry = setTimeout(refresh,30000);
  document.addEventListener("visibilitychange",()=>{if (!document.hidden) {tick();refresh();}});
  document.addEventListener("arkadia-world-changed",refresh);
  window.addEventListener("pageshow",e=>{if(e.persisted) refresh();});
})();
