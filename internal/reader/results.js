(() => {
  const frame = document.getElementById("content_iframe");
  if (!frame) return;
  const toolbar = document.getElementById("kiwixtoolbar");
  if (toolbar) {
    const nl =
      new URLSearchParams(location.search).get("userlang") === "nl" ||
      (!new URLSearchParams(location.search).has("userlang") &&
        localStorage.getItem("userlang") === "nl");
    const back = document.createElement("button");
    back.type = "button";
    back.id = "cod-return";
    back.title = nl ? "Terug naar CarryOnDrive" : "Back to CarryOnDrive";
    back.setAttribute("aria-label", back.title);
    const wordmark = document.createElement("span");
    wordmark.textContent = "CarryOnDrive";
    back.append(wordmark);
    back.addEventListener("click", () => {
      // Keep opener isolated from ZIM content. The browser restores the previous tab.
      window.close();
      setTimeout(() => {
        if (!window.closed)
          window.alert(
            nl
              ? "Je browser kan dit tabblad niet sluiten. Sluit het zelf om terug te gaan naar CarryOnDrive."
              : "Your browser cannot close this tab. Close it manually to return to CarryOnDrive.",
          );
      }, 350);
    });
    toolbar.prepend(back);
  }
  frame.style.colorScheme = "light";
  const root = new URL("./", location.href);
  function applyStyle(doc) {
    if (doc.getElementById("cod-article")) return;
    const classes = doc.documentElement.classList;
    for (const mode of ["os", "night"]) {
      classes.replace(
        "skin-theme-clientpref-" + mode,
        "skin-theme-clientpref-day",
      );
    }
    if (doc.querySelector(".v-application.v-theme--dark")) {
      for (const element of doc.querySelectorAll(".v-theme--dark")) {
        element.classList.replace("v-theme--dark", "v-theme--light");
      }
    }
    const css = doc.createElement("link");
    css.id = "cod-article";
    css.rel = "stylesheet";
    css.href = new URL("skin/cod-article.css", root).href;
    doc.head.appendChild(css);
  }
  function stylePage() {
    const doc = frame.contentDocument;
    if (!doc || doc.location.origin !== root.origin) return;
    if (doc.location.pathname.startsWith(root.pathname + "content/")) {
      // Some apps mount their first text or map after the load event.
      const interactive =
        "canvas, [role=application], embed, object[type='application/pdf']";
      const text = "p, h1, h2, article, main, a[href]";
      if (!doc.body || doc.contentType !== "text/html") return;
      const observer = new MutationObserver(() => {
        if (doc.querySelector(interactive)) {
          doc.getElementById("cod-article")?.remove();
          observer.disconnect();
        } else if (
          !doc.getElementById("cod-article") &&
          doc.querySelector(text)
        ) {
          applyStyle(doc);
        }
      });
      observer.observe(doc.body, { childList: true, subtree: true });
      setTimeout(() => observer.disconnect(), 8000);
      if (!doc.querySelector(interactive) && doc.querySelector(text))
        applyStyle(doc);
      return;
    }
    if (
      doc.location.pathname !== root.pathname + "search" ||
      !doc.querySelector(".results") ||
      doc.getElementById("cod-results")
    )
      return;
    // Close title suggestions once the submitted search has loaded.
    const box = document.getElementById("kiwixsearchbox");
    if (
      box &&
      document.activeElement === box &&
      box.value === new URL(doc.URL).searchParams.get("pattern")
    ) {
      box.blur();
    }
    const style = doc.createElement("link");
    style.id = "cod-results";
    style.rel = "stylesheet";
    style.href = new URL("skin/cod-results.css", root).href;
    doc.head.appendChild(style);
  }
  frame.addEventListener("load", stylePage);
  stylePage();
})();
