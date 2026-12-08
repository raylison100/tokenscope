const state = { days: 30, source: "", project: "" };
const SERIES = [
  { key: "cost_cr", tok: "cache_read", label: "Leitura de cache", color: "var(--series-1)" },
  { key: "cost_cw", tok: "cache_write", label: "Escrita de cache", color: "var(--series-2)" },
  { key: "cost_in", tok: "input", label: "Entrada", color: "var(--series-3)" },
  { key: "cost_out", tok: "output", label: "Saída", color: "var(--series-4)" },
];
const WEEKDAYS = ["Dom", "Seg", "Ter", "Qua", "Qui", "Sex", "Sáb"];
const $ = (id) => document.getElementById(id);
const nf = new Intl.NumberFormat("pt-BR");
const usd = (v) => "US$ " + (v || 0).toLocaleString("pt-BR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

function tokens(v) {
  v = v || 0;
  if (v >= 1e9) return (v / 1e9).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " bi";
  if (v >= 1e6) return (v / 1e6).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " mi";
  if (v >= 1e3) return (v / 1e3).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " mil";
  return nf.format(Math.round(v));
}

function localDay(d) {
  const p = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

function query() {
  const q = new URLSearchParams();
  if (state.days > 0) {
    const d = new Date();
    d.setDate(d.getDate() - state.days + 1);
    q.set("from", localDay(d));
  }
  if (state.source) q.set("source", state.source);
  if (state.project) q.set("project", state.project);
  return q.toString();
}

async function getJSON(url, opts) {
  const r = await fetch(url, opts);
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

const tip = $("tip");
function showTip(ev, html) {
  tip.innerHTML = html;
  tip.hidden = false;
  const pad = 14;
  const w = tip.offsetWidth, h = tip.offsetHeight;
  let x = ev.clientX + pad, y = ev.clientY + pad;
  if (x + w > innerWidth - 8) x = ev.clientX - w - pad;
  if (y + h > innerHeight - 8) y = ev.clientY - h - pad;
  tip.style.left = x + "px";
  tip.style.top = y + "px";
}
function hideTip() { tip.hidden = true; }
function bindTip(el, html) {
  el.addEventListener("mousemove", (e) => showTip(e, html));
  el.addEventListener("mouseleave", hideTip);
}

function tipRows(rows) {
  return rows.map(([k, v, color]) =>
    `<div class="row"><span>${color ? `<span class="sw" style="background:${color}"></span>` : ""}${esc(k)}</span><span>${esc(v)}</span></div>`).join("");
}

async function loadFilters() {
  const f = await getJSON("/api/filters");
  const fill = (sel, items, key, label) => {
    const cur = sel.value;
    sel.length = 1;
    for (const it of items) {
      const o = document.createElement("option");
      o.value = it[key];
      o.textContent = label(it);
      sel.appendChild(o);
    }
    sel.value = cur;
  };
  fill($("source"), f.sources, "source", (s) => `${s.source} (${nf.format(s.messages)} respostas)`);
  fill($("project"), f.projects, "project", (p) => `${shortPath(p.project)}  ·  ${usd(p.cost)}`);
  $("lastScan").textContent = f.last_scan ? "Última leitura: " + new Date(f.last_scan).toLocaleTimeString("pt-BR") : "Ainda lendo os logs...";
}

function toolName(t) {
  if (!t.startsWith("mcp__")) return t;
  const rest = t.slice(5).replace(/^plugin_[^_]+_/, "");
  return rest.replace("__", ": ");
}

function shortPath(p) {
  const parts = String(p).split("/").filter(Boolean);
  return parts.length <= 2 ? p : parts.slice(-2).join("/");
}

function renderKpis(t) {
  const total = (t.input || 0) + (t.output || 0) + (t.cache_write || 0) + (t.cache_read || 0);
  const cacheShare = total ? (t.cache_read / total) * 100 : 0;
  const items = [
    ["Custo estimado", usd(t.cost), "preço de tabela da API"],
    ["Tokens processados", tokens(total), `${nf.format(t.messages || 0)} respostas do modelo`],
    ["Gerados pelo modelo", tokens(t.output), "tokens de saída, raciocínio incluso"],
    ["Vieram do cache", cacheShare.toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + "%", "dos tokens processados"],
    ["Sessões", nf.format(t.sessions || 0), "conversas com o Claude"],
    ["Contexto médio", tokens(t.avg_context), "tokens enviados por resposta"],
  ];
  $("kpis").innerHTML = items.map(([l, v, h]) =>
    `<div class="kpi"><div class="label">${l}</div><div class="value">${v}</div><div class="hint">${h}</div></div>`).join("");
}

function renderLegend(t) {
  $("legend").innerHTML = SERIES.map((s) =>
    `<span class="item"><span class="sw" style="background:${s.color}"></span>${s.label} <span class="v">${usd(t[s.key])} · ${tokens(t[s.tok])}</span></span>`).join("");
}

function niceMax(v) {
  if (v <= 0) return 1;
  const exp = Math.pow(10, Math.floor(Math.log10(v)));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * exp >= v) return m * exp;
  return 10 * exp;
}

function fillDays(daily) {
  if (!daily.length) return [];
  const map = new Map(daily.map((d) => [d.day, d]));
  const out = [];
  const start = new Date(daily[0].day + "T12:00:00");
  const end = new Date(daily[daily.length - 1].day + "T12:00:00");
  if (state.days > 0) {
    const s = new Date(); s.setHours(12); s.setDate(s.getDate() - state.days + 1);
    if (s < start) start.setTime(s.getTime());
    const e = new Date(); e.setHours(12);
    if (e > end) end.setTime(e.getTime());
  }
  for (let d = new Date(start); d <= end; d.setDate(d.getDate() + 1)) {
    const k = localDay(d);
    out.push(map.get(k) || { day: k });
  }
  return out;
}

function renderDaily(daily) {
  const el = $("daily");
  const days = fillDays(daily);
  if (!days.length) { el.innerHTML = `<div class="empty">Sem uso no período.</div>`; return; }
  const W = Math.max(el.clientWidth, 320), H = 260;
  const m = { t: 10, r: 8, b: 26, l: 64 };
  const iw = W - m.l - m.r, ih = H - m.t - m.b;
  const max = niceMax(Math.max(...days.map((d) => d.cost || 0)));
  const step = iw / days.length;
  const bw = Math.max(2, Math.min(28, step * 0.7));
  const y = (v) => m.t + ih - (v / max) * ih;
  let svg = `<svg width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="Custo por dia">`;
  for (let i = 0; i <= 4; i++) {
    const v = (max / 4) * i, yy = y(v);
    svg += `<line class="gridline" x1="${m.l}" x2="${W - m.r}" y1="${yy}" y2="${yy}"/>`;
    svg += `<text class="axis" x="${m.l - 8}" y="${yy + 4}" text-anchor="end">${usd(v).replace(",00", "")}</text>`;
  }
  const every = Math.ceil(days.length / Math.max(1, Math.floor(iw / 64)));
  days.forEach((d, i) => {
    const x = m.l + i * step + (step - bw) / 2;
    let acc = 0;
    const segs = SERIES.filter((s) => (d[s.key] || 0) > 0);
    segs.forEach((s, j) => {
      const v = d[s.key];
      const y0 = y(acc), y1 = y(acc + v);
      acc += v;
      const h = Math.max(0, y0 - y1 - (j < segs.length - 1 ? 2 : 0));
      if (h <= 0) return;
      const top = j === segs.length - 1;
      const r = top ? Math.min(4, bw / 2, h) : 0;
      svg += top
        ? `<path d="M${x},${y0} V${y1 + r} Q${x},${y1} ${x + r},${y1} H${x + bw - r} Q${x + bw},${y1} ${x + bw},${y1 + r} V${y0} Z" fill="${s.color}"/>`
        : `<rect x="${x}" y="${y0 - h}" width="${bw}" height="${h}" fill="${s.color}"/>`;
    });
    if (i % every === 0) {
      const [yy, mm, dd] = d.day.split("-");
      svg += `<text class="axis" x="${x + bw / 2}" y="${H - 8}" text-anchor="middle">${dd}/${mm}</text>`;
    }
    svg += `<rect class="hit" data-i="${i}" x="${m.l + i * step}" y="${m.t}" width="${step}" height="${ih}"/>`;
  });
  svg += `</svg>`;
  el.innerHTML = svg;
  el.querySelectorAll(".hit").forEach((r) => {
    const d = days[+r.dataset.i];
    const [yy, mm, dd] = d.day.split("-");
    bindTip(r, `<b>${dd}/${mm}/${yy}: ${usd(d.cost)}</b>` +
      tipRows(SERIES.slice().reverse().map((s) => [s.label, `${usd(d[s.key])} · ${tokens(d[s.tok])}`, s.color])) +
      tipRows([["Respostas", nf.format(d.messages || 0)]]));
  });
  $("dailyTable").innerHTML = `<table><thead><tr><th>Dia</th>${SERIES.map((s) => `<th class="r">${s.label}</th>`).join("")}<th class="r">Total</th></tr></thead><tbody>` +
    days.filter((d) => d.cost).reverse().map((d) => `<tr><td>${d.day.split("-").reverse().join("/")}</td>${SERIES.map((s) => `<td class="r">${usd(d[s.key])}</td>`).join("")}<td class="r">${usd(d.cost)}</td></tr>`).join("") +
    `</tbody></table>`;
}

function renderBars(id, items, opt) {
  const el = $(id);
  if (!items || !items.length) { el.innerHTML = `<div class="empty">Nada no período.</div>`; return; }
  const max = Math.max(...items.map(opt.value)) || 1;
  el.innerHTML = `<div class="bars">` + items.map((it, i) =>
    `<div class="bar-row" data-i="${i}"><span class="name" title="${esc(opt.title ? opt.title(it) : opt.label(it))}">${esc(opt.label(it))}</span>` +
    `<span class="track"><span class="fill" style="display:block;width:${(opt.value(it) / max) * 100}%"></span></span>` +
    `<span class="val">${opt.fmt(it)}${opt.sub ? `<small>${opt.sub(it)}</small>` : ""}</span></div>`).join("") + `</div>`;
  if (opt.tip) el.querySelectorAll(".bar-row").forEach((r) => bindTip(r, opt.tip(items[+r.dataset.i])));
}

const costTip = (name, it) => `<b>${esc(name)}</b>` +
  tipRows(SERIES.slice().reverse().map((s) => [s.label, `${usd(it[s.key])} · ${tokens(it[s.tok])}`, s.color])) +
  tipRows([["Total", usd(it.cost)]]);

const ENTRY = { cli: "Terminal (CLI)", "claude-desktop": "App desktop", "claude-vscode": "VS Code", "sdk-ts": "Agent SDK (TS)", "sdk-py": "Agent SDK (Python)", "sdk-cli": "SDK via CLI" };

function renderHeatmap(cells) {
  const grid = Array.from({ length: 7 }, () => Array(24).fill(null));
  for (const c of cells) grid[c.weekday][c.hour] = c;
  const vals = cells.map((c) => c.cost).filter((v) => v > 0).sort((a, b) => a - b);
  const q = (p) => vals.length ? vals[Math.min(vals.length - 1, Math.floor(p * vals.length))] : 0;
  const cuts = [1, 2, 3, 4, 5, 6].map((i) => q(i / 7));
  const level = (v) => { let l = 1; for (const c of cuts) if (v > c) l++; return l; };
  let html = `<div class="heat"><span></span>` + Array.from({ length: 24 }, (_, h) => `<span class="h">${h % 3 === 0 ? h + "h" : ""}</span>`).join("");
  const order = [1, 2, 3, 4, 5, 6, 0];
  for (const wd of order) {
    html += `<span class="d">${WEEKDAYS[wd]}</span>`;
    for (let h = 0; h < 24; h++) {
      const c = grid[wd][h];
      const bg = c && c.cost > 0 ? `var(--seq-${level(c.cost)})` : "";
      html += `<span class="c" data-w="${wd}" data-h="${h}" ${bg ? `style="background:${bg}"` : ""}></span>`;
    }
  }
  html += `</div><div class="heat-scale">Menos ${[1, 2, 3, 4, 5, 6, 7].map((l) => `<span class="c" style="background:var(--seq-${l})"></span>`).join("")} Mais</div>`;
  const el = $("heatmap");
  el.innerHTML = html;
  el.querySelectorAll(".c[data-w]").forEach((n) => {
    const c = grid[+n.dataset.w][+n.dataset.h];
    bindTip(n, `<b>${WEEKDAYS[+n.dataset.w]}, ${n.dataset.h}h</b>` + tipRows([["Custo", usd(c?.cost)], ["Respostas", nf.format(c?.messages || 0)]]));
  });
}

function renderSessions(list) {
  if (!list.length) { $("sessions").innerHTML = `<div class="empty">Nada no período.</div>`; return; }
  const dt = (s) => new Date(s * 1000).toLocaleString("pt-BR", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" });
  $("sessions").innerHTML = `<table><thead><tr><th>Sessão</th><th>Projeto</th><th>Início</th><th class="r">Respostas</th><th class="r">Pico de contexto</th><th class="r">Custo</th></tr></thead><tbody>` +
    list.map((s) => `<tr><td><div class="prompt">${esc(s.prompt || "(sem texto inicial)")}</div><div class="meta">${esc(s.session_id.slice(0, 8))}${s.branch && s.branch !== "HEAD" ? " · " + esc(s.branch) : ""}</div></td>` +
      `<td title="${esc(s.project)}">${esc(shortPath(s.project))}</td><td>${dt(s.started)}</td><td class="r">${nf.format(s.messages)}</td>` +
      `<td class="r">${tokens(s.peak_context)}</td><td class="r">${usd(s.cost)}</td></tr>`).join("") + `</tbody></table>`;
}

let last = null;
async function load() {
  const o = await getJSON("/api/overview?" + query());
  last = o;
  const t = o.totals[0] || {};
  renderKpis(t);
  renderLegend(t);
  renderDaily(o.daily);
  renderBars("projects", o.projects, {
    label: (p) => shortPath(p.project), title: (p) => p.project, value: (p) => p.cost, fmt: (p) => usd(p.cost),
    sub: (p) => `${nf.format(p.sessions)} sessões`, tip: (p) => costTip(p.project, p),
  });
  renderBars("tools", o.tools, {
    label: (t) => toolName(t.tool), title: (t) => t.tool, value: (t) => t.result_chars, fmt: (t) => tokens(t.result_chars / 4),
    sub: (t) => `${nf.format(t.calls)} chamadas`,
    tip: (t) => `<b>${esc(t.tool)}</b>` + tipRows([["Chamadas", nf.format(t.calls)], ["Tokens devolvidos (estim.)", tokens(t.result_chars / 4)],
      ["Média por chamada", tokens(t.result_chars / 4 / t.calls)], ["Erros", nf.format(t.errors)]]),
  });
  renderBars("agents", o.agents, {
    label: (a) => a.agent, value: (a) => a.cost, fmt: (a) => usd(a.cost), sub: (a) => `${nf.format(a.messages)} respostas`, tip: (a) => costTip(a.agent, a),
  });
  renderBars("models", o.models, {
    label: (m) => m.model, value: (m) => m.cost, fmt: (m) => usd(m.cost), sub: (m) => `${nf.format(m.messages)} respostas`, tip: (m) => costTip(m.model, m),
  });
  renderBars("mcp", o.mcp, {
    label: (m) => m.server.replace(/^plugin_[^_]+_/, ""), title: (m) => m.server, value: (m) => m.result_chars, fmt: (m) => tokens(m.result_chars / 4), sub: (m) => `${nf.format(m.calls)} chamadas`,
  });
  renderBars("entrypoints", o.entrypoints, {
    label: (e) => ENTRY[e.entrypoint] || e.entrypoint, value: (e) => e.cost, fmt: (e) => usd(e.cost), tip: (e) => costTip(ENTRY[e.entrypoint] || e.entrypoint, e),
  });
  renderBars("skills", o.skills, { label: (s) => s.skill, value: (s) => s.calls, fmt: (s) => nf.format(s.calls) + " vezes" });
  renderHeatmap(o.heatmap);
  renderSessions(o.sessions);
}

async function refresh() {
  try { await loadFilters(); await load(); }
  catch (e) { $("kpis").innerHTML = `<div class="empty">Não consegui carregar os dados: ${esc(e.message)}</div>`; }
}

document.querySelectorAll(".seg button").forEach((b) => b.addEventListener("click", () => {
  document.querySelectorAll(".seg button").forEach((x) => x.classList.toggle("on", x === b));
  state.days = +b.dataset.days;
  load();
}));
$("source").addEventListener("change", (e) => { state.source = e.target.value; load(); });
$("project").addEventListener("change", (e) => { state.project = e.target.value; load(); });
$("scanBtn").addEventListener("click", async () => {
  const b = $("scanBtn");
  b.disabled = true; b.textContent = "Lendo...";
  try { await getJSON("/api/scan", { method: "POST" }); await refresh(); }
  finally { b.disabled = false; b.textContent = "Ler agora"; }
});
function paintThemeButton() {
  $("themeBtn").textContent = document.documentElement.dataset.theme === "light" ? "Tema: Light" : "Tema: Drácula";
}
$("themeBtn").addEventListener("click", () => {
  const next = document.documentElement.dataset.theme === "light" ? "dracula" : "light";
  document.documentElement.dataset.theme = next;
  localStorage.setItem("tokenscope-theme", next);
  paintThemeButton();
});
paintThemeButton();

let rt, lastW = 0;
new ResizeObserver(() => {
  const w = $("daily").clientWidth;
  if (w === lastW) return;
  lastW = w;
  clearTimeout(rt);
  rt = setTimeout(() => last && renderDaily(last.daily), 120);
}).observe($("daily"));
setInterval(refresh, 60000);
refresh();
