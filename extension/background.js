import { api, badge, usd } from "./shared.js";

/** Shows today's cost on the toolbar icon, or clears it when the service is not running. */
async function updateBadge() {
  try {
    const rows = await api("/api/today");
    const cost = rows[0]?.cost || 0;
    await chrome.action.setBadgeBackgroundColor({ color: "#6d50d9" });
    await chrome.action.setBadgeTextColor({ color: "#ffffff" });
    await chrome.action.setBadgeText({ text: badge(cost) });
    await chrome.action.setTitle({ title: `Tokenscope: ${usd(cost)} hoje` });
  } catch {
    await chrome.action.setBadgeText({ text: "" });
    await chrome.action.setTitle({ title: "Tokenscope: serviço não encontrado nesta máquina" });
  }
}

chrome.runtime.onInstalled.addListener(() => {
  chrome.alarms.create("badge", { periodInMinutes: 2 });
  updateBadge();
});
chrome.runtime.onStartup.addListener(updateBadge);
chrome.alarms.onAlarm.addListener((a) => { if (a.name === "badge") updateBadge(); });
chrome.runtime.onMessage.addListener((msg) => { if (msg === "refresh-badge") updateBadge(); });
