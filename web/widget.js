const nodes = Object.fromEntries([...document.querySelectorAll("[id]")].map((n) => [n.id, n]));
const $ = (id) => nodes[id];
const usd = (v) => "US$ " + (v || 0).toLocaleString("pt-BR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const tok = (n) => {
  n = n || 0;
  if (n >= 1e9) return (n / 1e9).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " bi";
  if (n >= 1e6) return (n / 1e6).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " mi";
  return Math.round(n / 1000).toLocaleString("pt-BR") + " mil";
};
const thousands = (n) => n >= 1e6 ? (n / 1e6).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " mi" : Math.round(n / 1000) + " mil";
const hhmm = (ts) => new Date(ts * 1000).toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" });
const ITEMS_KEY = "tokenscope-widget-items";
const DEFAULT_ITEMS = ["five", "week", "today"];
if (new URLSearchParams(location.search).has("launch")) {
  const w = window.open("/widget.html?app=1", "tokenscope-widget", "popup,width=300,height=320");
  if (w) window.close();
}
const popup = !window.menubar.visible || new URLSearchParams(location.search).has("app");
const PIN_KEY = "tokenscope-widget-pin";
let pipWindow = null;
let native = false;

document.documentElement.dataset.theme = localStorage.getItem("tokenscope-theme") || "dracula";

/** Returns the items the user chose to show. */
function items() {
  try {
    const v = JSON.parse(localStorage.getItem(ITEMS_KEY));
    if (Array.isArray(v)) return v;
  } catch {}
  return DEFAULT_ITEMS;
}

/** Describes a reset time: the hour when it is today, otherwise the weekday and hour. */
function whenReset(ts) {
  const d = new Date(ts * 1000);
  if (d.toDateString() === new Date().toDateString()) return "hoje às " + hhmm(ts);
  return d.toLocaleDateString("pt-BR", { weekday: "short" }).replace(".", "") + " às " + hhmm(ts);
}

/** Paints a meter by level so the percentage text and the color tell the same thing. */
function meter(bar, pct) {
  bar.style.width = Math.min(100, Math.max(0, pct)).toFixed(1) + "%";
  bar.parentElement.classList.toggle("warn", pct >= 70 && pct < 90);
  bar.parentElement.classList.toggle("crit", pct >= 90);
}

/** Reports whether the user chose dollars instead of tokens. */
function inCost() { return items().includes("cost"); }

/** Shows the session name when it is known and a session item is on. */
function showSessionName() {
  const on = new Set(items());
  $("sessionName").hidden = (!on.has("session") && !on.has("context")) || !$("sessionName").textContent;
}

/** Shows only the chosen items and fits a popup window to the content. */
function applyItems() {
  const on = new Set(items());
  for (const el of document.querySelectorAll("[data-item]")) el.hidden = !on.has(el.dataset.item);
  $("limitsBox").hidden = !on.has("five") && !on.has("week");
  showSessionName();
  fit();
}

/** Reports whether the user wants the widget kept above other windows. */
function pinned() { return localStorage.getItem(PIN_KEY) !== "0"; }

/** Shows the pin button state when the service manages the window. */
function paintPin() {
  if (!native) return;
  const on = pinned();
  $("pin").hidden = false;
  $("pin").classList.toggle("on", on);
  $("pin").setAttribute("aria-pressed", String(on));
  $("pin").title = on ? "Fixado por cima das outras janelas: clique para soltar" : "Fixar por cima das outras janelas";
}

/** Asks the service to size the window to the widget and keep it on top; sizes go in CSS pixels, current and wanted. */
function place() {
  const cw = window.outerWidth, ch = window.outerHeight;
  const dw = 300 + (cw - window.innerWidth);
  const dh = $("card").offsetHeight + (ch - window.innerHeight);
  fetch(`/api/widget?place=1&dw=${dw}&dh=${dh}&cw=${cw}&ch=${ch}&pin=${pinned() ? 1 : 0}`, { method: "POST" }).catch(() => {});
}

/** Resizes a popup, app or pinned window to the height of the widget. */
function fit() {
  requestAnimationFrame(() => {
    if (native && !pipWindow) { place(); return; }
    const target = pipWindow || (popup ? window : null);
    if (!target) return;
    const h = $("card").scrollHeight + (target.outerHeight - target.innerHeight);
    const w = pipWindow ? target.outerWidth : 300 + (target.outerWidth - target.innerWidth);
    if (Math.abs(target.outerHeight - h) > 4 || Math.abs(target.outerWidth - w) > 4) {
      try { target.resizeTo(w, h); } catch {}
    }
  });
}

