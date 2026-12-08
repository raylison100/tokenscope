export const BASE = "http://127.0.0.1:7777";

const usdFmt = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "USD" });

/** Formats a dollar value for display, e.g. "US$ 12,30". */
export function usd(v) {
  return usdFmt.format(v || 0).replace(/ /g, " ");
}

/** Formats a dollar value in at most four characters for the toolbar badge. */
export function badge(v) {
  if (!v) return "";
  if (v < 10) return "$" + v.toFixed(1);
  if (v < 1000) return "$" + Math.round(v);
  return "$" + Math.round(v / 1000) + "k";
}

/** Returns the local date n days before today as YYYY-MM-DD. */
export function dayOffset(n) {
  const d = new Date();
  d.setDate(d.getDate() - n);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

/** Opens the floating widget in a small window without browser controls. */
export function openWidget(focused = true) {
  return chrome.windows.create({ url: BASE + "/widget.html", type: "popup", width: 300, height: 190, focused });
}

/** Fetches a JSON endpoint of the local tokenscope service. */
export async function api(path, opts) {
  const res = await fetch(BASE + path, { cache: "no-store", ...opts });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}
