(() => {
  "use strict";
  const plain = s => s.trim().toLowerCase().replace(/ł/g,"l").normalize("NFD").replace(/[\u0300-\u036f]/g,"");
  function minutes(checked, other) {
    const values = new Set(checked);
    if (other.trim()) {
      for (const raw of other.split(",")) {
        const value = raw.trim();
        if (!/^\d{1,5}$/.test(value) || Number(value) > 10080) return null;
        values.add(Number(value));
      }
    }
    return values.size <= 12 ? [...values].sort((a,b) => a-b) : null;
  }
  function nextNotice(starts, leads, now, quiet) {
    let next = Infinity, skipped = false;
    for (const start of starts) {
      for (const lead of leads) {
        const at = start - lead*60;
        if (at < now || at >= next) continue;
        if (quiet(at)) skipped = true;
        else next = at;
      }
    }
    return Number.isFinite(next) ? next : skipped ? "quiet" : null;
  }
  if (typeof module === "object" && module.exports) {
    module.exports = {minutes, nextNotice, plain};
    return;
  }
  const form = document.getElementById("holidays");
  if (!form) return;
  const find = sel => form.querySelector(sel);
  const items = [...form.querySelectorAll(".event")].map(row => ({
    row, id:row.dataset.id, name:row.querySelector("h3").textContent,
    domain:row.closest(".group").dataset.domain,
    starts:row.dataset.starts.split(" ").filter(Boolean).map(Number),
    options:[...row.querySelectorAll(".timings input")],
    extra:row.querySelector(".extras input"), clear:row.querySelector(".clear"),
    plan:row.querySelector(".plan")
  }));
  const search = find("#find-event"), enabled = find("#enabled-only"), here = find("[name=here]");
  const submit = find("[type=submit]"), reset = find("[type=reset]"), feedback = find("#feedback");
  const filters = [...form.querySelectorAll("[data-filter-domain]")];
  const zone = form.dataset.zone, ready = form.dataset.ready === "yes";
  const t0 = Number(form.dataset.now), sampled = performance.now();
  const a = Number(form.dataset.quietStart), b = Number(form.dataset.quietEnd);
  const wall = new Intl.DateTimeFormat("pl-PL",{timeZone:zone,hour:"2-digit",minute:"2-digit",hourCycle:"h23"});
  const stamp = new Intl.DateTimeFormat("pl-PL",{timeZone:zone,day:"2-digit",month:"2-digit",hour:"2-digit",minute:"2-digit",hourCycle:"h23"});
  const quiet = at => {
    if (a === b) return false;
    const [h,m] = wall.format(at*1000).split(":").map(Number), minute = 60*h+m;
    return a < b ? minute >= a && minute < b : minute >= a || minute < b;
  };
  let domain = "", dirty = false, saving = false;
  function message(text, type) {
    feedback.textContent = text;
    feedback.dataset.type = type;
  }
  function filter() {
    const q = plain(search.value).replace("savoine","saovine");
    filters.forEach(x => x.setAttribute("aria-pressed", String(domain===x.dataset.filterDomain)));
    for (const item of items) {
      item.row.hidden = (!!domain && item.domain!==domain) || !plain(item.name).includes(q) ||
        (enabled.checked && !item.active && !item.invalid && item.extra!==document.activeElement);
    }
    for (const group of form.querySelectorAll(".group")) group.hidden = !group.querySelector(".event:not([hidden])");
    find("#no-results").hidden = items.some(x=>!x.row.hidden);
  }
  function render() {
    const now = t0+Math.floor((performance.now()-sampled)/1000);
    dirty = here.checked !== here.defaultChecked;
    let count = 0;
    for (const item of items) {
      const {row,options,extra,clear,plan,starts} = item;
      const leads = minutes(options.filter(x=>x.checked).map(x=>Number(x.value)), extra.value);
      item.invalid = leads === null;
      item.active = !!leads?.length;
      if (item.active) count++;
      if (options.some(x=>x.checked!==x.defaultChecked) || extra.value!==extra.defaultValue) dirty = true;
      row.classList.toggle("active", item.active);
      clear.hidden = !item.active && !item.invalid;
      extra.setAttribute("aria-invalid",String(item.invalid));
      let label = "";
      if (item.invalid) label = "Do 12 terminów od 0 do 10 080 min";
      else if (item.active && ready && starts.length) {
        const at = nextNotice(starts, leads, now, quiet);
        label = at==="quiet" ? "Terminy w ciszy nocnej" : at ? "Alarm " + stamp.format(at*1000) : "Brak kolejnego terminu";
      } else if (item.active) label = ready ? "Oczekuje na termin" : "Wysyłka wyłączona";
      if (plan.textContent !== label) plan.textContent = label;
    }
    find("#selected").textContent = count;
    submit.disabled = reset.disabled = !dirty || saving;
    filter();
  }
  function edited() {
    render();
    message(dirty?"Niezapisane zmiany":"", "dirty");
  }
  for (const button of filters) button.addEventListener("click", () => {domain=button.dataset.filterDomain;filter();});
  search.addEventListener("keydown", e => {
    if (e.key==="Enter") e.preventDefault();
  });
  for (const item of items) {
    item.extra.addEventListener("blur", filter);
    item.clear.addEventListener("click", () => {
      item.options.forEach(box=>box.checked=false);
      item.extra.value = "";
      edited();
    });
  }
  form.addEventListener("input", e => {
    if (e.target===search || e.target===enabled) filter();
    else edited();
  });
  form.addEventListener("reset", () => {
    search.defaultValue = search.value;
    enabled.defaultChecked = enabled.checked;
    queueMicrotask(() => {render();message("Cofnięto zmiany","ok");});
  });
  window.addEventListener("beforeunload", e => {
    if (dirty) {e.preventDefault();e.returnValue="";}
  });
  form.addEventListener("submit", async e => {
    e.preventDefault();
    if (saving || !dirty) return;
    const bad = items.find(x=>x.invalid);
    if (bad) {
      domain = ""; search.value = ""; enabled.checked = false; filter();
      message(bad.name+" — podaj do 12 terminów od 0 do 10 080 min, oddzielonych przecinkami.","error");
      bad.extra.focus();
      return;
    }
    const body = new URLSearchParams(new FormData(form));
    saving = true;
    const controls = [...form.elements].filter(x=>x.matches("input,button"));
    controls.forEach(x=>x.disabled=true);
    message("Zapisywanie…","");
    try {
      const res = await fetch(form.getAttribute("action"),{method:"POST",headers:{"X-Arkadia-Live":"1"},body});
      if (res.redirected) {dirty=false;location.assign(res.url);return;}
      if (!res.ok) {message((await res.text()).trim().slice(0,240),"error");return;}
      const data = await res.json();
      const version = find("[name=revision]");
      version.value = version.defaultValue = String(data.revision);
      here.checked = here.defaultChecked = data.here;
      for (const item of items) {
        const selected = new Set(data.minutes[item.id] || []);
        for (const box of item.options) box.checked = box.defaultChecked = selected.delete(Number(box.value));
        item.extra.value = item.extra.defaultValue = [...selected].join(", ");
      }
      message("Zapisano ustawienia","ok");
    } catch { message("Nie potwierdzono zapisu. Sprawdź połączenie.","error"); }
    finally {
      saving = false;
      controls.forEach(x=>x.disabled=false);
      render();
    }
  });
  form.classList.add("enhanced");
  render();
})();
