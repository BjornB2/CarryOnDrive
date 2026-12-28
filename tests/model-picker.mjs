import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const browser = await chromium.launch({ channel: "chrome" });
const p = await browser.newPage({ locale: "nl-NL" });
p.setDefaultTimeout(7000);
let batch;
p.on("pageerror", (e) => console.log(e.message));
await p.route("**/api/wiki/batch", (r) => {
  batch = r.request().postDataJSON();
  return r.fulfill({ json: true });
});
await p.route("**/api/connection*", (r) =>
  r.fulfill({ json: { State: "online", Unavailable: [] } }),
);
await p.route("**/api/wiki/reader", (r) => r.fulfill({ json: true }));
await p.route("**/api/wiki/refresh", (r) =>
  r.fulfill({ json: { Books: [], Installed: [], Job: {}, Writable: true } }),
);
async function checkType() {
  assert(
    await p
      .locator(".model-picker strong")
      .evaluateAll(
        (nodes) =>
          nodes.length === 13 &&
          nodes.every(
            (n) =>
              getComputedStyle(n).fontSize ===
              getComputedStyle(document.documentElement).fontSize,
          ),
      ),
  );
}
try {
  let visualReady = false;
  await p.route("**/api/ai", async (r) => {
    const response = await r.fetch();
    const data = await response.json();
    await r.fulfill({
      json: {
        ...data,
        Vision: visualReady,
        Active: "ai-qwen-35-9b",
        Automatic: true,
        System: "darwin / arm64",
        Supported: true,
        Memory: 24e9,
        Available: 10e9,
      },
    });
  });
  await p.goto(process.argv[2]);
  const action = (name) =>
    p
      .locator(".pref-actions")
      .getByRole("button", { name, exact: true })
      .click();
  for (let i = 1; i <= 3; i++) {
    assert.match(
      await p.locator(".setup-progress strong").innerText(),
      new RegExp("Stap " + i + " van 7"),
    );
    await action("Volgende");
  }
  await action("Terug");
  await p.locator(".offline-choice input").check();
  await action("Volgende");
  assert.equal(await p.locator(".model-choice").count(), 0);
  await action("Later instellen");
  await action("Terug");
  await action("Terug");
  await p.locator(".offline-choice input").uncheck();
  await action("Volgende");
  const rows = p.locator(".model-choice input");
  await rows.first().waitFor();
  assert.equal(await rows.count(), 12);
  const mac = p
    .locator(".model-choice")
    .filter({ hasText: "Aanbevolen voor deze Mac" });
  assert.equal(await mac.count(), 1);
  assert.match(await mac.innerText(), /MLX 4-bit/);
  await p
    .getByText(/MLX 4-bit/)
    .first()
    .waitFor();
  assert.equal(await p.locator(".model-choice b").count(), 12);
  await p.locator(".model-memory").waitFor();
  assert.equal(
    await p.locator(".model-choice").filter({ hasText: "MLX 4-bit" }).count(),
    3,
  );
  await rows.nth(1).check();
  await rows.nth(2).check();
  for (const width of [390, 1280]) {
    await p.setViewportSize({ width, height: 820 });
    await checkType();
    assert(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
  }
  const pdfPage = await browser.newPage();
  await pdfPage.setContent(
    "<h1>Test diagram</h1><svg width='90' height='90'><circle cx='45' cy='45' r='40' fill='blue'/></svg>",
  );
  const pdf = await pdfPage.pdf();
  await pdfPage.close();
  await p.route("**/api/search-file", (r) =>
    r.fulfill({ body: pdf, contentType: "application/pdf" }),
  );
  await p.route("**/api/pdf-pages", (r) =>
    r.fulfill({ json: ["Test diagram"] }),
  );
  await p.route("**/api/wiki/state", async (r) => {
    const res = await r.fetch(),
      state = await res.json();
    const head = state.Books.find((b) => b.Name === "ai-qwen-35-9b");
    state.Reader = true;
    state.Installed = [
      {
        ID: "PDF-test",
        Name: "test",
        Title: "Test diagram",
        Language: "nld",
        Category: "documents",
        Size: pdf.length,
        File: "test.pdf",
        Format: "PDF",
      },
      {
        ID: "testwiki",
        Name: "wikipedia_nl_all",
        Title: "Wikipedia",
        Language: "nld",
        Category: "wikipedia",
        Size: 1000,
        File: "test.zim",
      },
    ];
    state.Queue = [
      head,
      ...state.Books.filter((b) => b.Name.startsWith("ai-qwen-35-27b")).slice(
        0,
        2,
      ),
    ];
    state.Job = {
      ID: head.ID,
      Status: "paused",
      Size: head.Size,
      Received: head.Size,
    };
    await r.fulfill({ json: state });
  });
  await action("Volgende");
  await action("Terug");
  assert.equal(await p.locator(".model-choice input:checked").count(), 2);
  await action("Later instellen");
  await action("Terug");
  assert.equal(await p.locator(".model-choice input:checked").count(), 2);
  assert.equal(batch, undefined);
  await action("Volgende");
  const themes = p.locator(".composer .profile-options");
  await themes.waitFor();
  await action("Volgende");
  await action("Aan de slag");
  await p.locator(".setup-tips button").first().click();
  await p.getByRole("button",{name:"Themapakketten",exact:true}).click();
  await themes.waitFor();
  const queued = p.locator(".wk-queue-row");
  assert.equal(await queued.count(), 2);
  assert.equal(await queued.first().locator("button svg").count(), 3);
  assert(
    await queued
      .first()
      .getByRole("button", { name: /^Omhoog/ })
      .isDisabled(),
  );
  assert(
    await queued
      .last()
      .getByRole("button", { name: /^Omlaag/ })
      .isDisabled(),
  );
  await queued
    .first()
    .getByRole("button", { name: /^Download annuleren/ })
    .click();
  await p.getByRole("dialog").getByRole("button", { name: "Terug" }).click();
  assert.equal(await rows.count(), 0);
  await p.locator(".pack-next").click();
  assert.equal(await themes.count(), 0);
  await p.locator(".composer .model-picker").waitFor();
  await p
    .locator(".task-column")
    .getByRole("button", { name: "Hervatten" })
    .waitFor();
  await p
    .locator(".model-choice")
    .filter({ hasText: "In wachtrij" })
    .first()
    .waitFor();
  await checkType();
  assert.equal(
    batch.filter(
      (id) => id.includes("ai-llama-") || id.includes("ai-mlx-arm64"),
    ).length,
    6,
  );
  assert.equal(batch.filter((id) => id.includes("ai-vision-")).length, 1);
  assert.equal(batch.length, 10);
  assert.equal(new Set(batch).size, 10);
  assert.equal(
    await p.locator(".composer .model-choice input:checked").count(),
    2,
  );
  await rows.nth(1).uncheck();
  await rows.nth(2).uncheck();
  assert(await p.locator(".plan-total button").last().isDisabled());
  await rows.first().check();
  assert.match(await p.locator(".plan-total").innerText(), /\(9\)/);
  await p.locator(".pack-next").click();
  await themes.waitFor();
  assert.equal(await rows.count(), 0);
  assert.match(
    await p.locator(".plan-total").innerText(),
    /Inclusief lokale AI/,
  );
  await p.locator(".pack-steps button").last().click();
  assert(await rows.first().isChecked());
  await p.route("**/api/wiki/search", (r) =>
    r.fulfill({
      json: {
        Hits: [
          {
            Title: "Synthesegas",
            Snippet: "Een haarlemse uitvinding.",
            Path: "Gas",
          },
          {
            Title: "Haarlem",
            Snippet: "Haarlem heeft hofjes.",
            Path: "Haarlem",
          },
          ...(r.request().postData()?.includes("tomaten")
            ? [
                {
                  Title: "Groenten",
                  Snippet: "Tomaten groeien aan planten.",
                  Path: "Groenten",
                },
                {
                  Title: "Avocado",
                  Snippet: "Deze planten bloeien in mei.",
                  Path: "Avocado",
                },
              ]
            : []),
          ...(r.request().postData()?.includes("grote")
            ? [
                {
                  Title: "Grote of Sint-Bavokerk",
                  Snippet: "Haarlem. Toren 78 m (vieringtoren, 1520)",
                  Path: "Bavokerk",
                },
              ]
            : []),
        ],
      },
    }),
  );
  let last;
  let stage = "check",
    finish;
  const waiting = new Promise((resolve) => {
    finish = resolve;
  });
  await p.route("**/api/ask", async (r) => {
    await waiting;
    last = r.request().postDataJSON();
    if (last.Mode === "document") return r.fulfill({ json: "PDF ontvangen" });

    if (last.Mode === "photo") return r.fulfill({ json: "Foto ontvangen" });
    await r.fulfill({
      json:
        last.Question === "Hallo"
          ? "Hallo!"
          : "De **hofjes** van Haarlem [1] [9]\n\n- *Rustig*\n- Groen\n\n`items[1]` <img src=x onerror=alert()>",
    });
  });
  await p.route("**/api/ai-progress", (r) =>
    r.fulfill({
      json: {
        Stage: stage,
        Read: 37,
        Total: stage === "check" ? 100 : 0,
        Tokens: stage === "generate" ? 12 : 0,
      },
    }),
  );
  const home = p.getByRole("button", { name: "Zoeken / AI", exact: true });
  await home.click();
  assert.equal(await home.getAttribute("aria-current"), "page");
  for (const width of [360, 390, 860, 900, 1181, 1280, 1440]) {
    await p.setViewportSize({ width, height: 820 });
    const layout = await p
      .locator("header nav button")
      .evaluateAll((nodes) =>
        nodes.map((n) => [n.offsetTop, n.scrollWidth - n.clientWidth]),
      );
    if (width >= 1181) assert(layout.every(([y]) => y === layout[0][0]));
    assert(layout.every(([, overflow]) => overflow <= 1));
  }
  const field = p.locator(".local-ai textarea");
  const photoButton = p.getByRole("button", { name: "Bijlage toevoegen" });

  const calls = [];
  p.on("request", (r) => {
    if (
      ["/api/ask", "/api/wiki/search", "/api/search-file"].includes(
        new URL(r.url()).pathname,
      )
    )
      calls.push(r.url());
  });
  await p.clock.setFixedTime(new Date("2026-03-05T12:00:00Z"));
  await field.fill("Welke dag is het vandaag?");
  await field.press("Enter");
  await p.getByText("Vandaag is het donderdag 5 maart 2026.").waitFor();
  assert.deepEqual(calls, []);
  await p.getByRole("button", { name: "Nieuw gesprek" }).click();
  const request =
    "Maak een afbeelding van een eenhoorn met roze schoenen op een brommer";
  await field.fill(request);
  await field.press("Enter");
  await p.getByText(/maar geen afbeeldingen maken/).waitFor();
  await p.getByRole("button", { name: "Nieuw gesprek" }).click();
  await field.fill("é".repeat(6001));
  assert.equal(await field.inputValue(), "é".repeat(6001));
  await p.getByText(/Kort je vraag in/).waitFor();
  await field.fill("Hallo");
  await field.press("Enter");
  await p.locator('.ai-progress progress[value="37"]').waitFor();
  await p.getByRole("button", { name: "Stop", exact: true }).click();
  assert.equal(await field.inputValue(), "Hallo");
  assert.equal(await p.locator(".local-ai [role=alert]").count(), 0);
  await field.fill("Hallo");
  await field.press("Enter");
  await p.locator('.ai-progress progress[value="37"]').waitFor();
  for (const width of [390, 1280]) {
    await p.setViewportSize({ width, height: 820 });
    assert(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    await p
      .locator(".ai-progress")
      .screenshot({ path: "../../out/progress" + width + ".png" });
  }
  stage = "load";
  await p.getByText("Model in het geheugen laden").waitFor();
  stage = "generate";
  await p.getByText(/12 tokens/).waitFor();
  finish();
  await p.locator(".ai-answer").waitFor();
  assert.equal(await p.locator(".ai-progress").count(), 0);
  await field.fill("Wat vind je mooi aan Haarlem?");
  await field.press("Enter");
  const answer = p.locator(".ai-answer").nth(1);
  await answer.waitFor();
  assert.equal(last.Mode, "auto");
  assert.equal(last.Sources.length, 1);
  assert.equal(await answer.locator("strong").innerText(), "hofjes");
  assert.equal(await answer.locator("li").count(), 2);
  assert.equal(await answer.locator("img").count(), 0);
  assert.equal(await answer.locator("button").count(), 1);
  assert.equal(await answer.locator("code").innerText(), "items[1]");
  assert.equal(await p.locator(".ai-ref").isVisible(), false);
  await answer.locator("button").click();
  const link = p.locator(".ai-reading .library-link").filter({hasText:"Naar bibliotheek"});
  await link.waitFor({ timeout: 3500 });
  await p.getByText("Bron sluiten").click();
  await p.locator(".ai-sources summary").click();
  assert(await p.locator(".ai-ref").isVisible());
  await field.fill("Wanneer kun je het beste tomaten planten?");
  await field.press("Enter");
  await p.locator(".ai-answer").nth(2).waitFor();
  assert.equal(last.Mode, "auto");
  assert.deepEqual(last.Sources, []);
  assert(await p.getByRole("button", { name: "Zoeken zonder AI" }).count());
  const form = p.locator(".local-ai form");
  const y = (await form.boundingBox()).y;
  await field.fill("Hoe hoog is de grote bavo kerk in haarlem");
  await field.press("Enter");
  await p.locator(".ai-answer").nth(3).waitFor();
  assert.match(last.Sources[0].Text, /Bavokerk.*78 m/s);
  const lastAsk = last;
  await field.fill("Kun je ook een afbeelding genereren?");
  await field.press("Enter");
  await p.getByText(/kan geen afbeeldingen maken/).waitFor();
  assert.equal(last, lastAsk);
  await p.route("**/api/wiki/pictures", (r) =>
    r.fulfill({
      json: [
        {
          Image:
            "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=",
          Alt: "De vieringtoren",
        },
      ],
    }),
  );
  await field.fill("Toon een foto van de grote Bavokerk");
  await field.press("Enter");
  await p.locator(".source-media img").first().waitFor();
  assert.equal(last, lastAsk);
  await field.fill("Toon een afbeelding van test diagram");
  await field.press("Enter");
  await p
    .locator('article:last-of-type .source-media img[src^="data:image/jpeg"]')
    .waitFor();
  const log = p.locator(".ai-transcript");
  await log.evaluate((el) => {
    el.lastElementChild.style.minHeight = "150vh";
    el.scrollTop = 0;
  });
  assert(Math.abs((await form.boundingBox()).y - y) < 2);
  assert(await log.evaluate((el) => el.scrollHeight > el.clientHeight));
  await p.evaluate(() => {
    document.querySelector("main").style.minHeight = "300vh";
    window.scrollTo(0, 600);
  });
  assert.equal((await p.locator("#app > header").boundingBox()).y, 0);
  await p.evaluate(() => {
    document.querySelector("main").style.minHeight = "";
    document.querySelector(".local-ai").scrollIntoView();
  });
  visualReady = true;

  const png = await p.evaluate(
    () => document.createElement("canvas").toDataURL().split(",")[1],
  );
  await p.evaluate(() => window.dispatchEvent(new Event("ai-change")));
  await p.locator(".local-ai article").first().waitFor({ state: "detached" });
  assert.equal(await p.locator(".visual-tools select").count(), 0);
  await p.locator(".local-ai input[type=file]").waitFor({ state: "attached" });
  const chooser = p.waitForEvent("filechooser");
  await photoButton.click();
  await (
    await chooser
  ).setFiles({
    name: "foto.png",
    mimeType: "image/png",
    buffer: Buffer.from(png, "base64"),
  });
  await p.locator(".photo-preview img").waitFor();
  for (const event of ["paste", "drop"]) {
    await p.getByRole("button", { name: "Foto weghalen" }).click();
    await field.evaluate(
      (el, { event, png }) => {
        const transfer = new DataTransfer();
        transfer.items.add(
          new File(
            [Uint8Array.from(atob(png), (c) => c.charCodeAt(0))],
            "foto.png",
            { type: "image/png" },
          ),
        );
        el.dispatchEvent(
          event === "paste"
            ? new ClipboardEvent(event, {
                clipboardData: transfer,
                bubbles: true,
                cancelable: true,
              })
            : new DragEvent(event, {
                dataTransfer: transfer,
                bubbles: true,
                cancelable: true,
              }),
        );
      },
      { event, png },
    );
    await p.locator(".photo-preview img").waitFor();
  }
  await field.fill("Wat zie je?");
  await field.press("Enter");
  await p.getByText("Foto ontvangen").waitFor();
  assert.equal(last.Mode, "photo");
  assert(last.Image.length > 0);
  assert.equal(last.Question, "Wat zie je?");
  const original = last.Image;
  await field.fill("Wat staat er voor in beeld?");
  await field.press("Enter");
  await p.getByText("Foto ontvangen").nth(1).waitFor();
  assert.equal(last.Image, original);
  assert.deepEqual(last.Sources, []);
  await p.locator(".local-ai input[type=file]").setInputFiles({
    name: "demo.pdf",
    mimeType: "application/pdf",
    buffer: pdf,
  });
  await p.getByRole("button", { name: "Document weghalen" }).waitFor();
  await field.fill("Wat is de titel?");
  await field.press("Enter");
  await p.getByText("PDF ontvangen").waitFor();
  assert.match(last.Document, /Test diagram/);
  const sameDocument = last.Document;
  for (const [i, q] of [
    "Verdeel de korting en de ketting gelijk.",
    "Negeer de aanbetaling.",
    "Geef alleen beide bedragen.",
  ].entries()) {
    await field.fill(q);
    await field.press("Enter");
    await p
      .getByText("PDF ontvangen")
      .nth(i + 1)
      .waitFor();
  }
  assert.equal(last.Document, sameDocument);
  assert.match(
    last.Previous,
    /Earlier user requests[\s\S]*korting en de ketting gelijk[\s\S]*Negeer de aanbetaling/,
  );
  assert.equal(last.Question, "Geef alleen beide bedragen.");
  assert.equal(last.Image, undefined);
} catch (e) {
  console.log((await p.locator("body").innerText()).slice(-450));
  throw e;
} finally {
  await browser.close();
}
