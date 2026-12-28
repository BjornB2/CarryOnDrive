import { setupDutch } from "./welcome.mjs";
import { chromium } from "playwright-core";
import { once } from "node:events";
import { spawn } from "node:child_process";
import { resolve } from "node:path";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
import assert from "node:assert/strict";

if (!process.argv[2])
  throw Error("Gebruik node tests/kiwix.mjs <installatiemap>");
const editionId = "wikivoyage-nl-all-nopic";
const dir = resolve(process.argv[2]);
const exe = dir + "/Launchers/CarryOnDrive";
assert.ok(existsSync(exe));
const local = resolve(mkdtempSync("out/kiwix-browser-"));
writeFileSync(local + "/open", '#!/bin/sh\numask 077\necho "$1" > "$0.url"\n', {
  mode: 0o700,
});
let step = "Chrome starten";
const mark = (s) => {
  step = s;
  console.log(s);
};
const browser = await chromium.launch({
  channel: "chrome",
  args: ["--disable-background-networking"],
});
async function verify(offline) {
  const phase = offline ? "restart" : "install";
  const context = await browser.newContext({
    locale: "nl-NL",
    serviceWorkers: "block",
    viewport: { width: offline ? 390 : 1280, height: 910 },
  });
  context.setDefaultTimeout(20000);
  let forbidden = 0;
  await context.route("**/*", (route) => {
    const u = new URL(route.request().url());
    if (u.hostname !== "127.0.0.1") return route.abort();
    if (offline && /^\/api\/wiki\/(refresh|download)$/.test(u.pathname)) {
      forbidden++;
      return route.abort();
    }
    return route.continue();
  });
  const app = await context.newPage();
  const proc = spawn(exe, [], {
    env: { ...process.env, PATH: local },
    stdio: "ignore",
  });
  const exit = once(proc, "exit");
  const quit = app.getByRole("button", { name: "Afsluiten", exact: true });
  try {
    mark(phase + " · launcher");
    const link = local + "/open.url";
    for (let i = 0; i < 300 && !existsSync(link); i++) await delay(50);
    const target = readFileSync(link, "utf8").trim();
    unlinkSync(link);
    assert.equal(new URL(target).hostname, "127.0.0.1");
    await app.goto(target);
    await setupDutch(app);
    if (!offline)
      await app
        .getByRole("button", { name: "Content beheren", exact: true })
        .click();
    if (!offline)
      await app
        .getByRole("button", { name: "Losse content", exact: true })
        .click();
    if (!offline && !existsSync(dir + "/Apps/kiwix-serve")) {
      mark("Kiwix-lezer ophalen");
      await app.getByText("Lezer ophalen", { exact: true }).click();
      await app
        .getByText("Kiwix-lezer voor deze computer")
        .waitFor({ state: "hidden", timeout: 130000 });
      assert.ok(existsSync(dir + "/Apps/kiwix-serve"));
    }
    if (!offline) {
      mark("Kiwix-catalogus");
      const [refresh] = await Promise.all([
        app.waitForResponse(
          (r) => new URL(r.url()).pathname === "/api/wiki/refresh",
          { timeout: 95000 },
        ),
        app.getByTestId("wiki-refresh").click(),
      ]);
      assert.ok(refresh.ok());
      const entry = (await refresh.json()).Books.find(
        (b) => b.Name === "wikivoyage_nl_all" && b.Flavour === "nopic",
      );
      assert.ok(
        entry &&
          entry.Language === "nld" &&
          entry.Size > 0 &&
          entry.Size < 100e6,
        "onverwachte Wikivoyage-editie",
      );
      console.log("Wikivoyage NL", (entry.Size / 1e6).toFixed(2), "MB");
      await app
        .getByLabel("Categorie", { exact: true })
        .selectOption("wikivoyage");
      await app.getByRole("checkbox", { name: "Nederlands" }).check();
      const edition = app.getByTestId("wiki-" + editionId);
      await edition.waitFor({ timeout: 95000 });
      await edition.check();
      await app.screenshot({ path: "out/kiwix-selection.png" });
      mark(editionId + " downloaden");
      await app.getByTestId("wiki-download").click();
    }
    if (!offline)
      await app
        .getByRole("button", { name: "Bibliotheek", exact: true })
        .click();
    if (offline)
      await app
        .getByRole("button", { name: "Bibliotheek", exact: true })
        .click();
    const open = app.getByTestId("wiki-open-" + editionId).first();
    await open.waitFor({ timeout: offline ? 20000 : 900000 });
    assert.ok(
      await app.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
      "horizontale overloop",
    );
    await app.screenshot({ path: "out/kiwix-" + phase + ".png" });
    mark(phase + " · Kiwix openen");
    const [viewer] = await Promise.all([
      context.waitForEvent("page", { timeout: 45000 }),
      open.click(),
    ]);
    await viewer.waitForURL((u) => u.hostname === "127.0.0.1");
    assert.notEqual(new URL(viewer.url()).origin, new URL(app.url()).origin);
    const frame = viewer.frameLocator("#content_iframe");
    const body = frame.locator("body");
    await body.waitFor();
    await frame.locator("a[href]").first().waitFor({ state: "attached" });
    mark(phase + " · zoeken op Amsterdam");
    const search = viewer.locator("#kiwixsearchbox");
    await search.fill("Amsterdam");
    await search.press("Enter");
    await viewer.waitForFunction(() =>
      document.querySelector("#content_iframe")?.src.includes("/search?"),
    );
    await frame.locator("a[href]").first().waitFor({ state: "attached" });
    const hit = frame
      .locator("a[href]")
      .filter({ hasText: /^\s*Amsterdam\s*$/i })
      .first();
    await hit.waitFor();
    await viewer.screenshot({ path: "out/kiwix-search-" + phase + ".png" });
    mark(phase + " · interne link naar Amsterdam");
    await hit.click();
    await frame
      .locator("h1")
      .filter({ hasText: /Amsterdam/i })
      .first()
      .waitFor();
    await body
      .getByText(/Nederland|Noord-Holland|hoofdstad/i)
      .first()
      .waitFor();
    const article = await body.innerText();
    assert.ok(article.length > 120);
    assert.match(
      article,
      /reizen|arriveren|bekijken|overnachten|vliegtuig|vervoer/i,
    );
    assert.ok(
      viewer.frames().some((f) => f.url().includes("wikivoyage_nl_all_nopic")),
    );
    await viewer.screenshot({ path: "out/kiwix-article-" + phase + ".png" });
    assert.equal(forbidden, 0);
    await viewer.close();
    mark(phase + " · afsluiten");
    await quit.click();
    assert.equal(
      (await Promise.race([exit, delay(12000, null, { ref: false })]))?.[0],
      0,
    );
  } catch (e) {
    for (const [index, p] of context.pages().entries())
      await p
        .screenshot({
          path: "out/kiwix-failure-" + index + ".png",
          timeout: 3000,
        })
        .catch(() => {});
    if (proc.exitCode === null) {
      await quit.click({ timeout: 1500 }).catch(() => {});
      await Promise.race([exit, delay(3000, null, { ref: false })]);
    }
    throw e;
  } finally {
    if (existsSync(local + "/open.url")) unlinkSync(local + "/open.url");
    if (proc.exitCode === null) proc.kill();
    await context.close();
  }
}
try {
  if (process.env.COD_RESTART_ONLY !== "1") await verify(false);
  await verify(true);
  console.log(
    "PASS Wikivoyage NL · lokaal zoeken en lezen na herstart zonder opnieuw ophalen",
  );
} catch (e) {
  // Geen opstartgeheim, sessie of tijdelijk Kiwix-adres in de testuitvoer.
  console.error("FAIL", step, e.name, "· zie out/kiwix-failure-*.png");
  process.exitCode = 1;
} finally {
  await browser.close();
}
