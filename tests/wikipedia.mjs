import { setupDutch } from "./welcome.mjs";
import { statSync } from "node:fs";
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
  throw Error("Gebruik node tests/wikipedia.mjs <installatiemap>");
const editionId =
  process.env.COD_NOPIC === "1"
    ? "nl-all-nopic"
    : process.env.COD_ALL_NL === "1"
      ? "nl-all-mini"
      : process.env.COD_TOP_MAXI === "1"
        ? "nl-top-maxi"
        : "nl-top-mini";
const dir = resolve(process.argv[2]);
const exe = dir + "/Launchers/CarryOnDrive";
assert.ok(existsSync(exe));
const local = resolve(mkdtempSync("out/wiki-browser-"));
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
    viewport: { width: 1280, height: 910 },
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
    if (!offline && process.env.COD_RESUME === "1") {
      const saved = JSON.parse(
        readFileSync(dir + "/Updates/wiki.json", "utf8"),
      );
      assert.equal(saved.Name, "wikipedia_nl_all");
      assert.equal(saved.Flavour, "nopic");
      assert.match(saved.Digest, /^[0-9a-f]{64}$/);
      const part = dir + "/Updates/staging/" + saved.Digest + ".part";
      const previous = statSync(part);
      const bar = app.locator(".wk-progress progress");
      await bar.waitFor();
      assert.equal(Number(await bar.getAttribute("value")), previous.size);
      assert.equal(Number(await bar.getAttribute("max")), saved.Size);
      mark("Hervatten vanaf " + previous.size + " van " + saved.Size);
      await app.getByText("Hervatten", { exact: true }).click();
      for (let i = 0; i < 120; i++) {
        await delay(500);
        if (!existsSync(part)) break;
        const current = statSync(part);
        assert.equal(current.ino, previous.ino);
        assert.ok(current.size >= previous.size);
        if (current.size > previous.size) {
          mark("Zelfde bestand groeit naar " + current.size);
          break;
        }
      }
    } else if (!offline) {
      mark("Kiwix-catalogus");
      if (editionId === "nl-top-mini")
        await app.getByTestId("wiki-refresh").click();
      const edition = app.getByTestId("wiki-" + editionId);
      await edition.waitFor({ timeout: 95000 });
      await edition.check();
      await app.screenshot({ path: "out/wiki-selection.png" });
      mark(editionId + " downloaden");
      await app.getByTestId("wiki-download").click();
      if (editionId.startsWith("nl-all-")) {
        await app.getByText("Pauzeren", { exact: true }).click();
        await app.getByText("Hervatten", { exact: true }).waitFor();
        mark("Pauze bevestigd");
        await app.getByText("Hervatten", { exact: true }).click();
      }
    }
    if (!offline)
      await app
        .getByRole("button", { name: "Bibliotheek", exact: true })
        .click();
    if (offline && process.env.COD_CHECK_PAUSED === "1") {
      const saved = JSON.parse(
        readFileSync(dir + "/Updates/wiki.json", "utf8"),
      );
      const n = statSync(
        dir + "/Updates/staging/" + saved.Digest + ".part",
      ).size;
      await app.getByRole("button", { name: "Content beheren" }).click();
      await app.getByText("Hervatten", { exact: true }).waitFor();
      const bar = app.locator(".wk-progress progress").first();
      assert.equal(Number(await bar.getAttribute("value")), n);
      assert.equal(Number(await bar.getAttribute("max")), saved.Size);
      await app
        .getByRole("button", { name: "Bibliotheek", exact: true })
        .click();
      console.log("PASS opgeslagen voortgang", n / 1e6, "MB");
    }
    if (offline)
      await app
        .getByRole("button", { name: "Bibliotheek", exact: true })
        .click();
    const open = app.getByTestId("wiki-open-" + editionId).first();
    await open.waitFor({ timeout: offline ? 20000 : 900000 });
    assert.equal(await app.locator('[data-testid^="wiki-pwa-"]').count(), 0);
    await app.screenshot({ path: "out/wiki-" + phase + ".png" });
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
    if (editionId.startsWith("nl-all-")) {
      await search.fill("Amsterda");
      await search.press("m");
    }
    const hit = editionId.startsWith("nl-all-")
      ? viewer.getByText("Amsterdam", { exact: true }).first()
      : frame
          .locator("a[href]")
          .filter({ hasText: /^\s*Amsterdam\s*$/i })
          .first();
    await hit.waitFor();
    await viewer.screenshot({ path: "out/wiki-search-" + phase + ".png" });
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
    assert.ok((await body.innerText()).length > 120);
    await viewer.screenshot({ path: "out/wiki-article-" + phase + ".png" });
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
          path: "out/wiki-failure-" + index + ".png",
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
    "PASS Wikipedia · lokaal zoeken en lezen na herstart zonder opnieuw ophalen",
  );
} catch (e) {
  // Geen opstartgeheim, sessie of tijdelijk Kiwix-adres in de testuitvoer.
  console.error("FAIL", step, e.name, "· zie out/wiki-failure-*.png");
  process.exitCode = 1;
} finally {
  await browser.close();
}
