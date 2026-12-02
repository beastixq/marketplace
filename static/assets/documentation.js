"use strict";

async function loadReadme() {
  const message = document.getElementById("document-message");
  const article = document.getElementById("readme");

  try {
    const response = await fetch("/documentation/raw", { cache: "no-store" });
    if (!response.ok) throw new Error("README unavailable");

    const markdown = window.markdownit({ html: false });
    article.innerHTML = markdown.render(await response.text());

    // Only exported diagrams and the OpenAPI spec are available from this
    // server. Other repository-relative file references remain readable text.
    for (const link of article.querySelectorAll("a[href]")) {
      const href = link.getAttribute("href");
      if (href === "api/openapi.yaml") {
        link.href = "/api/v2/docs/openapi.yaml";
      } else if (!/^(?:https?:\/\/|\/|#|diagrams\/out\/)/i.test(href)) {
        link.removeAttribute("href");
        link.title = href;
      }
    }

    message.hidden = true;
  } catch {
    message.textContent = "Не удалось загрузить документацию. Обновите страницу или откройте исходный Markdown.";
  }
}

loadReadme();
