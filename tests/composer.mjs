import { chromium } from "playwright-core";
import { once } from "node:events";
import { spawn, spawnSync } from "node:child_process";
import { resolve } from "node:path";

import {
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  unlinkSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
import assert from "node:assert/strict";

if (!process.argv[2]) throw Error("Gebruik node tests/composer.mjs <seed>");
const seed = resolve(process.argv[2]);
let dir = resolve(
  mkdtempSync(
    process.env.COD_TEST_VOLUME === "/Volumes/TEST"
      ? "/Volumes/TEST/CarryOnDrive-composer-test-"
      : "out/composer-",
  ),
);
console.log("Bewijsmap", dir);
mkdirSync(dir + "/Launchers");
let exe = dir + "/Launchers/CarryOnDrive";
copyFileSync(seed + "/Launchers/CarryOnDrive", exe);
assert.equal(spawnSync(exe, ["--inspect"]).status, 0);
for (const part of ["/Config/catalog/kiwix.xml", "/Apps/kiwix-serve"]) {
  mkdirSync(dir + part.slice(0, part.lastIndexOf("/")), { recursive: true });
  copyFileSync(seed + part, dir + part);
}
writeFileSync(
  dir + "/Config/settings.json",
  JSON.stringify({
    connection: "auto",
    interfaceLanguage: "nl",
    preferredLanguages: ["nld", "eng"],
    countries: ["NL", "BE"],
  }),
);
writeFileSync(dir + "/open", '#!/bin/sh\numask 077\necho "$1" > "$0.url"\n', {
  mode: 0o700,
});

const browser = await chromium.launch({
  channel: "chrome",
  args: ["--disable-background-networking"],
});
async function session(run, low = false) {
  const ctx = await browser.newContext({
    locale: "nl-NL",
    serviceWorkers: "block",
  });
  await ctx.route("**/*", (route) =>
    new URL(route.request().url()).hostname === "127.0.0.1"
      ? route.continue()
      : route.abort(),
  );
  const page = await ctx.newPage();
  const proc = spawn(exe, [], {
    env: { ...process.env, PATH: dir },
    stdio: "ignore",
  });
  const exit = once(proc, "exit");
  try {
    const link = dir + "/open.url";
    for (let i = 0; i < 300 && !existsSync(link); i++) await delay(50);
    const target = readFileSync(link, "utf8").trim();
    unlinkSync(link);
    assert.equal(new URL(target).hostname, "127.0.0.1");
    if (low)
      await page.route("**/api/status", async (route) => {
        const response = await route.fetch();
        await route.fulfill({
          response,
          json: { ...(await response.json()), Free: 10000000 },
        });
      });
    await page.goto(target);
    page.setDefaultTimeout(7500);
    page.on("pageerror", (e) => console.error(e.message));
    await page
      .getByRole("button", { name: /Content beheren|Manage content/ })
      .click();
    await page.locator(".plan-open").click();
    await page.locator(".profile-options").waitFor();
    await run(page);
    await page.getByRole("button", { name: /^(Afsluiten|Quit)$/ }).click();
    const [code] = await Promise.race([
      exit,
      delay(15000, null, { ref: false }).then(() => {
        throw Error("Afsluiten mislukt");
      }),
    ]);
    assert.equal(code, 0);
  } finally {
    if (proc.exitCode === null) proc.kill();
    await ctx.close();
  }
}
const row = (p, id) => p.locator('[data-package="' + id + '"]');
const wp = (p) =>
  p.locator(
    '[data-package="wikipedia_nl_all"] select, [data-package="wikipedia_nl_top"] select',
  );
const saved = (p) => p.getByText("Selectie op deze schijf bewaard").waitFor();
const click = (p, name) => p.getByRole("button", { name, exact: true }).click();
try {
  await session(async (p) => {
    const boxEssential = p.getByLabel("Essential", { exact: true });
    const sizesEssential = p.getByRole("group", {
      name: "Omvang voor Essential",
      exact: true,
    });
    const amounts = sizesEssential.locator("button span");
    assert.deepEqual(await amounts.allTextContents(), [
      "5,12 GB",
      "60,22 GB",
      "153,59 GB",
    ]);
    assert.match(
      await p
        .getByLabel("Omvang voor Radio")
        .locator("button span")
        .first()
        .innerText(),
      /MB$/,
    );
    const standard = sizesEssential.getByRole("button", { name: "Standaard" });
    await standard.click();
    for (const name of ["nl-denk-vooruit", "be-noodplan"])
      assert.equal(await row(p, name).count(), 1);
    assert.equal(await row(p, "who-water").count(), 0);
    assert(await boxEssential.isChecked());
    assert.equal(await standard.getAttribute("aria-pressed"), "true");
    await standard.click();
    assert(!(await boxEssential.isChecked()));
    await standard.click();
    await boxEssential.uncheck();
    assert.equal(
      await sizesEssential.locator("[aria-pressed=true]").count(),
      0,
    );
    await boxEssential.check();
    for (const width of [1280, 390, 320]) {
      await p.setViewportSize({ width, height: 900 });
      await sizesEssential
        .locator("..")
        .screenshot({ path: "out/buttons-" + width + ".png" });
      assert(
        await sizesEssential.evaluate((el) => el.scrollWidth <= el.clientWidth),
      );
    }
    await p.setViewportSize({ width: 1280, height: 900 });
    await boxEssential.uncheck();
    for (const [profile, id] of [
      ["Medical", "nhs.uk_en_medicines"],
      ["IT & Computing", "devdocs_en_git"],
      ["Books & Culture", "wikiquote_nl_all"],
    ]) {
      const box = p.getByLabel(profile, { exact: true });
      await box.check();
      await saved(p);
      assert.equal(await row(p, id).count(), 1);
      await box.uncheck();
    }
    await p.getByLabel("Alle profielen", { exact: true }).check();
    assert.ok((await p.locator(".plan-row").count()) > 10);
    for (const id of [
      "wikipedia_nl_all",
      "wikipedia_en_all",
      "phet_nl_all",
      "phet_en_all",
      "scoutwiki.org_nl_all",
      "scoutwiki.org_en_all",
      "solar.lowtechmagazine.com_mul_all",
      "zimgit-water_en",
    ])
      assert.equal(await row(p, id).count(), 1, id);
    assert.equal(await row(p, "phet_mul_all").count(), 0);
    await p
      .getByLabel("Omvang voor Books & Culture", { exact: true })
      .locator('[data-level="extended"]')
      .click();
    const gutenberg = p.locator(".plan-source").filter({
      has: p.getByRole("heading", { name: "Project Gutenberg", exact: true }),
    });
    assert.equal(await gutenberg.count(), 1);
    assert.deepEqual(await gutenberg.locator("label b").allTextContents(), [
      "Nederlands",
      "Engels",
    ]);
    assert.equal(
      await row(p, "gutenberg_en_all").getByRole("checkbox").isChecked(),
      false,
    );
    assert.equal(await row(p, "gutenberg_mul_all").count(), 0);
    assert.equal(await row(p, "gutenberg_en_lcc-pr").count(), 1);
    await p
      .getByLabel("Omvang voor Books & Culture", { exact: true })
      .locator('[data-level="standard"]')
      .click();
    const english = p.locator(".profile-languages input[value=eng]");
    await english.uncheck();
    assert.notEqual(await amounts.first().innerText(), "5,12 GB");
    assert.equal(await row(p, "wikipedia_en_all").count(), 0);
    assert.equal(await row(p, "zimgit-water_en").count(), 0);
    assert.equal(await row(p, "solar.lowtechmagazine.com_mul_all").count(), 1);
    await p.getByLabel("Taal toevoegen").selectOption("fra");
    assert.equal(await row(p, "wikipedia_fr_all").count(), 1);
    await click(p, "Voorkeurstalen gebruiken");
    assert.equal(await row(p, "wikipedia_fr_all").count(), 0);
    await p.getByLabel("Alle profielen", { exact: true }).uncheck();
    await p.getByLabel("Essential", { exact: true }).check();
    assert.equal(await row(p, "wikipedia_en-simple_all").count(), 0);
    assert.equal(await row(p, "wikipedia_en_all").count(), 1);
    assert.deepEqual(
      await wp(p)
        .locator("option")
        .evaluateAll((options) =>
          options.map((o) => o.textContent.split(" · ")[0]).sort(),
        ),
      [
        "Alle artikelen",
        "Alle artikelen",
        "Alle artikelen",
        "Populair",
        "Populair",
        "Populair",
      ],
    );
    assert.equal(await wp(p).inputValue(), "nopic");
    await p
      .getByLabel("Omvang voor Essential", { exact: true })
      .locator('[data-level="compact"]')
      .click();
    assert.equal(await wp(p).inputValue(), "top:nopic");
    await p
      .getByLabel("Omvang voor Essential", { exact: true })
      .locator('[data-level="extended"]')
      .click();
    assert.equal(await wp(p).inputValue(), "maxi");
    const wiki = p.locator(".plan-source").filter({
      has: p.getByRole("heading", { name: "Wikipedia", exact: true }),
    });
    assert.equal(await wiki.count(), 1);
    assert.deepEqual(await wiki.locator("label b").allTextContents(), [
      "Nederlands",
      "Engels",
    ]);
    const sizes = await wiki.locator(".plan-size").allTextContents();
    assert.match(sizes[0], /GB$/);
    assert.match(sizes[1], /GB$/);
    await wp(p).selectOption("nopic");
    const changed = await wiki.locator(".plan-size").allTextContents();
    assert.notEqual(changed[0], sizes[0]);
    assert.equal(changed[1], sizes[1]);
    await p
      .getByLabel("Omvang voor Essential", { exact: true })
      .locator('[data-level="compact"]')
      .click();
    await p.getByLabel("Education", { exact: true }).check();
    assert.equal(
      await row(p, "wikipedia_en_all").locator("select").inputValue(),
      "nopic",
    );
    assert.equal(
      await p
        .getByLabel("Omvang voor Essential")
        .locator("[aria-pressed=true]")
        .getAttribute("data-level"),
      "compact",
    );
    assert.equal(await row(p, "wikipedia_en-simple_all").count(), 0);
    await p
      .getByLabel("Omvang voor Education", { exact: true })
      .locator('[data-level="extended"]')
      .click();
    assert.match(
      await row(p, "libretexts.org_en_chem").innerText(),
      /Kiwix · Education/,
    );
    assert.match(
      await row(p, "openstax-298").innerText(),
      /OpenStax · Education/,
    );
    assert.equal(await row(p, "wikipedia_en-simple_all").count(), 1);
    assert.equal(
      await row(p, "wikipedia_en_all").locator("select").inputValue(),
      "maxi",
    );
    assert.equal(await wp(p).inputValue(), "nopic");
    await p
      .getByLabel("Omvang voor Education", { exact: true })
      .locator('[data-level="compact"]')
      .click();
    assert.equal(await wp(p).count(), 1);
    assert.equal(await wp(p).inputValue(), "nopic");
    await p.getByLabel("Voyager", { exact: true }).check();
    for (const code of ["netherlands", "belgium"])
      assert.equal(await row(p, "maps_en_" + code).count(), 1);
    await saved(p);
    await p.evaluate(() => window.scrollTo(0, 0));
    await p.screenshot({ path: "out/selection-desktop.png" });
    await p.locator(".plan-row").first().scrollIntoViewIfNeeded();
    await p.evaluate(() =>
      document
        .querySelector('[data-package="wikipedia_nl_all"]')
        .closest(".plan-source")
        .scrollIntoView(),
    );
    await p.screenshot({ path: "out/selection-rows.png" });
    await p.setViewportSize({ width: 390, height: 844 });
    await p.evaluate(() => window.scrollTo(0, 0));
    await p.screenshot({ path: "out/selection-mobile.png" });
    await p.evaluate(() =>
      document
        .querySelector('[data-package="wikipedia_nl_all"]')
        .closest(".plan-source")
        .scrollIntoView(),
    );
    await p.screenshot({ path: "out/selection-rows-mobile.png" });
    assert.ok(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    await p.locator(".profile-languages input[value=nld]").uncheck();
    assert.equal(await wp(p).inputValue(), "nopic");
    await p.getByText(/Handmatig gekozen buiten/).waitFor();
    for (const name of ["Essential", "Education", "Voyager"])
      await p.getByLabel(name, { exact: true }).uncheck();
    await saved(p);
    assert.equal(await wp(p).inputValue(), "nopic");
  });
  await session(async (p) => {
    assert.equal(await wp(p).inputValue(), "nopic");
    assert.equal(
      await p.locator(".profile-languages input[value=nld]").isChecked(),
      false,
    );
    assert.deepEqual(
      JSON.parse(readFileSync(dir + "/Config/settings.json", "utf8"))
        .preferredLanguages,
      ["nld", "eng"],
    );
    await click(p, "Voorkeurstalen gebruiken");
    assert.equal(
      JSON.parse(readFileSync(dir + "/Config/composition.json", "utf8")).Levels[
        "Essential"
      ],
      "compact",
    );
    assert.equal(
      JSON.parse(readFileSync(dir + "/Config/composition.json", "utf8")).Levels[
        "Books & Culture"
      ],
      "standard",
    );
    await p.getByLabel("Maker", { exact: true }).check();
    const english = row(p, "wikipedia_en_all").getByRole("checkbox");
    await english.waitFor();
    assert.equal(await english.isChecked(), false);
    assert.equal(
      await row(p, "wikipedia_nl_all").getByRole("checkbox").isChecked(),
      true,
    );
    await row(p, "wikipedia_nl_all")
      .locator("..")
      .screenshot({ path: "out/maker-wikipedia.png" });
    await english.check();
    await row(p, "wikipedia_en_all").locator(".plan-reset").click();
    await p.getByLabel("Maker", { exact: true }).uncheck();
    await row(p, "wikipedia_nl_all").locator(".plan-reset").click();
    assert.equal(await row(p, "wikipedia_en_all").count(), 0);
    await p
      .getByLabel("Omvang voor Radio")
      .locator('[data-level="compact"]')
      .click();
    await p.getByLabel("Radio", { exact: true }).check();
    assert.equal(await row(p, "dsp.stackexchange.com_en_all").count(), 0);
    await p
      .getByLabel("Omvang voor Radio", { exact: true })
      .locator('[data-level="extended"]')
      .click();
    for (const id of ["meshcore-web", "meshtastic-web"]) {
      assert.equal(await row(p, id).count(), 0);
    }
    await row(p, "openstax-94").getByRole("checkbox").uncheck();
    for (const id of ["dsp", "electronics"])
      await row(p, id + ".stackexchange.com_en_all")
        .getByRole("checkbox")
        .uncheck();
    await click(p, "Handmatig kiezen");
    await p.getByRole("searchbox").fill("wikivoyage_nl_all");
    await row(p, "wikivoyage_nl_all").locator("select").selectOption("nopic");
    await click(p, "Terug naar selectie");
    await saved(p);
    assert.equal(await p.locator(".plan-row input:checked").count(), 2);
    console.log(
      "PASS variants, manual choices, shared packages, maps, restart",
      await p.locator(".plan-info").innerText(),
    );
    if (process.env.COD_BATCH === "1") {
      await click(p, "Handmatig kiezen");
      for (const id of ["openstax-775"]) {
        await p.getByRole("searchbox").fill(id);
        await row(p, id).getByRole("checkbox").check();
      }
      await click(p, "Terug naar selectie");
      await saved(p);
      await click(p, "Selectie downloaden (3)");
      await p.locator(".wk-tabs").waitFor();
      for (let attempt = 0; attempt < 120; attempt++) {
        const done = await p.evaluate(async () => {
          const response = await fetch("/api/wiki/state", {
            method: "POST",
            headers: { "X-Session": sessionStorage.getItem("session") },
          });
          const state = await response.json();
          return state.Installed.length === 3 || !!state.Failures?.length;
        });
        if (done) break;
        await delay(1200);
      }
      const books = await p.evaluate(
        async () =>
          await (
            await fetch("/api/wiki/state", {
              method: "POST",
              headers: { "X-Session": sessionStorage.getItem("session") },
            })
          ).json(),
      );
      assert.deepEqual(
        books.Installed.map((b) => b.Name).sort(),
        ["ham.stackexchange.com_en_all", "openstax-775", "wikivoyage_nl_all"],
        JSON.stringify(books.Failures),
      );
      console.log("PASS mixed ZIM / OpenStax");
    }
  });
  if (process.env.COD_BATCH === "1") {
    renameSync(dir, dir + " moved");
    dir += " moved";
    exe = dir + "/Launchers/CarryOnDrive";
    await session(async (p) => {
      await p
        .getByRole("button", { name: "Selectie downloaden (0)" })
        .waitFor();
      assert.equal(await p.getByText(/In bibliotheek/).count(), 3);
      console.log("PASS installed editions skipped after move and restart");
    });
  }
  writeFileSync(
    dir + "/Config/settings.json",
    JSON.stringify({
      connection: "auto",
      interfaceLanguage: "en",
      preferredLanguages: ["eng"],
      countries: [],
    }),
  );
  await session(async (p) => {
    await p.getByLabel("Essential", { exact: true }).check();
    await p
      .getByLabel("Size for Essential", { exact: true })
      .locator('[data-level="extended"]')
      .click();
    await p.getByText("Selection saved on this drive").waitFor();
    await p.getByText(/Choose smaller editions/).waitFor();
    assert.equal(await p.locator(".plan-total button.switch").isEnabled(), false);
    console.log("PASS English and insufficient space");
  }, true);
} finally {
  await browser.close();
  if (dir.startsWith("/Volumes/TEST/CarryOnDrive-composer-test-"))
    rmSync(dir, { recursive: true });
}
