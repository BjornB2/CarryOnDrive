import { setupDutch } from "./welcome.mjs";
import { chromium } from "playwright-core";
import { once } from "node:events";
import { spawn } from "node:child_process";
import { resolve } from "node:path";
import { tmpdir } from "node:os";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  unlinkSync,
  writeFileSync,
  rmdirSync,
} from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
import assert from "node:assert/strict";

if (!process.argv[2]) throw Error("Geef de bestaande installatiemap op");
const exe = resolve(process.argv[2], "Launchers/CarryOnDrive");
assert.ok(existsSync(exe));
const browser = await chromium.launch({
  channel: "chrome",
  args: ["--disable-background-networking"],
});
const local = mkdtempSync(resolve(tmpdir(), "cod-mobile-"));
const link = local + "/open.url";
writeFileSync(local + "/open", '#!/bin/sh\numask 077\necho "$1" > "$0.url"\n', {
  mode: 0o700,
});
const proc = spawn(exe, [], {
  env: { ...process.env, PATH: local },
  stdio: "ignore",
});
const exit = once(proc, "exit");
let page;
let forbidden = 0;
try {
  for (let i = 0; i < 300 && !existsSync(link); i++) await delay(40);
  const url = readFileSync(link, "utf8").trim();
  unlinkSync(link);
  assert.equal(new URL(url).hostname, "127.0.0.1");
  page = await browser.newPage({ locale: "nl-NL", serviceWorkers: "block" });
  page.setDefaultTimeout(18000);
  let free = 80e9;
  await page.route("**/*", async (route) => {
    const u = new URL(route.request().url());
    if (
      u.origin !== new URL(url).origin ||
      /^\/api\/wiki\/(?!(?:state|activity)$)/.test(u.pathname)
    ) {
      forbidden++;
      return route.abort();
    }
    if (u.pathname === "/api/status") {
      const response = await route.fetch();
      return route.fulfill({
        response,
        json: { ...(await response.json()), Total: 100e9, Free: free },
      });
    }
    return route.continue();
  });
  await page.goto(url);
  await setupDutch(page);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole("button", { name: "Bibliotheek", exact: true }).click();
  await page.locator(".wk-source select").waitFor();
  const checkSelects = async () => {
    const fields = page.locator("select:visible");
    assert.ok(await fields.count());
    for (const field of await fields.all()) {
      const box = await field.boundingBox();
      assert.ok(
        box.height >= 48 &&
          box.x >= 0 &&
          box.x + box.width <= page.viewportSize().width + 1,
      );
    }
  };
  await page.locator(".wk-source select").waitFor();
  await checkSelects();
  await page.screenshot({
    path: "out/navigatie.png",
    clip: { x: 0, y: 0, width: 390, height: 458 },
  });
  await page.getByRole("button", { name: "Content beheren" }).click();
  await page
    .getByRole("button", { name: "Losse content", exact: true })
    .click();
  assert.equal(
    await page.getByLabel("Categorie", { exact: true }).inputValue(),
    "wikipedia",
  );

  const category = page.getByLabel("Categorie", { exact: true });
  await category.selectOption("emergency-plans");
  await page.locator("[data-source=nl-denk-vooruit]").waitFor();
  await page
    .locator(".wk-controls")
    .evaluate((el) => el.scrollIntoView({ block: "center" }));
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 844 });
    await page
      .locator(".wk-controls")
      .evaluate((el) => el.scrollIntoView({ block: "center" }));
    await page.screenshot({ path: "out/combined-category-" + width + ".png" });
  }
  await page.evaluate(() => window.scrollTo(0, 0));
  await category.selectOption("wikipedia");
  await page.screenshot({
    path: "out/tools.png",
    clip: { x: 0, y: 0, width: 390, height: 540 },
  });
  await page.getByTestId("tool-audit").click();
  await page.getByRole("dialog", { name: "Bestandscontrole" }).waitFor();
  await page.keyboard.press("Escape");
  await page.getByTestId("tool-updates").click();
  await page.screenshot({ path: "out/update-dialog.png" });
  const policy = page
    .locator("summary")
    .filter({ hasText: "Automatische updates" });
  await policy.click();
  await page.locator(".edition-updates select").waitFor();
  await checkSelects();
  await policy.click();
  const refresh = page.getByTestId("wiki-refresh");
  await refresh.waitFor();
  assert.equal(await refresh.count(), 1);
  const previous = page.getByText(/Bij de laatste controle zijn geen updates/);
  await previous.waitFor();
  await page.route(
    "**/api/wiki/refresh",
    async (route) => {
      await route.abort();
    },
    { times: 1 },
  );
  await refresh.click();
  await page.getByText(/Je ziet nog de vorige catalogus/).waitFor();
  assert.equal(await previous.count(), 0);
  await page.locator(".wk-maintenance .wk-close").click();
  const english = page.getByRole("checkbox", { name: "Engels" });
  const dutch = page.getByRole("checkbox", { name: "Nederlands" });
  const search = page.getByRole("searchbox");
  const radios = page.getByRole("radio");
  const button = page.getByTestId("wiki-download");
  const overflow = async () =>
    assert.ok(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
      "horizontale overloop",
    );
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 844 });
    await checkSelects();
    await search.fill("WikiMED");
    await page.getByText("Toon alle talen", { exact: true }).click();
    assert.equal(await search.inputValue(), "WikiMED");
    await english.check();
    await page.getByTestId("wiki-en-medicine-mini").waitFor();
    assert.equal(await radios.count(), 3);
    await overflow();
    await search.fill("knots");
    await page.getByTestId("wiki-en-knots-maxi").waitFor();
    assert.equal(await radios.count(), 1);
    await overflow();
    await search.clear();
    await dutch.check();
    await page.locator(".wk-language").first().waitFor();
    assert.deepEqual(await page.locator(".wk-language").allTextContents(), [
      "Nederlands",
      "Engels",
    ]);
    await overflow();
    await english.uncheck();
    assert.equal(await radios.count(), 6);
    const title = page.getByTestId("wiki-nl-all-maxi");
    await title.check();
    assert.equal(await button.isEnabled(), true);
    await overflow();
    free = 1e9;
    await page.evaluate(() => window.dispatchEvent(new Event("focus")));
    const alert = page.getByText(/te weinig vrije ruimte/);
    await alert.waitFor();
    assert.equal(await button.isDisabled(), true);
    assert.equal(await title.isChecked(), true);
    await overflow();
    console.log(
      width,
      "PASS eng knots, nld 6, selectie bewaard, download geblokkeerd",
      await alert.innerText(),
    );
    free = 80e9;
    await page.evaluate(() => window.dispatchEvent(new Event("focus")));
    await alert.waitFor({ state: "hidden" });
    assert.equal(await title.isChecked(), true);
    assert.equal(await button.isEnabled(), true);
  }
  await page.getByRole("button", { name: "CarryOnDrive voorpagina" }).click();
  await page.getByText("Wat zoek je?", { exact: true }).waitFor();
  await page
    .getByRole("button", { name: "Content beheren", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Losse content", exact: true })
    .click();
  await page.getByLabel("Taal toevoegen", { exact: true }).selectOption("fra");
  await page.getByRole("checkbox", { name: "Frans" }).waitFor();
  await page.getByRole("button", { name: "Instellingen" }).click();
  await page.getByLabel("Voorkeurstaal toevoegen").selectOption("eng");
  await page.getByRole("button", { name: "Engels omhoog" }).click();
  await page.getByRole("button", { name: "Opslaan" }).click();
  await page.getByRole("button", { name: "CarryOnDrive voorpagina" }).click();
  await page
    .getByRole("button", { name: "Content beheren", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Losse content", exact: true })
    .click();
  await page.locator(".wk-language").first().waitFor();
  assert.deepEqual(await page.locator(".wk-language").allTextContents(), [
    "Engels",
    "Nederlands",
  ]);
  await page.screenshot({ path: "out/multi.png" });
  await page.getByRole("button", { name: "Instellingen" }).click();
  await page.getByRole("button", { name: "Engels verwijderen" }).click();
  await page.getByRole("button", { name: "Opslaan" }).click();
  await page.getByRole("button", { name: "Instellingen" }).waitFor();
  await page.getByRole("button", { name: "CarryOnDrive voorpagina" }).click();
  await page.getByRole("button", { name: "Instellingen" }).click();
  await page.getByLabel("Hoofdland").selectOption("NL");
  await page.getByLabel("Extra land toevoegen").selectOption("BE");
  await page.getByRole("button", { name: "Opslaan" }).click();
  const recommendations = async () => {
    await page.getByRole("button", { name: "Content beheren" }).click();
    await page
      .getByRole("button", { name: "Losse content", exact: true })
      .click();
    await page.locator(".wk-suggestions summary").click();
  };
  await recommendations();
  const maps = page.locator('[data-series="maps_en_netherlands"]');
  await maps.waitFor();
  assert.equal(
    await page.locator('[data-series="maps_en_belgium"]').count(),
    1,
  );
  assert.equal(await page.locator('[data-series="maps_en_europe"]').count(), 1);
  assert.equal(
    await page.locator('[data-series="wikipedia_nl_all"]').count(),
    1,
  );
  await page.setViewportSize({ width: 390, height: 844 });
  await overflow();
  await page.screenshot({ path: "out/home-countries.png", fullPage: true });
  await maps.click();
  await page.locator('[data-testid^="wiki-maps-en-netherlands"]').waitFor();
  await page.getByRole("button", { name: "CarryOnDrive voorpagina" }).click();
  await page.getByRole("button", { name: "Instellingen" }).click();
  await page.getByLabel("Hoofdland").selectOption("JP");
  await page.getByRole("button", { name: "België verwijderen" }).click();
  await page.getByRole("button", { name: "Opslaan" }).click();
  await recommendations();
  await page.getByText("Nog geen lokale selectie voor Japan.").waitFor();
  assert.equal(await page.locator('[data-series="maps_en_europe"]').count(), 0);
  assert.equal(
    await page.locator('[data-series="wikipedia_nl_all"]').count(),
    1,
  );
  assert.equal(await page.locator('[data-series="maps_en_asia"]').count(), 1);
  console.log("PASS NL, BE, Europe, Japan, Asia, Wikipedia and map selection");
  console.log("PASS WikiMed, home, Engels voor Nederlands, tijdelijk Frans");
  assert.equal(forbidden, 0);
  console.log("PASS geen downloads of catalogusvernieuwing");
} catch (e) {
  console.error(
    e.name,
    e.message
      .split("\n")
      .slice(0, 5)
      .join(" ")
      .replace(/http[^ ]*/g, "[local]"),
  );
  process.exitCode = 1;
} finally {
  await page
    ?.getByText("Afsluiten", { exact: true })
    .click({ timeout: 2000 })
    .catch(() => {});
  if (!(await Promise.race([exit, delay(3000, null, { ref: false })])))
    proc.kill();
  await browser.close();
  if (existsSync(link)) unlinkSync(link);
  unlinkSync(local + "/open");
  rmdirSync(local);
}
