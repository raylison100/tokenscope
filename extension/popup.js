import { BASE, api, dayOffset, openWidget, usd } from "./shared.js";

const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

/** Sums the cost of the daily rows from the given day onward. */
function costSince(daily, from) {
  return daily.filter((d) => d.day >= from).reduce((s, d) => s + d.cost, 0);
}

/** Renders today, 7 and 30 days, and the three items that weigh most in the last 30 days. */
function render(o) {
  const daily = o.daily || [];
  const stats = [["Hoje", costSince(daily, dayOffset(0))], ["7 dias", costSince(daily, dayOffset(6))], ["30 dias", costSince(daily, dayOffset(29))]];
  const insights = (o.insights || []).slice(0, 3);
  $("content").innerHTML =
    `<div class="stats">${stats.map(([l, v]) => `<div class="stat"><div class="label">${l}</div><div class="value">${usd(v)}</div></div>`).join("")}</div>` +
    `<h2>Onde agir nos últimos 30 dias</h2>` +
    (insights.length
      ? insights.map((i) => `<div class="insight"><div class="top"><b>${esc(i.title)}</b><span class="amount">${usd(i.cost_usd)}</span></div>` +
          `<div class="meter"><span style="width:${Math.max(2, Math.min(100, (i.share || 0) * 100)).toFixed(0)}%"></span></div><p>${esc(i.action)}</p></div>`).join("")
      : `<div class="empty">Nada que pese no período.</div>`);
  $("footer").textContent = "Custo pelo preço de tabela da API. Atualizado às " +
    new Date().toLocaleTimeString("pt-BR", { hour: "2-digit", minute: "2-digit" }) + ".";
}

/** Explains how to install the local service when it cannot be reached. */
function renderOffline() {
  const win = navigator.userAgent.includes("Windows");
  const cmd = win
    ? "irm https://github.com/raylison100/tokenscope/releases/latest/download/install.ps1 | iex"
    : "curl -fsSL https://github.com/raylison100/tokenscope/releases/latest/download/install.sh | sh";
  $("open").hidden = true;
  $("widget").hidden = true;
  $("content").innerHTML = `<div class="off">
    <p><b>O tokenscope não está rodando nesta máquina.</b></p>
    <p class="muted">A extensão mostra os dados que o tokenscope lê dos logs do Claude Code. Instale uma vez, de um destes jeitos.</p>
    <p class="muted">Pelo plugin, dentro do Claude Code (o serviço sobe a cada sessão):</p>
    <code>/plugin install tokenscope --marketplace raylison100/tokenscope</code>
    <p class="muted">Ou direto ${win ? "no PowerShell" : "no terminal"} (o serviço inicia junto com o sistema):</p>
    <code>${cmd}</code>
    <p class="muted">Depois é só abrir a extensão de novo.</p>
    <a class="btn" href="https://github.com/raylison100/tokenscope#instalação" target="_blank" rel="noopener">Ver instruções</a>
  </div>`;
  $("footer").textContent = "";
}

$("open").addEventListener("click", () => { chrome.tabs.create({ url: BASE + "/" }); window.close(); });
$("widget").addEventListener("click", async () => { await openWidget(); window.close(); });

(async () => {
  let overview;
  try {
    overview = await api(`/api/overview?from=${dayOffset(29)}`);
  } catch {
    renderOffline();
    return;
  }
  render(overview);
  try { await chrome.runtime.sendMessage("refresh-badge"); } catch {}
})();
