const state = { days: 30, source: "", project: "", tab: "overview", metric: localStorage.getItem("tokenscope-metric") === "cost" ? "cost" : "tokens" };
const SERIES = [
  { key: "cost_cr", tok: "cache_read", label: "Leitura de cache", color: "var(--series-1)" },
  { key: "cost_cw", tok: "cache_write", label: "Escrita de cache", color: "var(--series-2)" },
  { key: "cost_in", tok: "input", label: "Entrada", color: "var(--series-3)" },
  { key: "cost_out", tok: "output", label: "Saída", color: "var(--series-4)" },
];
const BUCKETS = ["Até 100 mil", "100 a 300 mil", "300 a 600 mil", "Acima de 600 mil"];
const WEEKDAYS = ["Dom", "Seg", "Ter", "Qua", "Qui", "Sex", "Sáb"];
const ENTRY = { cli: "Terminal (CLI)", "claude-desktop": "App desktop", "claude-vscode": "VS Code", "sdk-ts": "Agent SDK (TS)", "sdk-py": "Agent SDK (Python)", "sdk-cli": "SDK via CLI" };
const $ = (id) => document.getElementById(id);
const nf = new Intl.NumberFormat("pt-BR");
const usd = (v) => "US$ " + (v || 0).toLocaleString("pt-BR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const pct = (v) => ((v || 0) * 100).toLocaleString("pt-BR", { maximumFractionDigits: 0 }) + "%";
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

function tokens(v) {
  v = v || 0;
  if (v >= 1e9) return (v / 1e9).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " bi";
  if (v >= 1e6) return (v / 1e6).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " mi";
  if (v >= 1e3) return (v / 1e3).toLocaleString("pt-BR", { maximumFractionDigits: 1 }) + " mil";
  return nf.format(Math.round(v));
}

const byTok = () => state.metric === "tokens";
const mv = (it) => (it ? (byTok() ? it.tokens : it.cost) : 0) || 0;
const mf = (v) => (byTok() ? tokens(v) : usd(v));
const sv = (s, it) => (byTok() ? it[s.tok] : it[s.key]) || 0;
const both = (tok, cost) => (byTok() ? `${tokens(tok)} · ${usd(cost)}` : `${usd(cost)} · ${tokens(tok)}`);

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
  q.set("order", state.metric);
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
  const pad = 14, w = tip.offsetWidth, h = tip.offsetHeight;
  let x = ev.clientX + pad, y = ev.clientY + pad;
  if (x + w > innerWidth - 8) x = ev.clientX - w - pad;
  if (y + h > innerHeight - 8) y = ev.clientY - h - pad;
  tip.style.left = x + "px";
  tip.style.top = y + "px";
}
function hideTip() { tip.hidden = true; }
function bindTip(el, html) {
  el.addEventListener("mousemove", (e) => showTip(e, typeof html === "function" ? html() : html));
  el.addEventListener("mouseleave", hideTip);
}
function tipRows(rows) {
  return rows.map(([k, v, color]) =>
    `<div class="row"><span>${color ? `<span class="sw" style="background:${color}"></span>` : ""}${esc(k)}</span><span>${esc(v)}</span></div>`).join("");
}
const costTip = (name, it) => `<b>${esc(name)}</b>` +
  tipRows(SERIES.slice().reverse().map((s) => [s.label, both(it[s.tok], it[s.key]), s.color])) +
  tipRows([["Total", both(it.tokens, it.cost)]]);

function shortPath(p) {
  const parts = String(p).split("/").filter(Boolean);
  return parts.length <= 2 ? p : parts.slice(-2).join("/");
}
/** Joins repeated tool names into one entry with a count. */
function toolList(s) {
  const m = new Map();
  for (const t of String(s || "").split(", ").filter(Boolean)) { const n = toolName(t); m.set(n, (m.get(n) || 0) + 1); }
  return [...m].map(([n, c]) => (c > 1 ? `${n} (${c}x)` : n)).join(", ");
}
function toolName(t) {
  if (!t.startsWith("mcp__")) return t;
  return t.slice(5).replace(/^plugin_[^_]+_/, "").replace("__", ": ");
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
  fill($("project"), f.projects, "project", (p) => `${shortPath(p.project)}  ·  ${mf(mv(p))}`);
  $("lastScan").textContent = f.last_scan ? "Atualizado às " + new Date(f.last_scan).toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" }) : "Lendo os logs...";
}

function renderKpis(t, c) {
  const total = t.tokens || 0;
  c = c || {};
  const comp = ["Compactações", nf.format(c.total || 0), c.total ? `${nf.format(c.auto || 0)} automáticas em ${nf.format(c.sessions || 0)} sessões` : "o contexto não chegou a encher"];
  const items = byTok() ? [
    ["Tokens processados", tokens(total), `${nf.format(t.messages || 0)} respostas em ${nf.format(t.sessions || 0)} sessões`],
    ["Releitura do contexto", tokens(t.cache_read), `${pct(total ? t.cache_read / total : 0)} do total, relido a cada resposta`],
    ["Contexto novo", tokens(t.cache_write), "escrito no cache pela primeira vez"],
    ["Gerados pelo modelo", tokens(t.output), "saída, raciocínio incluso"],
    comp,
    ["Contexto médio", tokens(t.avg_context), `por resposta · equivale a ${usd(t.cost)}`],
  ] : [
    ["Custo estimado", usd(t.cost), "preço de tabela da API"],
    ["Tokens processados", tokens(total), `${nf.format(t.messages || 0)} respostas do modelo`],
    ["Releitura do contexto", usd(t.cost_cr), `${pct(t.cost ? t.cost_cr / t.cost : 0)} do custo`],
    ["Sessões", nf.format(t.sessions || 0), "conversas com o Claude"],
    comp,
    ["Contexto médio", tokens(t.avg_context), "tokens enviados por resposta"],
  ];
  $("kpis").innerHTML = items.map(([l, v, h]) =>
    `<div class="kpi"><div class="label">${l}</div><div class="value">${v}</div><div class="hint">${h}</div></div>`).join("");
  $("legend").innerHTML = SERIES.map((s) =>
    `<span class="item"><span class="sw" style="background:${s.color}"></span>${s.label} <span class="v">${both(t[s.tok], t[s.key])}</span></span>`).join("");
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
  const start = new Date(daily[0].day + "T12:00:00");
  const end = new Date(daily[daily.length - 1].day + "T12:00:00");
  if (state.days > 0) {
    const s = new Date(); s.setHours(12); s.setDate(s.getDate() - state.days + 1);
    if (s < start) start.setTime(s.getTime());
    const e = new Date(); e.setHours(12);
    if (e > end) end.setTime(e.getTime());
  }
  const out = [];
  for (let d = new Date(start); d <= end; d.setDate(d.getDate() + 1)) {
    const k = localDay(d);
    out.push(map.get(k) || { day: k });
  }
  return out;
}

