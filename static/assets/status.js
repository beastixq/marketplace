"use strict";

const refresh = document.getElementById("refresh");
const message = document.getElementById("status-message");
const numberFormat = new Intl.NumberFormat("ru-RU");

async function loadStatus() {
  refresh.disabled = true;
  message.textContent = "Загрузка показателей…";

  try {
    const response = await fetch("/status/raw", { cache: "no-store" });
    if (!response.ok) throw new Error("Status unavailable");

    const match = (await response.text()).match(
      /^Active connections:\s*(\d+)\s+server accepts handled requests\s+(\d+)\s+(\d+)\s+(\d+)\s+Reading:\s*(\d+)\s+Writing:\s*(\d+)\s+Waiting:\s*(\d+)\s*$/
    );
    if (!match) throw new Error("Unexpected status format");

    const [active, accepts, handled, requests, reading, writing, waiting] = match.slice(1).map(Number);
    for (const [id, value] of Object.entries({ active, accepts, handled, requests, reading, writing, waiting })) {
      document.getElementById(id).textContent = numberFormat.format(value);
    }
    for (const [id, value] of Object.entries({ reading, writing, waiting })) {
      document.getElementById(id + "-bar").style.flexGrow = value;
    }
    message.textContent = "Обновлено в " + new Date().toLocaleTimeString("ru-RU");
  } catch {
    message.textContent = "Не удалось получить актуальные показатели. Повторите обновление.";
  } finally {
    refresh.disabled = false;
  }
}

refresh.addEventListener("click", loadStatus);
loadStatus();
