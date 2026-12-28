import { launchBrowser } from "./browser.mjs";
import { createServer } from "vite";
import assert from "node:assert/strict";
import { advice } from "../web/model-advice.ts";
const models = [4, 9].map((n) => ({
  Name: "ai-qwen-35-" + n + "b-mlx",
  ID: "model" + n,
  Title: n + "B MLX",
  Size: n === 4 ? 3973305013 : 8903014758,
}));
const host = {
  System: "darwin / arm64",
  Memory: 24 * 2 ** 30,
  Available: 12 * 2 ** 30,
  Supported: false,
  Packages: models,
};
for (const m of models) {
  assert(["ok", "tight"].includes(advice(m, host, true)[0]));
  assert.equal(
    advice(m, { ...host, System: "windows / amd64" }, true)[0],
    "other",
  );
  assert.equal(advice(m, { ...host, Available: 1e9 }, true)[0], "low");
}
const server = await createServer({
  root: "web",
  server: { host: "127.0.0.1", port: 0, watch: null, hmr: false },
  logLevel: "error",
});
await server.listen();
const browser = await launchBrowser();
try {
  const p = await browser.newPage({ locale: "nl-NL" });
  p.setDefaultTimeout(5000);
  const url = server.resolvedUrls.local[0];
  let saves = 0,
    batch,
    configured = false,
    calls = [],
    errors = [];
  p.on("pageerror", (e) => errors.push(String(e)));
  const state = {
    Books: [
      {
        ID: "starter",
        Name: "energypedia_en_all",
        Title: "Energypedia",
        Language: "eng",
        Category: "references",
        File: "e.zim",
        Size: 1e9,
        Flavour: "maxi",
        Date: "2026-03",
      },
    ],
    Installed: [],
    Queue: [],
    Job: { Status: "idle" },
    Writable: true,
    Reader: true,
  };
  await p.route("**/*", (r) => {
    const req = r.request();
    if (!req.url().startsWith(url)) return r.abort();
    if (!req.url().includes("/api/")) return r.continue();
    const path = req.url().split("/api/")[1];
    calls.push(path);
    if (path === "preferences" && req.postData()) {
      saves++;
      configured = true;
    }
    if (path === "wiki/batch") {
      batch = req.postDataJSON();
      state.Job = {
        ID: "model4",
        Status: "downloading",
        Size: 100,
        Received: 35,
      };
    }
    const fixture = {
      preferences: {
        Language: "nl",
        Preferred: ["nld", "eng"],
        Countries: [],
        Regions: { NL: "EU" },
        FirstRun: !configured,
        Connection: configured ? "auto" : "",
      },
      status: {
        Mode: "write",
        Free: 50e9,
        Total: 90e9,
        Path: "/test",
        ID: "fixture",
      },
      ai: host,
      chats: [],
      session: "test",
      connection: { State: "online", Unavailable: [] },
      library: { Coverage: {} },
      composition: { Level: "standard", Profiles: [], Manual: {} },
      "wiki/state": state,
      "wiki/setup-catalogue": state,
      "wiki/progress": state.Job,
    };
    return r.fulfill({
      json: path.startsWith("packs?") ? [] : (fixture[path] ?? {}),
    });
  });
  const action = (name) =>
    p
      .locator(".pref-actions")
      .getByRole("button", { name, exact: true })
      .click();
  const next = () => action("Volgende");
  try {
    await p.goto(url + "#test");
    for (let i = 0; i < 3; i++) await next();
    assert.equal(await p.locator(".fit-other").count(), 0);
    const model = p.locator(".model-choice input").first();
    await model.check();
    await next();
    await p.locator(".profile-choice input[aria-label=Starter]").check();
    await action("Terug");
    assert(await model.isChecked());
    await next();
    assert(
      await p.locator(".profile-choice input[aria-label=Starter]").isChecked(),
    );
    await next();
    assert.equal(saves, 0);
    assert(!batch);
    await p.getByText(/Naar verwachting vrij/).waitFor();
    await action("Aan de slag");
    await p.locator(".setup-tips").waitFor();
    assert.deepEqual(batch, ["model4", "starter"]);
    assert.equal(saves, 1);
    assert.equal(await p.locator(".setup-tips button").count(), 7);
    await action("Naar de hoofdpagina");
    await p.locator(".wk-progress progress").first().waitFor();
    await p.reload();
    await p.locator(".mode").waitFor();
    assert.equal(await p.locator(".welcome").count(), 0);
    configured = false;
    batch = null;
    calls = [];
    await p.reload();
    await next();
    await next();
    await p.locator(".offline-choice input").check();
    await next();
    await action("Later instellen");
    await action("Later instellen");
    await action("Aan de slag");
    await p.locator(".setup-tips").waitFor();
    assert(!batch);
    assert(!calls.includes("wiki/setup-catalogue"));
    state.Job = { Status: "idle" };
    const destinations = [
      "Documenten",
      "Kaarten",
      "AI-index",
      "Eigen bestanden",
      "Voorraadplanner",
      "LoRa",
      "Software",
    ];
    await p.addInitScript(() => {
      Object.defineProperty(navigator, "serial", { value: undefined });
      Object.defineProperty(navigator, "clipboard", {
        value: {
          writeText: async (text) => {
            window.copied = text;
          },
        },
      });
    });
    const radios = [0, 1].map((i) => ({
      Ready: true,
      Present: true,
      Total: 100,
      URL: url + "flash/" + i,
      Store: url+"store", APKURL: url+"apk",
      ClientURL: url + "client/" + i,
      BrowserInstallers: [{ ID: "test", Title: "Brave" }],
    }));
    await p.route("**/api/packs?id=*", (r) => r.fulfill({ json: radios }));
    for (const [index, name] of destinations.entries()) {
      configured = false;
      await p.reload();
      await next();
      await next();
      await next();
      await action("Later instellen");
      await action("Later instellen");
      await action("Aan de slag");
      await p.locator(".setup-tips button").nth(index).click();
      await p
        .locator("button[aria-pressed=true]")
        .filter({ hasText: name })
        .first()
        .waitFor();
      if (name === "LoRa") {
        for (const [i, radio] of radios.entries()) {
          const row = p.locator(".radio-row[data-pack='" + i + "']");
          await row.getByText("Link kopiëren", { exact: true }).first().click();
          assert.equal(await p.evaluate(() => window.copied), radio.URL);
          assert.equal(
            await row.locator(".radio-copy input").last().inputValue(),
            radio.ClientURL,
          );
          await row.getByText(/Installer opslaan.*Brave/).waitFor();
        }
      }
      assert(!batch);
    }
    Object.assign(host, {
      Active: "ai-qwen-35-4b-mlx",
      Files: models.map(m=>({...m,Ready:true})),
      Writable:true,Automatic:true,Available:7e9,Personal:true,
      Loaded:"ai-qwen-35-4b-mlx",
      Supported: true,
    });
    configured = true;
    await p.addInitScript(() => {
      const orig = window.fetch;
      window.fetch = (url, opts) => {
        if (String(url) != "/api/ask") return orig(url, opts);
        const text = Array.from(
          { length: 36 },
          (_, i) => String(i + 1) + ". City " + i,
        ).join("\n");
        return Promise.resolve(
          new Response(
            new ReadableStream({
              start(c) {
                const send = (o) =>
                  c.enqueue(new TextEncoder().encode(JSON.stringify(o) + "\n"));
                send({ delta: text });
                setTimeout(() => {
                  send({ answer: text + "\nFINISH" });
                  c.close();
                }, 3500);
              },
            }),
            { headers: { "Content-Type": "application/x-ndjson" } },
          ),
        );
      };
    });
    await p.reload();
    const panel=p.locator(".model-control");
    await panel.locator("summary").click();
    assert((await panel.innerText()).includes("Geladen"));
    await panel.locator("select").selectOption("ai-qwen-35-9b-mlx");
    await panel.locator("[role=alert]").waitFor();
    assert(await panel.locator("button").isDisabled());
    await p.route("**/api/ai-settings",r=>{
      const data=r.request().postDataJSON();assert.equal(data.Personal,true);
      Object.assign(host,data,{Active:data.Model,Loaded:""});
      return r.fulfill({json:host});
    });
    await panel.locator("select").selectOption("ai-qwen-35-4b-mlx");
    await panel.locator("button").click();
    await panel.getByText(/Laadt bij je volgende vraag/).waitFor();
    assert.equal(host.Automatic,false);
    await panel.locator("summary").click();
    const field = p.locator(".local-ai textarea");
    const nav = async (re) =>
      p.locator(".drive-nav button").filter({ hasText: re }).first().click();
    assert.equal(await p.locator(".ai-question").count(), 0);
    await p.locator(".local-ai .ai-tools select").first().selectOption("chat");
    await field.fill(
      "Geef een genummerde lijst van 25 Europese steden, elk op een eigen regel.",
    );
    await field.press("Enter");
    await p.locator(".ai-question").first().waitFor({ timeout: 90000 });
    await p.waitForTimeout(1000);
    await p.waitForFunction(
      () =>
        document.querySelector(".ai-transcript")?.innerText.includes("City 16"),
      null,
      { timeout: 50000 },
    );
    await nav(/Bibliotheek/);
    await p.waitForTimeout(300);
    await nav(/Zoeken \/ AI/);
    await p.waitForTimeout(600);
    await p
      .getByText("FINISH", { exact: false })
      .first()
      .waitFor({ timeout: 6000 });
    await p.waitForFunction(
      () =>
        !document.querySelector(".ai-progress") &&
        !Array.from(
          document.querySelectorAll(".local-ai button[type=submit]"),
        ).some((x) => /Stop/.test(x.textContent)),
      null,
      { timeout: 90000 },
    );
    const el = p.locator(".ai-transcript");
    const top = await el.evaluate((x) => {
      x.scrollTop = 42;
      return x.scrollTop;
    });
    await p.waitForTimeout(180);
    await nav(/Bibliotheek/);
    await nav(/Zoeken \/ AI/);
    await el.waitFor();
    await p.waitForTimeout(400);
    assert(
      top > 0 && Math.abs((await el.evaluate((x) => x.scrollTop)) - top) < 2,
    );
    await p.getByText("Nieuw gesprek", { exact: true }).click();
    await nav(/Bibliotheek/);
    await nav(/Zoeken \/ AI/);
    await field.waitFor();
    assert.equal(await p.locator(".ai-question").count(), 0);
    assert(calls.includes("mcp-plan"));
    await nav(/Hulpmiddelen/);
    const profile = p.getByLabel(/Landrichtlijn/);
    for (const [code, litres] of [
      ["DE", 20],
      ["NL", 9],
      ["NO", 20],
      ["BE", 9],
    ]) {
      await profile.selectOption(code);
      await p
        .locator(".sup-line")
        .first()
        .getByText(new RegExp("Nog " + litres + " "))
        .waitFor();
    }
    assert.deepEqual(errors, []);
    console.log("M10 wizard offline fixtures OK");
  } catch (e) {
    console.error(errors, (await p.locator("body").innerText()).slice(-480));
    throw e;
  }
} finally {
  await browser.close();
  await server.close();
}