function renderDaily(daily) {
  const el = $("daily");
  if (el.offsetParent === null) return;
  const days = fillDays(daily);
  if (!days.length) { el.innerHTML = `<div class="empty">Sem uso no período.</div>`; return; }
  const W = Math.max(el.clientWidth, 320), H = Math.max(el.clientHeight - 4, 140);
  const m = { t: 10, r: 8, b: 26, l: 70 };
  const iw = W - m.l - m.r, ih = H - m.t - m.b;
  const max = niceMax(Math.max(...days.map(mv)));
  const step = iw / days.length;
  const bw = Math.max(2, Math.min(32, step * 0.7));
  const y = (v) => m.t + ih - (v / max) * ih;
  let svg = `<svg width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="${byTok() ? "Tokens" : "Custo"} por dia">`;
  for (let i = 0; i <= 4; i++) {
    const v = (max / 4) * i, yy = y(v);
    svg += `<line class="gridline" x1="${m.l}" x2="${W - m.r}" y1="${yy}" y2="${yy}"/>`;
    svg += `<text class="axis" x="${m.l - 8}" y="${yy + 4}" text-anchor="end">${byTok() ? tokens(v) : usd(v).replace(",00", "")}</text>`;
  }
  const every = Math.ceil(days.length / Math.max(1, Math.floor(iw / 64)));
  days.forEach((d, i) => {
    const x = m.l + i * step + (step - bw) / 2;
    let acc = 0;
    const segs = SERIES.filter((s) => sv(s, d) > 0);
    segs.forEach((s, j) => {
      const v = sv(s, d);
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
      const [, mm, dd] = d.day.split("-");
      svg += `<text class="axis" x="${x + bw / 2}" y="${H - 8}" text-anchor="middle">${dd}/${mm}</text>`;
    }
    svg += `<rect class="hit" data-i="${i}" x="${m.l + i * step}" y="${m.t}" width="${step}" height="${ih}"/>`;
  });
  el.innerHTML = svg + `</svg>`;
  el.querySelectorAll(".hit").forEach((r) => {
    const d = days[+r.dataset.i];
    const [yy, mm, dd] = d.day.split("-");
    bindTip(r, `<b>${dd}/${mm}/${yy}: ${both(d.tokens, d.cost)}</b>` +
      tipRows(SERIES.slice().reverse().map((s) => [s.label, both(d[s.tok], d[s.key]), s.color])) +
      tipRows([["Respostas", nf.format(d.messages || 0)]]));
  });
  $("dailyTable").innerHTML = `<table><thead><tr><th>Dia</th>${SERIES.map((s) => `<th class="r">${s.label}</th>`).join("")}<th class="r">Total</th></tr></thead><tbody>` +
    days.filter((d) => mv(d)).reverse().map((d) => `<tr><td>${d.day.split("-").reverse().join("/")}</td>${SERIES.map((s) => `<td class="r">${mf(sv(s, d))}</td>`).join("")}<td class="r">${mf(mv(d))}</td></tr>`).join("") +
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
  if (opt.click) el.querySelectorAll(".bar-row").forEach((r) => {
    r.classList.add("clickable");
    r.addEventListener("click", () => { hideTip(); opt.click(items[+r.dataset.i]); });
  });
}

function filterProject(p) {
  state.project = p;
  $("project").value = p;
  showSessionList(true);
  load();
}

function renderInsights(list) {
  const el = $("insights");
  if (!list.length) { el.innerHTML = `<div class="empty">Nenhum padrão chama atenção no período.</div>`; return; }
  const amt = (i) => (byTok() ? i.tokens : i.cost_usd) || 0;
  const share = (i) => (byTok() ? i.token_share : i.share) || 0;
  list = list.slice().sort((a, b) => amt(b) - amt(a));
  el.innerHTML = list.map((i) => `<article class="insight">
      <div class="ihead"><h3>${esc(i.title)}</h3>
        ${amt(i) ? `<span class="amount">${mf(amt(i))}<small>${pct(share(i))} do total</small></span>` : ""}</div>
      ${amt(i) ? `<div class="meter"><span style="width:${Math.min(100, share(i) * 100)}%"></span></div>` : ""}
      <p class="why">${esc(i.detail)}</p>
      ${i.saving_usd ? `<p><b>Economia possível:</b> ${usd(i.saving_usd)}</p>` : ""}
      <p class="do"><b>O que fazer:</b> ${esc(i.action)}</p>
    </article>`).join("");
  const n = document.querySelector('[data-tab="act"]');
  n.innerHTML = `Onde agir${list.length ? `<span class="badge">${list.length}</span>` : ""}`;
}

function renderBuckets(rows) {
  const items = [0, 1, 2, 3].map((b) => rows.find((r) => r.bucket === b) || { bucket: b, cost: 0, tokens: 0, messages: 0 });
  const total = items.reduce((a, b) => a + mv(b), 0) || 1;
  renderBars("buckets", items, {
    label: (b) => BUCKETS[b.bucket] + " tokens", value: mv, fmt: (b) => mf(mv(b)),
    sub: (b) => `${pct(mv(b) / total)} · ${nf.format(b.messages)} respostas`,
    tip: (b) => `<b>${BUCKETS[b.bucket]} tokens de contexto</b>` + tipRows([["Tokens", tokens(b.tokens)], ["Custo", usd(b.cost)], ["Respostas", nf.format(b.messages)],
      ["Tokens por resposta", tokens(b.messages ? b.tokens / b.messages : 0)]]),
  });
}

function renderHeatmap(cells) {
  const grid = Array.from({ length: 7 }, () => Array(24).fill(null));
  for (const c of cells) grid[c.weekday][c.hour] = c;
  const vals = cells.map(mv).filter((v) => v > 0).sort((a, b) => a - b);
  const q = (p) => vals.length ? vals[Math.min(vals.length - 1, Math.floor(p * vals.length))] : 0;
  const cuts = [1, 2, 3, 4, 5, 6].map((i) => q(i / 7));
  const level = (v) => { let l = 1; for (const c of cuts) if (v > c) l++; return l; };
  let html = `<div class="heat"><span></span>` + Array.from({ length: 24 }, (_, h) => `<span class="h">${h % 3 === 0 ? h + "h" : ""}</span>`).join("");
  for (const wd of [1, 2, 3, 4, 5, 6, 0]) {
    html += `<span class="d">${WEEKDAYS[wd]}</span>`;
    for (let h = 0; h < 24; h++) {
      const c = grid[wd][h];
      const bg = c && mv(c) > 0 ? `var(--seq-${level(mv(c))})` : "";
      html += `<span class="c" data-w="${wd}" data-h="${h}" ${bg ? `style="background:${bg}"` : ""}></span>`;
    }
  }
  html += `</div><div class="heat-scale">Menos ${[1, 2, 3, 4, 5, 6, 7].map((l) => `<span class="c" style="background:var(--seq-${l})"></span>`).join("")} Mais</div>`;
  const el = $("heatmap");
  el.innerHTML = html;
  el.querySelectorAll(".c[data-w]").forEach((n) => {
    const c = grid[+n.dataset.w][+n.dataset.h];
    bindTip(n, `<b>${WEEKDAYS[+n.dataset.w]}, ${n.dataset.h}h</b>` + tipRows([["Tokens", tokens(c?.tokens)], ["Custo", usd(c?.cost)], ["Respostas", nf.format(c?.messages || 0)]]));
  });
}

const dt = (s) => new Date(s * 1000).toLocaleString("pt-BR", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" });

function renderSessions(list) {
  if (!list.length) { $("sessions").innerHTML = `<div class="empty">Nada no período.</div>`; return; }
  $("sessions").innerHTML = `<table><thead><tr><th>Sessão</th><th>Projeto</th><th>Início</th><th class="r">Respostas</th><th class="r">Pico de contexto</th><th class="r">Compactações</th><th class="r">Tokens</th><th class="r">Custo</th></tr></thead><tbody>` +
    list.map((s) => `<tr class="clickable" data-id="${esc(s.session_id)}"><td><div class="prompt">${esc(s.prompt || "(sem texto inicial)")}</div><div class="meta">${esc(s.session_id.slice(0, 8))}${s.branch && s.branch !== "HEAD" ? " · " + esc(s.branch) : ""}</div></td>` +
      `<td title="${esc(s.project)}">${esc(shortPath(s.project))}</td><td>${dt(s.started)}</td><td class="r">${nf.format(s.messages)}</td>` +
      `<td class="r">${tokens(s.peak_context)}</td><td class="r ${s.compactions ? "up" : ""}">${s.compactions ? nf.format(s.compactions) : "-"}</td><td class="r">${tokens(s.tokens)}</td><td class="r">${usd(s.cost)}</td></tr>`).join("") + `</tbody></table>`;
  $("sessions").querySelectorAll("tr.clickable").forEach((tr) => tr.addEventListener("click", () => openSession(tr.dataset.id)));
}

function showSessionList(list) {
  $("sessions").hidden = !list;
  $("sessionDetail").hidden = list;
  $("sessionBack").hidden = list;
  $("sessionsTitle").textContent = list ? (byTok() ? "Sessões que mais consumiram" : "Sessões mais caras") : "Por que essa sessão pesou";
  $("sessionsHint").textContent = list ? "Clique numa sessão para ver por que ela pesou" : "Contexto, saltos, compactações e ferramentas";
}

/** Draws the context curve of a session with a dashed mark at each compaction. */
function spark(points, comps) {
  if (points.length < 2) return "";
  const W = Math.max($("sessionDetail").clientWidth, 300), H = 120, max = Math.max(...points.map((p) => p.context)) || 1, last = points[points.length - 1].response;
  const xAt = (r) => 8 + ((r - 1) / Math.max(1, last - 1)) * (W - 16);
  const xy = points.map((p) => [xAt(p.response), 18 + (1 - p.context / max) * (H - 34)]);
  const line = xy.map((p, i) => (i ? "L" : "M") + p[0].toFixed(1) + "," + p[1].toFixed(1)).join(" ");
  const marks = (comps || []).map((c) => {
    const i = points.findIndex((p) => p.ts >= c.ts);
    const x = i < 0 ? xy[xy.length - 1][0] : i === 0 ? xy[0][0] : xAt(points[i - 1].response + (points[i].response - points[i - 1].response) * ((c.ts - points[i - 1].ts) / Math.max(1, points[i].ts - points[i - 1].ts)));
    return `<line class="comp" x1="${x}" x2="${x}" y1="12" y2="${H - 16}"/><circle class="comp-dot" cx="${x}" cy="12" r="3"/>`;
  }).join("");
  return `<svg class="spark" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="Crescimento do contexto">
    <path class="area" d="${line} L${xy[xy.length - 1][0]},${H - 16} L${xy[0][0]},${H - 16} Z"/><path class="line" d="${line}"/>${marks}
    <text x="8" y="${H - 2}">resposta 1</text>${comps && comps.length ? `<text class="comp-label" x="${W / 2}" y="${H - 2}" text-anchor="middle">tracejado = compactação</text>` : ""}<text x="${W - 8}" y="${H - 2}" text-anchor="end">resposta ${last} · pico ${tokens(max)}</text></svg>`;
}

/** Explains in plain words why a session got heavy. */
function whyHeavy(s, d) {
  const out = [], tok = s.tokens || 0, comps = d.compactions || [];
  const auto = comps.filter((c) => c.kind !== "manual");
  if (auto.length) {
    const c = auto[0];
    out.push(`O contexto encheu e foi compactado automaticamente ${auto.length === 1 ? "1 vez" : auto.length + " vezes"}${c.pre_tokens ? ` (a primeira de ${tokens(c.pre_tokens)} para ${tokens(c.post_tokens)} tokens)` : ""}. A conversa ficou maior do que a janela comporta.`);
  }
  const manual = comps.length - auto.length;
  if (manual) out.push(`Você compactou à mão ${manual === 1 ? "1 vez" : manual + " vezes"}.`);
  if (tok && s.cache_read / tok > 0.5) out.push(`${pct(s.cache_read / tok)} dos tokens (${tokens(s.cache_read)}) foram releitura do contexto: cada resposta reenvia a conversa inteira, então quanto mais longa a sessão, mais cada passo pesa.`);
  if ((s.peak_context || 0) > 150000) out.push(`O contexto chegou a ${tokens(s.peak_context)} tokens. Acima de uns 150 mil, cada resposta já carrega muito histórico.`);
  const j = (d.context_jumps || [])[0];
  if (j) out.push(`O maior salto foi de +${tokens(j.added)} tokens na resposta ${nf.format(j.response)}${j.tools ? `, depois de ${esc(toolList(j.tools))}` : ""}.`);
  if (tok && s.subagent_tokens / tok > 0.2) out.push(`Subagentes responderam por ${pct(s.subagent_tokens / tok)} dos tokens (${tokens(s.subagent_tokens)}).`);
  if (!out.length) out.push("Nada fora do comum: a sessão cresceu de forma gradual.");
  return `<ul class="sd-why">${out.map((t) => `<li>${t}</li>`).join("")}</ul>`;
}

async function openSession(id) {
  showSessionList(false);
  const el = $("sessionDetail");
  el.innerHTML = `<div class="empty">Carregando...</div>`;
  try {
    const d = await getJSON("/api/session?id=" + encodeURIComponent(id));
    const s = d.summary[0] || {};
    const mins = Math.round(((s.ended || 0) - (s.started || 0)) / 60);
    const span = mins < 120 ? `${mins} min` : mins < 2880 ? `${Math.round(mins / 60)} h` : `${Math.round(mins / 1440)} dias`;
    el.innerHTML = `<div class="sd-prompt">${esc(s.first_prompt || "(sem texto inicial)")}<div class="meta muted">${esc(s.project)} · ${dt(s.started)} · aberta por ${span}</div></div>
      <div class="sd-grid">${[
        ["Tokens", s.tokens, s.cost, `${nf.format(s.responses)} respostas`],
        ["Releitura do contexto", s.cache_read, s.cost_cr],
        ["Contexto novo", s.cache_write, s.cost_cw],
        ["Gerados pelo modelo", s.output, s.cost_out],
        ["Subagentes", s.subagent_tokens, s.subagent_cost],
      ].map(([l, t, c, h]) => `<div class="kpi"><div class="label">${l}</div><div class="value">${byTok() ? tokens(t) : usd(c)}</div><div class="hint">${h || (byTok() ? usd(c) : tokens(t) + " tokens")}</div></div>`).join("")}
        <div class="kpi"><div class="label">Pico de contexto</div><div class="value">${tokens(s.peak_context)}</div></div>
        <div class="kpi"><div class="label">Compactações</div><div class="value">${nf.format((d.compactions || []).length || d.compactions_or_resets || 0)}</div><div class="hint">${(d.compactions || []).filter((c) => c.kind !== "manual").length} automáticas</div></div>
      </div>
      <h2>Por que pesou</h2>${whyHeavy(s, d)}
      <h2>Crescimento do contexto</h2>${spark(d.context_growth, d.compactions)}
      ${(d.compactions || []).length ? `<h2>Compactações</h2><table><thead><tr><th>Quando</th><th>Tipo</th><th class="r">Antes</th><th class="r">Depois</th></tr></thead><tbody>` +
        d.compactions.map((c) => `<tr><td>${dt(c.ts)}</td><td>${c.kind === "manual" ? "Manual (/compact)" : "Automática"}</td><td class="r">${tokens(c.pre_tokens)}</td><td class="r">${tokens(c.post_tokens)}</td></tr>`).join("") + `</tbody></table>` : ""}
      ${(d.context_jumps || []).length ? `<h2 style="margin-top:14px">Maiores saltos de contexto</h2><table><thead><tr><th>Resposta</th><th>Quando</th><th>Depois de</th><th class="r">Resultado das ferramentas</th><th class="r">Contexto a mais</th></tr></thead><tbody>` +
        d.context_jumps.map((j) => `<tr><td>${nf.format(j.response)}</td><td>${dt(j.ts)}</td><td>${esc(toolList(j.tools) || "texto ou subagente")}</td><td class="r">${j.tool_tokens_est ? tokens(j.tool_tokens_est) : "-"}</td><td class="r up">+${tokens(j.added)}</td></tr>`).join("") + `</tbody></table>` : ""}
      <h2 style="margin-top:14px">Ferramentas que mais encheram o contexto</h2><div id="sdTools"></div>
      <h2 style="margin-top:14px">Respostas mais caras</h2>
      <table><thead><tr><th>Quando</th><th>Ferramentas chamadas</th><th class="r">Contexto</th><th class="r">Escrita de cache</th><th class="r">Custo</th></tr></thead><tbody>` +
      d.costliest_responses.map((r) => `<tr><td>${esc(r.at.slice(5, 16))}${r.sidechain ? ' <span class="muted">(subagente)</span>' : ""}</td><td>${esc(toolList(r.tools_called) || "-")}</td>` +
        `<td class="r">${tokens(r.context)}</td><td class="r">${tokens(r.cache_write)}</td><td class="r">${usd(r.cost)}</td></tr>`).join("") + `</tbody></table>`;
    renderBars("sdTools", d.tools, {
      label: (t) => toolName(t.tool), title: (t) => t.tool, value: (t) => t.result_tokens_est || 0, fmt: (t) => tokens(t.result_tokens_est),
      sub: (t) => `${nf.format(t.calls)} chamadas · maior ${tokens(t.largest_result_tokens_est)}`,
    });
  } catch (e) {
    el.innerHTML = `<div class="empty">${esc(e.message)}</div>`;
  }
}

function showToolLists(list) {
  $("toolLists").hidden = !list;
  $("toolDetailCard").hidden = list;
}

/** Opens the detail of a tool, MCP server, skill or terminal command: totals, commands, sessions, projects and largest calls. */
async function openTool(kind, name, label) {
  showToolLists(false);
  $("tdTitle").textContent = label || name;
  $("tdHint").textContent = { tool: "Ferramenta", server: "Servidor MCP", skill: "Skill", command: "Comando do terminal" }[kind] + " · tokens estimados que devolveu ao contexto no período";
  const el = $("toolDetail");
  el.innerHTML = `<div class="empty">Carregando...</div>`;
  try {
    const d = await getJSON(`/api/tool?kind=${kind}&name=${encodeURIComponent(name)}&` + query());
    const s = d.summary[0] || {};
    if (!s.calls) { el.innerHTML = `<div class="empty">Nada no período.</div>`; return; }
    const kpis = [
      ["Chamadas", nf.format(s.calls), `em ${nf.format(s.days)} ${s.days === 1 ? "dia" : "dias"}`],
      ["Tokens devolvidos", tokens(s.result_chars / 4), "estimados pelo tamanho do resultado"],
      ["Média por chamada", tokens(s.result_chars / 4 / s.calls), ""],
      ["Maior chamada", tokens(s.largest_chars / 4), ""],
      ["Sessões", nf.format(s.sessions), ""],
      ["Erros", nf.format(s.errors), s.calls ? pct(s.errors / s.calls) + " das chamadas" : ""],
    ];
    const subTools = kind === "server" && d.tools.length > 1;
    el.innerHTML = `<div class="sd-grid">${kpis.map(([l, v, h]) => `<div class="kpi"><div class="label">${l}</div><div class="value">${v}</div>${h ? `<div class="hint">${h}</div>` : ""}</div>`).join("")}</div>
      ${d.commands.length && kind !== "command" ? `<h2>Comandos</h2><p class="muted">Clique num comando para ver onde ele pesou</p><div id="tdCommands"></div>` : ""}
      ${subTools ? `<h2 style="margin-top:14px">Ferramentas deste servidor</h2><div id="tdTools"></div>` : ""}
      <div class="td-cols" style="margin-top:14px">
        <div><h2>Sessões que mais usaram</h2><p class="muted">Clique para ver por que a sessão pesou</p><div id="tdSessions"></div></div>
        <div><h2>Projetos</h2><div id="tdProjects"></div></div>
      </div>
      <h2 style="margin-top:14px">Maiores chamadas</h2>
      <table><thead><tr><th>Dia</th><th>Sessão</th><th>${kind === "server" ? "Ferramenta" : "Comando"}</th><th class="r">Tokens devolvidos</th></tr></thead><tbody>` +
      d.largest.map((c) => `<tr class="clickable" data-id="${esc(c.session_id)}"><td>${esc(c.day.slice(8, 10) + "/" + c.day.slice(5, 7))}</td><td><div class="prompt">${esc(c.prompt || c.session_id.slice(0, 8))}</div></td>` +
        `<td>${esc(kind === "server" ? toolName(c.tool) : c.command || toolName(c.tool))}${c.is_error ? ' <span class="muted">(erro)</span>' : ""}</td><td class="r">${tokens(c.result_chars / 4)}</td></tr>`).join("") + `</tbody></table>`;
    const goSession = (id) => { location.hash = "sessions"; openSession(id); };
    el.querySelectorAll("tr.clickable").forEach((tr) => tr.addEventListener("click", () => goSession(tr.dataset.id)));
    const callBars = (key) => ({ value: (r) => r.result_chars, fmt: (r) => tokens(r.result_chars / 4), sub: (r) => `${nf.format(r.calls)} chamadas` });
    if (d.commands.length && kind !== "command") renderBars("tdCommands", d.commands, { ...callBars(), label: (c) => c.command,
      tip: (c) => `<b>${esc(c.command)}</b>` + tipRows([["Chamadas", nf.format(c.calls)], ["Tokens devolvidos (estim.)", tokens(c.result_chars / 4)],
        ["Média por chamada", tokens(c.result_chars / 4 / c.calls)], ["Erros", nf.format(c.errors)]]),
      click: (c) => openTool("command", c.command, c.command) });
    if (subTools) renderBars("tdTools", d.tools, { ...callBars(), label: (t) => toolName(t.tool), title: (t) => t.tool, click: (t) => openTool("tool", t.tool, toolName(t.tool)) });
    renderBars("tdSessions", d.sessions, { ...callBars(), label: (x) => x.prompt || x.session_id.slice(0, 8), title: (x) => x.prompt, click: (x) => goSession(x.session_id) });
    renderBars("tdProjects", d.projects, { ...callBars(), label: (p) => shortPath(p.project), title: (p) => p.project });
  } catch (e) {
    el.innerHTML = `<div class="empty">${esc(e.message)}</div>`;
  }
}

$("toolBack").addEventListener("click", () => showToolLists(true));

/** Turns the version label into an update button when a newer release exists. */
async function checkForUpdate() {
  try {
    const u = await getJSON("/api/update");
    const el = $("appVersion");
    if (!u.current) return;
    el.hidden = false;
    if (!u.available) { el.textContent = u.current === "dev" ? "dev" : "v" + u.current.replace(/^v/, ""); return; }
    const latest = "v" + u.latest.replace(/^v/, "");
    el.textContent = "Atualizar para " + latest;
    el.classList.add("update");
    el.title = "Há uma versão nova do tokenscope. Clique para ver o que mudou e como atualizar";
    el.hidden = false;
    $("updFrom").textContent = `Você está na v${u.current.replace(/^v/, "")}; a mais recente é a ${latest}.`;
    $("updChanges").innerHTML = (u.changes.length ? u.changes : ["Veja as notas da versão no GitHub."]).map((c) => `<li>${esc(c)}</li>`).join("");
    $("updSelf").hidden = !u.self_update;
    $("updTermTitle").textContent = u.self_update ? "Ou pelo terminal" : "Como atualizar";
    $("updTermHint").hidden = u.self_update;
    el.onclick = (ev) => { ev.preventDefault(); $("updateDialog").showModal(); };
  } catch {}
}
$("updClose").addEventListener("click", () => $("updateDialog").close());

/** Runs the update from the dashboard and reloads the page once the new service answers. */
async function updateNow() {
  const btn = $("updNow"), st = $("updStatus");
  const say = (t, err) => { st.textContent = t; st.classList.toggle("err", !!err); };
  btn.disabled = true;
  say("Atualizando o plugin...");
  let target = "";
  try {
    const r = await fetch("/api/self-update", { method: "POST", headers: { "X-Tokenscope-Update": "1" } });
    if (!r.ok) throw new Error((await r.text()).trim());
    target = (await r.json()).target;
  } catch (e) {
    say("Não deu para atualizar daqui: " + e.message + ". Use os comandos abaixo.", true);
    btn.disabled = false;
    return;
  }
  const until = Date.now() + 300000;
  while (Date.now() < until) {
    await new Promise((res) => setTimeout(res, 1500));
    try {
      const v = await (await fetch("/api/version", { cache: "no-store" })).json();
      if (v.version && v.version.replace(/^v/, "") === target) {
        say(`Atualizado para v${target}. Recarregando o painel... O MCP e os comandos /tokenscope novos valem na próxima sessão do Claude Code.`);
        setTimeout(() => location.reload(), 2500);
        return;
      }
      const s = await (await fetch("/api/self-update", { cache: "no-store" })).json();
      if (s.state === "error") {
        say(`${s.step}: ${s.error}`, true);
        btn.disabled = false;
        return;
      }
      if (s.step) say(s.step + "...");
    } catch {
      say("Reiniciando o serviço...");
    }
  }
  say("A atualização está demorando. Recarregue a página em instantes ou use os comandos abaixo.", true);
  btn.disabled = false;
}
$("updNow").addEventListener("click", updateNow);
$("updCopy").addEventListener("click", async () => {
  try { await navigator.clipboard.writeText($("updCmd").textContent); $("updCopy").textContent = "Copiado"; setTimeout(() => ($("updCopy").textContent = "Copiar comandos"), 2000); } catch {}
});
checkForUpdate();
setInterval(checkForUpdate, 3600000);

let last = null;
async function load() {
  const o = await getJSON("/api/overview?" + query());
  last = o;
  const t = o.totals[0] || {};
  renderKpis(t, (o.compactions || [])[0]);
  renderDaily(o.daily);
  renderInsights(o.insights || []);
  renderBuckets(o.context_buckets || []);
  renderBars("projects", o.projects, {
    label: (p) => shortPath(p.project), title: (p) => p.project, value: mv, fmt: (p) => mf(mv(p)),
    sub: (p) => `${nf.format(p.sessions)} sessões`, tip: (p) => costTip(p.project, p) + `<div class="row"><span>Clique para filtrar</span></div>`,
    click: (p) => filterProject(state.project === p.project ? "" : p.project),
  });
  renderSessions(o.sessions);
  renderBars("tools", o.tools, {
    label: (t) => toolName(t.tool), title: (t) => t.tool, value: (t) => t.result_chars, fmt: (t) => tokens(t.result_chars / 4),
    sub: (t) => `${nf.format(t.calls)} chamadas`,
    tip: (t) => `<b>${esc(t.tool)}</b>` + tipRows([["Chamadas", nf.format(t.calls)], ["Tokens devolvidos (estim.)", tokens(t.result_chars / 4)],
      ["Média por chamada", tokens(t.result_chars / 4 / t.calls)], ["Erros", nf.format(t.errors)]]) +
      `<div class="row"><span>${t.tool === "Bash" || t.tool === "PowerShell" ? "Clique para ver por comando" : "Clique para detalhar"}</span></div>`,
    click: (t) => openTool("tool", t.tool, toolName(t.tool)),
  });
  renderBars("mcp", o.mcp, {
    label: (m) => m.server.replace(/^plugin_[^_]+_/, ""), title: (m) => m.server, value: (m) => m.result_chars,
    fmt: (m) => tokens(m.result_chars / 4), sub: (m) => `${nf.format(m.calls)} chamadas`,
    click: (m) => openTool("server", m.server, m.server.replace(/^plugin_[^_]+_/, "")),
  });
  renderBars("skills", o.skills, { label: (s) => s.skill, value: (s) => s.calls, fmt: (s) => nf.format(s.calls) + " vezes", click: (s) => openTool("skill", s.skill, s.skill) });
  renderBars("models", o.models, {
    label: (m) => m.model, value: mv, fmt: (m) => mf(mv(m)), sub: (m) => `${nf.format(m.messages)} respostas`, tip: (m) => costTip(m.model, m),
  });
  renderBars("agents", o.agents, {
    label: (a) => a.agent, value: mv, fmt: (a) => mf(mv(a)), sub: (a) => `${nf.format(a.messages)} respostas`, tip: (a) => costTip(a.agent, a),
  });
  renderBars("efforts", o.efforts, {
    label: (e) => e.effort, value: mv, fmt: (e) => mf(mv(e)), sub: (e) => `${nf.format(e.messages)} respostas`, tip: (e) => costTip(e.effort, e),
  });
  renderBars("entrypoints", o.entrypoints, {
    label: (e) => ENTRY[e.entrypoint] || e.entrypoint, value: mv, fmt: (e) => mf(mv(e)), tip: (e) => costTip(ENTRY[e.entrypoint] || e.entrypoint, e),
  });
  renderHeatmap(o.heatmap);
}

const hm = (s) => new Date(s * 1000).toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" });

/** Describes a reset moment: the hour today, or the weekday and hour. */
function resetLabel(ts) {
  const d = new Date(ts * 1000);
  if (d.toDateString() === new Date().toDateString()) return "hoje às " + hm(ts);
  return d.toLocaleDateString("pt-BR", { weekday: "long" }) + " às " + hm(ts);
}

function level(p) { return p >= 90 ? "crit" : p >= 70 ? "warn" : ""; }

/** Renders the two plan windows and the month comparison at the top of the Limits tab. */
function renderGauges(r) {
  const live = r.live || {}, five = live.five_hour, week = live.seven_day, m = r.month || {};
  const gauge = (label, w, hint, alert) => w
    ? `<div class="gauge"><div class="label">${label}</div><div class="value">${Math.round(w.pct)}%</div>
        <div class="track ${level(w.pct)}"><span style="width:${Math.min(100, w.pct)}%"></span></div>
        <div class="hint ${alert ? "alert" : ""}">${hint}</div></div>`
    : `<div class="gauge off"><div class="label">${label}</div><div class="value">--</div>
        <div class="hint">Sem leitura recente. Ligue a barra do tokenscope no Claude Code:</div><pre class="code">/tokenscope:statusline</pre></div>`;
  const cur = byTok() ? m.tokens : m.cost, prev = byTok() ? m.previous_same_point_tokens : m.previous_same_point;
  const diff = prev ? (cur / prev - 1) : 0;
  $("gauges").innerHTML =
    gauge("Limite de 5 horas", five, five ? (five.eta ? `Nesse ritmo estoura às ${hm(five.eta)}; reinicia às ${hm(five.resets_at)}` : `Reinicia às ${hm(five.resets_at)}`) : "", five && five.eta) +
    gauge("Limite semanal", week, week ? `Reinicia ${resetLabel(week.resets_at)}` : "", false) +
    `<div class="gauge"><div class="label">${byTok() ? "Tokens do mês" : "Custo do mês"}</div><div class="value">${mf(cur)}</div>
      <div class="hint">${prev ? `${diff >= 0 ? "+" : ""}${pct(diff)} contra o mesmo ponto do mês passado (${mf(prev)})` : "Sem dados do mês passado para comparar"}</div></div>`;
}

/** Renders a line of the weekly percentage over time. */
function weekLine(points) {
  const el = $("limitWeek");
  if (!points || points.length < 2) { el.innerHTML = `<div class="empty">Ainda sem leituras suficientes do limite semanal.</div>`; return; }
  const W = Math.max(el.clientWidth, 300), H = 120, t0 = points[0].ts, t1 = points[points.length - 1].ts || t0 + 1;
  const xy = points.map((p) => [8 + ((p.ts - t0) / Math.max(1, t1 - t0)) * (W - 16), 8 + (1 - Math.min(100, p.pct) / 100) * (H - 28)]);
  const line = xy.map((p, i) => (i ? "L" : "M") + p[0].toFixed(1) + "," + p[1].toFixed(1)).join(" ");
  const y = (v) => 8 + (1 - v / 100) * (H - 28);
  const day = (ts) => new Date(ts * 1000).toLocaleDateString("pt-BR", { day: "2-digit", month: "2-digit" });
  el.innerHTML = `<svg class="wline" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="Limite semanal ao longo do tempo">
    ${[0, 50, 100].map((v) => `<line class="grid" x1="8" x2="${W - 8}" y1="${y(v)}" y2="${y(v)}"/><text x="${W - 8}" y="${y(v) - 3}" text-anchor="end">${v}%</text>`).join("")}
    <path class="line" d="${line}"/><text x="8" y="${H - 4}">${day(t0)}</text><text x="${W / 2}" y="${H - 4}" text-anchor="middle">agora ${Math.round(points[points.length - 1].pct)}%</text></svg>`;
}

/** Loads the plan limits analysis and fills the Limits tab. */
async function loadLimits() {
  const r = await getJSON("/api/limits");
  renderGauges(r);
  const tipsEl = $("limitTips"), w = r.five_hour_window;
  if (!w) {
    tipsEl.innerHTML = `<div class="empty">Sem janela de 5 horas ativa agora. A análise aparece quando a barra do tokenscope recebe a primeira leitura do limite.</div>`;
    ["limSessions", "limModels", "limTools"].forEach((id) => { $(id).innerHTML = ""; });
  } else {
    const tips = r.tips || [];
    const t = (w.totals || [])[0] || {};
    tipsEl.innerHTML = `<p class="muted">Desde ${hm(w.from)}: ${both(t.tokens, t.cost)} em ${nf.format(t.responses || 0)} respostas de ${nf.format(t.sessions || 0)} sessões${t.tokens ? `; ${pct(t.cache_read_tokens / t.tokens)} foi releitura do contexto` : ""}.</p>` +
      (tips.length ? tips.map((i) => `<article class="insight"><div class="ihead"><h3>${esc(i.title)}</h3>${i.share ? `<span class="amount">${pct(i.share)}</span>` : ""}</div>
        ${i.share ? `<div class="meter"><span style="width:${Math.min(100, i.share * 100)}%"></span></div>` : ""}
        <p class="why">${esc(i.detail)}</p><p class="do"><b>O que fazer:</b> ${esc(i.action)}</p></article>`).join("")
        : `<div class="empty">Nenhum padrão chama atenção nesta janela.</div>`);
    renderBars("limSessions", w.sessions, {
      label: (s) => s.first_prompt || shortPath(s.project), title: (s) => s.first_prompt || s.project, value: mv, fmt: (s) => mf(mv(s)),
      sub: (s) => `${nf.format(s.responses)} respostas · pico ${tokens(s.peak_context)}${s.compactions ? ` · ${nf.format(s.compactions)} compactações` : ""}`,
      tip: (s) => `<b>${esc(shortPath(s.project))}</b>` + tipRows([["Tokens na janela", tokens(s.tokens)], ["Custo na janela", usd(s.cost)], ["Respostas", nf.format(s.responses)], ["Pico de contexto", tokens(s.peak_context)], ["Compactações", nf.format(s.compactions || 0)]]) + `<div class="row"><span>Clique para abrir a sessão</span></div>`,
      click: (s) => { location.hash = "sessions"; openSession(s.id); },
    });
    renderBars("limModels", w.models, { label: (m) => m.model, value: mv, fmt: (m) => mf(mv(m)), sub: (m) => `${nf.format(m.responses)} respostas` });
    renderBars("limTools", w.tools, { label: (x) => toolName(x.tool), title: (x) => x.tool, value: (x) => x.result_chars, fmt: (x) => tokens(x.result_chars / 4), sub: (x) => `${nf.format(x.calls)} chamadas` });
  }
  const hist = r.five_hour_history || [];
  $("limitHistory").innerHTML = hist.length
    ? `<table><thead><tr><th>Janela</th><th class="r">Máximo</th><th class="r">Chegou a 100% em</th><th class="r">Tokens</th><th class="r">Compactações</th><th class="r">Custo</th></tr></thead><tbody>` +
      hist.map((h) => {
        const start = h.reset - 5 * 3600, d = new Date(start * 1000).toLocaleDateString("pt-BR", { day: "2-digit", month: "2-digit" });
        const took = h.hit_ts ? Math.max(0, Math.round((h.hit_ts - start) / 60)) : null;
        return `<tr><td>${d} ${hm(start)} às ${hm(h.reset)}</td><td class="r">${Math.round(h.max_pct)}%</td>` +
          `<td class="r ${took !== null ? "hit" : ""}">${took !== null ? `${Math.floor(took / 60)} h ${String(took % 60).padStart(2, "0")} min` : "não estourou"}</td><td class="r">${tokens(h.tokens)}</td><td class="r">${h.compactions ? nf.format(h.compactions) : "-"}</td><td class="r">${usd(h.cost)}</td></tr>`;
      }).join("") + `</tbody></table>`
    : `<div class="empty">O histórico começa a ser montado quando a barra do tokenscope estiver ligada.</div>`;
  weekLine(r.seven_day_series || []);
  renderBars("limitWeeks", r.weeks, {
    label: (x) => "Semana de " + x.week.slice(8, 10) + "/" + x.week.slice(5, 7), value: mv, fmt: (x) => mf(mv(x)), sub: (x) => byTok() ? usd(x.cost) : tokens(x.tokens) + " tokens",
  });
}

async function refresh() {
  await Promise.all([
    (async () => {
      try { await loadFilters(); await load(); }
      catch (e) { $("kpis").innerHTML = `<div class="empty">Não consegui carregar os dados: ${esc(e.message)}</div>`; }
    })(),
    loadLimits().catch((e) => { $("gauges").innerHTML = `<div class="empty">Não consegui carregar os limites: ${esc(e.message)}</div>`; }),
  ]);
}

function selectTab(name) {
  if (!document.querySelector(`[data-panel="${name}"]`)) name = "overview";
  state.tab = name;
  document.querySelectorAll(".tabs button").forEach((b) => b.setAttribute("aria-selected", String(b.dataset.tab === name)));
  document.querySelectorAll(".panel").forEach((p) => { p.hidden = p.dataset.panel !== name; });
  document.querySelector("nav.filters").style.visibility = name === "limits" ? "hidden" : "";
  if (name === "overview" && last) requestAnimationFrame(() => renderDaily(last.daily));
}

document.querySelectorAll(".tabs button").forEach((b) => b.addEventListener("click", () => { location.hash = b.dataset.tab; }));
addEventListener("hashchange", () => selectTab(location.hash.slice(1)));
document.querySelectorAll("#periodSeg button").forEach((b) => b.addEventListener("click", () => {
  document.querySelectorAll("#periodSeg button").forEach((x) => x.classList.toggle("on", x === b));
  state.days = +b.dataset.days;
  load();
}));
$("source").addEventListener("change", (e) => { state.source = e.target.value; load(); });
$("project").addEventListener("change", (e) => { state.project = e.target.value; load(); });
$("sessionBack").addEventListener("click", () => showSessionList(true));

/** Marks the chosen measure and swaps the titles that depend on it. */
function paintMetric() {
  document.querySelectorAll("#metricSeg button").forEach((b) => {
    const on = b.dataset.metric === state.metric;
    b.classList.toggle("on", on);
    b.setAttribute("aria-pressed", String(on));
  });
  document.querySelectorAll("[data-tok]").forEach((n) => { n.textContent = byTok() ? n.dataset.tok : n.dataset.cost; });
}
document.querySelectorAll("#metricSeg button").forEach((b) => b.addEventListener("click", () => {
  if (state.metric === b.dataset.metric) return;
  state.metric = b.dataset.metric;
  localStorage.setItem("tokenscope-metric", state.metric);
  paintMetric();
  showSessionList(true);
  refresh();
}));
paintMetric();
$("dailyTableBtn").addEventListener("click", () => {
  const show = $("dailyTable").hidden;
  $("dailyTable").hidden = !show;
  $("daily").hidden = show;
  $("dailyTableBtn").textContent = show ? "Ver gráfico" : "Ver em tabela";
  if (!show && last) requestAnimationFrame(() => renderDaily(last.daily));
});

const SUN = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>';
const MOON = '<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/></svg>';

function paintThemeButton() {
  const light = document.documentElement.dataset.theme === "light";
  $("themeBtn").innerHTML = light ? MOON : SUN;
  $("themeBtn").title = light ? "Usar tema Drácula" : "Usar tema Light";
}
$("themeBtn").addEventListener("click", () => {
  const next = document.documentElement.dataset.theme === "light" ? "dracula" : "light";
  document.documentElement.dataset.theme = next;
  localStorage.setItem("tokenscope-theme", next);
  paintThemeButton();
});
paintThemeButton();

let rt, lastSize = "";
new ResizeObserver(() => {
  const el = $("daily");
  const size = el.clientWidth + "x" + el.clientHeight;
  if (size === lastSize) return;
  lastSize = size;
  clearTimeout(rt);
  rt = setTimeout(() => last && renderDaily(last.daily), 120);
}).observe($("daily"));

selectTab(location.hash.slice(1) || "overview");
setInterval(async () => {
  if (document.hidden) return;
  try { await getJSON("/api/scan", { method: "POST" }); } catch {}
  refresh();
}, 30000);
refresh();