/** Fills the widget with the plan limits, today's cost and the most recent session. */
function render(live) {
  if (live.native && !native) {
    native = true;
    paintPin();
  }
  const lim = live.limits || {};
  const five = lim.five_hour, week = lim.seven_day;
  $("noLimits").hidden = !!(five || week);
  if (five) {
    $("fivePct").textContent = Math.round(five.pct) + "%";
    meter($("fiveBar"), five.pct);
    $("fiveSub").textContent = five.eta ? `Nesse ritmo estoura às ${hhmm(five.eta)} · reinicia às ${hhmm(five.resets_at)}` : `Reinicia às ${hhmm(five.resets_at)}`;
    $("fiveSub").classList.toggle("alert", !!five.eta);
  } else {
    $("fivePct").textContent = "--";
    meter($("fiveBar"), 0);
    $("fiveSub").textContent = "";
  }
  if (week) {
    $("weekPct").textContent = Math.round(week.pct) + "%";
    meter($("weekBar"), week.pct);
    $("weekSub").textContent = `Reinicia ${whenReset(week.resets_at)}`;
  } else {
    $("weekPct").textContent = "--";
    meter($("weekBar"), 0);
    $("weekSub").textContent = "";
  }
  $("todayLabel").textContent = inCost() ? "Gasto hoje" : "Tokens hoje";
  $("todayVal").textContent = inCost() ? usd(live.today) : tok(live.today_tokens);
  const s = live.session;
  if (s) {
    $("project").textContent = String(s.project || "").split(/[\\/]/).filter(Boolean).pop() || "Sessão atual";
    $("project").title = s.project || "";
    $("scost").textContent = inCost() ? usd(s.cost) : tok(s.tokens);
    const ctx = s.context || 0;
    const limit = ctx > 200000 ? 1000000 : 200000;
    $("ctx").textContent = `${thousands(ctx)} de ${thousands(limit)}`;
    meter($("ctxBar"), (ctx / limit) * 100);
    const comp = s.compactions ? ` · compactada ${s.compactions}x` : "";
    const name = String(s.title || "").replace(/\s+/g, " ").trim() + (s.title ? comp : "");
    $("sessionName").textContent = name;
    $("sessionName").title = name;
  } else {
    $("sessionName").textContent = "";
    $("project").textContent = "Nenhuma sessão ainda";
    $("scost").textContent = "";
    $("ctx").textContent = "--";
    meter($("ctxBar"), 0);
  }
  showSessionName();
  $("status").textContent = "Atualizado às " + new Date().toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" });
  fit();
}

/** Shows that the local service is not answering. */
function renderOffline() {
  $("status").textContent = "Serviço parado: abra o Claude Code ou rode tokenscope start";
  fit();
}

/** Reads new log lines and refreshes the numbers. */
async function refresh() {
  try {
    await fetch("/api/scan", { method: "POST" }).catch(() => {});
    const res = await fetch("/api/live?w=1", { cache: "no-store" });
    if (!res.ok) throw new Error(res.status);
    render(await res.json());
  } catch {
    renderOffline();
  }
}

/** Opens the settings form with the current choices marked. */
function openSettings() {
  const on = new Set(items());
  for (const input of $("settings").querySelectorAll("input")) input.checked = on.has(input.name);
  $("view").hidden = true;
  $("settings").hidden = false;
  fit();
}

$("settings").addEventListener("submit", (e) => {
  e.preventDefault();
  const chosen = [...$("settings").querySelectorAll("input")].filter((i) => i.checked).map((i) => i.name);
  localStorage.setItem(ITEMS_KEY, JSON.stringify(chosen));
  $("settings").hidden = true;
  $("view").hidden = false;
  applyItems();
  refresh();
});
$("gear").addEventListener("click", () => ($("settings").hidden ? openSettings() : $("settings").requestSubmit()));
$("limitsBox").addEventListener("click", () => window.open(location.origin + "/#limits", "_blank"));
$("openPanel").addEventListener("click", () => window.open(location.origin + "/", "_blank"));

/** Moves the widget into an always-on-top Picture-in-Picture window. */
async function pin() {
  const card = $("card");
  pipWindow = await documentPictureInPicture.requestWindow({ width: Math.max(260, card.offsetWidth), height: card.scrollHeight + 8 });
  for (const link of document.querySelectorAll('link[rel="stylesheet"]')) {
    const copy = pipWindow.document.createElement("link");
    copy.rel = "stylesheet";
    copy.href = link.href;
    pipWindow.document.head.append(copy);
  }
  pipWindow.document.documentElement.dataset.theme = document.documentElement.dataset.theme;
  pipWindow.document.title = "tokenscope";
  pipWindow.document.body.append(card);
  $("pin").hidden = true;
  $("note").hidden = false;
  pipWindow.addEventListener("pagehide", () => {
    pipWindow = null;
    document.body.prepend(card);
    $("pin").hidden = false;
    $("note").hidden = true;
    fit();
  });
}

$("pin").addEventListener("click", () => {
  if (native) {
    localStorage.setItem(PIN_KEY, pinned() ? "0" : "1");
    paintPin();
    place();
    return;
  }
  pin().catch(() => {});
});
if ("documentPictureInPicture" in window) $("pin").hidden = false;

window.addEventListener("storage", (e) => {
  if (e.key === "tokenscope-theme") {
    document.documentElement.dataset.theme = e.newValue || "dracula";
    if (pipWindow) pipWindow.document.documentElement.dataset.theme = document.documentElement.dataset.theme;
  }
  if (e.key === ITEMS_KEY) { applyItems(); refresh(); }
});

window.addEventListener("pagehide", () => navigator.sendBeacon("/api/widget"));

let resizeTimer;
window.addEventListener("resize", () => { clearTimeout(resizeTimer); resizeTimer = setTimeout(fit, 250); });

applyItems();
refresh();
setInterval(refresh, 30000);
