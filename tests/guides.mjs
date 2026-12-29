import { chromium } from "playwright-core";
import { createHash } from "node:crypto";
import { fileURLToPath } from "node:url";
import { once } from "node:events";
import { spawn, spawnSync } from "node:child_process";
import { resolve } from "node:path";

import {
  cpSync,
  renameSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  unlinkSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
import assert from "node:assert/strict";

if (!process.argv[2]) throw Error("Gebruik node tests/guides.mjs <seed>");
const seed = resolve(process.argv[2]);
let dir = resolve(
  mkdtempSync(
    process.env.COD_TEST_VOLUME === "/Volumes/TEST"
      ? "/Volumes/TEST/CarryOnDrive-guides-test-"
      : "out/guides-test-",
  ),
);
console.log("Bewijsmap", dir);
mkdirSync(dir + "/Launchers");
let exe = dir + "/Launchers/CarryOnDrive";
copyFileSync(seed + "/Launchers/CarryOnDrive", exe);
assert.equal(spawnSync(exe, ["--inspect"]).status, 0);
mkdirSync(dir + "/Config/catalog", { recursive: true });
copyFileSync(
  "internal/catalog/example.json",
  dir + "/Config/catalog/country.json",
);
const cat = dir + "/Config/catalog/country.json";
const fixture = JSON.parse(readFileSync(cat));
fixture.items.push({
  ...fixture.items[0],
  id: "local-support",
  titles: { nl: "Bijlage", en: "Supplement" },
  text: "Extra",
  profiles: [],
});
fixture.items[0].needs = ["local-support"];
writeFileSync(cat, JSON.stringify(fixture));
let first = true;
writeFileSync(dir + "/open", '#!/bin/sh\numask 077\necho "$1" > "$0.url"\n', {
  mode: 0o700,
});

const browser = await chromium.launch({
  channel: "chrome",
  args: [
    "--disable-background-networking",
    ...(process.env.COD_MAPS || process.env.COD_STREETS
      ? ["--enable-unsafe-swiftshader"]
      : []),
  ],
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
  const proc = spawn(
    process.env.COD_ISOLATE ? "/usr/bin/sandbox-exec" : exe,
    process.env.COD_ISOLATE
      ? [
          "-p",
          '(version 1)(allow default)(deny network-outbound)(allow network-outbound (remote ip "localhost:*"))',
          exe,
        ]
      : [],
    {
      env: { ...process.env, PATH: dir },
      stdio: "ignore",
    },
  );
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
    if (first) {
      first = false;
      const requests = [];
      await page.route(/\/api\/wiki\/(reader|refresh|setup-catalogue)$/, (route) => {
        requests.push(route.request().url());
        return route.abort();
      });
      for (let i = 0; i < 2; i++) {
        await page
          .getByRole("button", { name: "Volgende", exact: true })
          .click();
      }
      await page.locator(".offline-choice input").check();
      await page.getByRole("button", { name: "Volgende", exact: true }).click();
      await page
        .getByRole("button", { name: "Later instellen", exact: true })
        .click();
      await page
        .getByRole("button", { name: "Later instellen", exact: true })
        .click();
      await page.getByRole("button",{name:"Aan de slag"}).click();
      await page.getByRole("button",{name:"Naar de hoofdpagina"}).click();
      await page.locator(".net.manual").waitFor();
      assert.deepEqual(requests, []);
    }
    await page.getByRole("button", { name: "Content beheren" }).click();
    if (!process.env.COD_UPDATES) {
      if (
        !process.env.COD_RADIO &&
        !process.env.COD_PACKS &&
        !process.env.COD_SOFTWARE &&
        !process.env.COD_OPENSTAX &&
        !process.env.COD_GUIDES
      )
        await page.getByRole("button", { name: "Lokale teksten" }).waitFor();
      if (
        process.env.COD_RADIO ||
        process.env.COD_PACKS ||
        process.env.COD_SOFTWARE ||
        process.env.COD_OPENSTAX ||
        process.env.COD_GUIDES
      ) {
        await page.getByRole("button", { name: "Instellingen" }).click();
        await page.locator(".offline-choice input").uncheck();
        await page
          .getByRole("button", { name: "Opslaan", exact: true })
          .click();
        await page
          .getByRole("button", { name: "Losse content", exact: true })
          .click();
      } else {
        assert.equal(await page.locator(".plan-open").count(), 0);
        await page.getByRole("button", { name: "Lokale teksten" }).click();
      }
      await page
        .getByLabel("Categorie", { exact: true })
        .selectOption("emergency-plans");
      await page.locator("[data-source=local-support]").waitFor();
      await page.locator(".wk-controls").scrollIntoViewIfNeeded();
      await page.screenshot({ path: "out/category-plans.png" });
    }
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
try {
  if (process.env.COD_UPDATES) {
    for (const firstRun of [true, false])
      await session(async (p) => {
        await p.getByTestId("tool-updates").click();
        assert(await p.getByTestId("wiki-refresh").isDisabled());
        await p.getByRole("button", { name: "Geschiedenis" }).click();
        await p.getByText("Nog geen downloads voltooid.").waitFor();
        await p
          .getByRole("button", { name: "Instellingen", exact: true })
          .click();
        const field = p.locator(".update-settings input[type=number]").first();
        if (firstRun) {
          await field.fill("7");
          if (process.env.COD_AUTOMATIC)
            await p
              .locator(".update-settings select")
              .nth(3)
              .selectOption("auto");
          await p.setViewportSize({ width: 390, height: 844 });
          assert(
            await p.evaluate(
              () => document.documentElement.scrollWidth <= innerWidth,
            ),
          );
          await p.setViewportSize({ width: 1280, height: 840 });
          await p.getByText("Updatevoorkeuren opslaan").click();
          await p
            .getByText("Voorkeuren opgeslagen.", { exact: true })
            .waitFor();
        } else {
          assert.equal(await field.inputValue(), "7");
          if (process.env.COD_CHECK_ONLINE) {
            await p.locator(".offline-choice input").uncheck();
            await p
              .getByRole("button", { name: "Opslaan", exact: true })
              .click();
            await p.locator(".update-settings").waitFor({ state: "hidden" });
          }
        }
      });
    console.log("M3.4 offline + restart OK");
    if (process.env.COD_CHECK_ONLINE) {
      const log = () =>
        JSON.parse(readFileSync(dir + "/Config/update-history.json", "utf8"));
      let last;
      const old = dir + "/Software/rufus-portable-win-x64-415/rufus-4.15p.exe";
      const next = dir + "/Software/rufus-portable-win-x64/rufus-4.16p.exe";
      const digest = (f) =>
        createHash("sha256").update(readFileSync(f)).digest("hex");
      if (process.env.COD_RUFUS) {
        mkdirSync(resolve(old, ".."), { recursive: true });
        copyFileSync("out/rufus-4.15p.exe", old);
        assert.equal(
          digest(old),
          "84c8a437f8af89257524478489e5c85f1edf25f761d299e2bcde46ac0afbe106",
        );
      }
      await session(async (p) => {
        await p.getByTestId("tool-updates").click();
        const btn = p.getByTestId("wiki-refresh");
        for (let i = 0; i < 240; i++) {
          if (
            existsSync(dir + "/Config/update-history.json") &&
            (log().Success || log().Failure)
          )
            break;
          await delay(500);
        }
        assert(!log().Failure, log().Failure);
        assert(log().Success);
        const previous = log().Attempt;
        console.log("Startup check OK");
        const response = p.waitForResponse(
          (r) => r.url().endsWith("/api/wiki/refresh"),
          { timeout: 125000 },
        );
        await btn.click({ timeout: 15000 });
        assert(await btn.isDisabled());
        assert((await response).ok());
        last = log().Attempt;
        assert.notEqual(last, previous);
        console.log("Manual check OK");
        if (process.env.COD_RUFUS) {
          if (!process.env.COD_AUTOMATIC) {
            const row = p.locator(".edition-row").filter({ hasText: "Rufus" });
            await row.locator("input[type=checkbox]").check();
            await p.getByRole("button", { name: /Selectie bijwerken/ }).click();
          }
          for (let j = 0; j < 180 && !log().History?.length; j++)
            await delay(500);
          assert(log().History?.[0]?.Updated);
          assert.equal(
            digest(next),
            "8351a56c134aa6dd26a930d702cc3fd57f11ef90b17e55a8de960d5a73d46cfc",
          );
          assert.equal(
            digest(old),
            "84c8a437f8af89257524478489e5c85f1edf25f761d299e2bcde46ac0afbe106",
          );
          console.log("Rufus 4.15 to 4.16, both hashes and history OK");
        }
      });
      await session(async (p) => {
        await p.getByTestId("tool-updates").click();
        await p.locator(".net.online,.net.limited").waitFor({ timeout: 30000 });
        await delay(2500);
        assert.equal(log().Attempt, last);
        if (process.env.COD_DEFINITIONS_URL) {
          await p.getByText(/Pakketdefinities.*1/).waitFor();
          assert.equal(
            digest(dir + "/Config/catalog/definitions.cod"),
            digest("out/defs/definitions.cod"),
          );
          console.log("Signed definitions loaded from drive on restart");
        }
        await p.setViewportSize({ width: 390, height: 844 });
        await p.getByRole("button", { name: "Geschiedenis" }).click();
        assert(
          await p.evaluate(
            () => document.documentElement.scrollWidth <= innerWidth,
          ),
        );
        await p.setViewportSize({ width: 1280, height: 840 });
        console.log("24h suppression and mobile width OK");
      });
    }
  } else if (process.env.COD_PACKS) {
    const source = process.env.COD_PACKS;
    if (process.env.COD_PACK_LIFECYCLE) {
      assert.match(
        source,
        /^\/Volumes\/TEST\/CarryOnDrive-pack-life-[a-zA-Z0-9]+$/,
      );
      renameSync(source + "/LoRa", dir + "/LoRa");
    } else {
      cpSync(source + "/LoRa", dir + "/LoRa", {
        recursive: true,
        filter: (name) =>
          !name.endsWith(
            "Heltec_v3_companion_radio_ble-v1.19.0-a292187-merged.bin",
          ),
      });
    }
    await session(async (p) => {
      await p.locator(".radio-link").click();
      const links = p.locator(".pack-open");
      const row = (i) => p.locator("[data-pack='" + i + "']");
      for (const i of process.env.COD_PACK_LIFECYCLE ? [0, 1] : [1]) {
        await row(i)
          .getByRole("button", { name: "Pakket bijwerken" })
          .click({ timeout: 90000 });
        await row(i).locator(".pack-open").waitFor({ timeout: 300000 });
        console.log("update", i, "OK");
      }
      await p.getByRole("button", { name: "Bibliotheek", exact: true }).click();
      await p.locator(".radio-link").click();
      for (const width of [390, 1280]) {
        await p.setViewportSize({ width, height: 820 });
        await links.nth(1).waitFor();
        assert(
          await p.evaluate(
            () => document.documentElement.scrollWidth <= innerWidth,
          ),
        );
        await p.screenshot({ path: "out/packs-" + width + ".png" });
      }
      for (const i of [0, 1]) {
        const url = await links.nth(i).getAttribute("href");
        await p
          .context()
          .route("**/*", (r) =>
            r.request().url().startsWith("http://127.0.0.1:")
              ? r.continue()
              : r.abort(),
          );
        const clientPopup = p.context().waitForEvent("page");
        await row(i).locator(".client-open").click();
        const client = await clientPopup;
        await client.waitForLoadState("domcontentloaded");
        await client
          .locator(i ? "flutter-view" : "#root > *")
          .first()
          .waitFor({ state: "attached", timeout: 30000 });
        await client.close();
        console.log("client", i, "OK");
        const popup = p.context().waitForEvent("page");
        await links.nth(i).click();
        const q = await popup;
        await q.waitForURL(url);
        if (i) {
          await q.getByText("Heltec v3", { exact: false }).first().click();
          await q.getByText("Companion Bluetooth").first().click();
          for (const v of ["1.19.0", "1.18.0"])
            assert((await q.locator("body").innerText()).includes(v));
        } else {
          await q
            .getByRole("button", { name: "Selecteer doelapparaat" })
            .first()
            .click();
          await q.getByPlaceholder("Search devices").fill("Heltec V3");
          await q.getByText("esp32s3", { exact: true }).first().click();
          await q
            .getByText(/2\.7\.26/)
            .first()
            .waitFor();
        }
        console.log("offline", i, "OK");
        await q.close();
      }
      if (process.env.COD_PACK_LIFECYCLE) {
        await p.getByRole("button", { name: "Content beheren" }).click();
        await p
          .getByRole("button", { name: "Losse content", exact: true })
          .click();
        await p.getByLabel("Alleen geïnstalleerd").check();
        await p
          .locator(".catalog-sections")
          .getByRole("button", { name: "LoRa" })
          .click();
        const remove = (i) =>
          row(i).getByRole("button", { name: "Verwijderen", exact: true });
        p.once("dialog", (d) => d.dismiss());
        await remove(0).click();
        assert(await remove(0).isVisible());
        for (const i of [0, 1]) {
          p.once("dialog", (d) => d.accept());
          await remove(i).click({ timeout: 30000 });
          await row(i).waitFor({ state: "detached", timeout: 180000 });
          assert(
            !existsSync(
              dir +
                "/LoRa/" +
                (i ? "meshcore" : "meshtastic") +
                "-webflasher.zip",
            ),
          );
          if (!i) assert(existsSync(dir + "/LoRa/meshcore-webflasher.zip"));
          console.log("removed", i, "OK");
        }
        assert(!existsSync(dir + "/LoRa"));
      }
    });
  } else if (process.env.COD_COMBO) {
    for (const path of ["Maps", "Config/receipts/packages"])
      for (const from of [process.env.COD_COMBO, process.env.COD_MAPS])
        cpSync(from + "/" + path, dir + "/" + path, { recursive: true });
    await session(async (p) => {
      const ids = new Set();
      p.on("request", (r) => {
        if (r.url().endsWith("/api/map-range")) {
          const { ID, offset } = r.postDataJSON();
          if (offset > 16384) ids.add(ID.split(":")[1]);
        }
      });
      p.on("console", (m) => {
        if (m.type() === "warning" || m.type() === "error")
          console.log(m.text().slice(0, 120));
      });
      await p
        .locator("header nav")
        .getByRole("button", { name: "Kaarten", exact: true })
        .click();
      const ready = async () => {
        await p.locator(".atlas-map[data-ready]").waitFor({ timeout: 30000 });
        await delay(400);
      };
      await ready();
      console.log("initial", Array.from(ids));
      assert(ids.has("map-world6"));
      const zoom = async (button, n) => {
        for (let i = 0; i < n; i++) {
          await p.locator(".maplibregl-ctrl-zoom-" + button).click();
          await delay(370);
        }
        await ready();
      };
      await zoom("in", 3);
      await p.screenshot({ path: "out/maps/combined-nl.png", fullPage: true });
      console.log("detail", Array.from(ids));
      assert(ids.has("map-nld15"));
      await zoom("out", 6);
      console.log(
        "zoom",
        await p.locator(".atlas-map").getAttribute("data-zoom"),
      );
      assert.equal(await p.locator(".atlas [role=alert]").count(), 0);
      await p.screenshot({
        path: "out/maps/combined-world.png",
        fullPage: true,
      });
      await p.locator(".atlas select").selectOption({
        label: await p.locator(".atlas option").last().innerText(),
      });
      await ready();
      await zoom("in", 6);
      assert.equal(await p.locator(".atlas [role=alert]").count(), 0);
      console.log("PASS combined");
    });
  } else if (process.env.COD_STREETS) {
    const source = process.env.COD_STREETS;
    const item = JSON.parse(
      readFileSync("internal/library/mapdata/catalog.json"),
    ).find((b) => b.ID === "map-nld15");
    for (const path of [
      "Maps/" + item.ID + "-" + item.Version + ".pmtiles",
      "Config/receipts/packages/" + item.ID + "-" + item.Digest + ".json",
    ])
      cpSync(source + "/" + path, dir + "/" + path);
    const index = dir + "/Maps/Index/" + item.Digest + "-v1.tsv.gz";
    for (const restart of [false, true])
      await session(async (p) => {
        const btn = (name) => p.getByRole("button", { name, exact: true });
        if (!restart)
          console.log(await p.locator(".street-status").first().innerText());
        await btn("Bibliotheek").click();
        await p
          .locator("header nav")
          .getByRole("button", { name: "Kaarten", exact: true })
          .click();
        await p.locator(".atlas-map[data-ready]").waitFor({ timeout: 30000 });
        console.log(await p.locator(".street-status").innerText());
        if (restart)
          assert.equal(
            await p.locator(".street-status").innerText(),
            "Straatindex gereed",
          );
        const q = p.locator(".atlas input");
        await q.fill("Rechtstraat Maastricht");
        const hit = p
          .locator(".atlas-results button")
          .filter({ hasText: "Rechtstraat" });
        await hit.first().waitFor({ timeout: 90000 });
        console.log(await hit.first().innerText());
        assert(existsSync(index));
        await hit.first().click();
        await q.fill("Damrak");
        await p
          .locator(".atlas-results button")
          .filter({ hasText: "Amsterdam" })
          .first()
          .click();
        await p.context().grantPermissions(["geolocation"]);
        await p
          .context()
          .setGeolocation({ latitude: 52.375, longitude: 4.895, accuracy: 13 });
        await btn("Mijn locatie").click();
        await p.getByText(/Locatie bepaald/).waitFor();
        await p.locator(".maplibregl-user-location-dot").waitFor();
        await p.locator(".atlas-map[data-ready]").waitFor({ timeout: 30000 });
        await delay(600);
        console.log("location OK", restart);
        await p.screenshot({ path: "out/maps/loc.png", fullPage: true });
      });
  } else if (process.env.COD_RADIO) {
    await session(async (page) => {
      await page.route("**/api/packs**", (route) =>
        route.fulfill({
          json: [555567361, 1294764717].map((Total) => ({
            Total,
            Ready: true,
            Present: true,
            ClientVersion: "1.0",
            AndroidVersion: "1.0",
            APKURL: "https://example.org",
            Store: "https://example.org",
          })),
        }),
      );
      await page.locator(".radio-link").click();
      await page.locator(".pack-actions").nth(1).waitFor();
      assert.equal(await page.locator(".radio-library nav").count(), 0);
      for (const width of [1280, 900, 390, 320]) {
        await page.setViewportSize({ width, height: 900 });
        const groups = page.locator(".pack-actions");
        await groups.nth(1).waitFor();
        const boxes = await groups.evaluateAll((nodes) =>
          nodes.map((n) =>
            [...n.children].map((c) => {
              const b = c.getBoundingClientRect();
              return [
                b.x,
                b.y - n.getBoundingClientRect().y,
                b.width,
                b.height,
              ];
            }),
          ),
        );
        assert.equal(boxes[0].length, 4);
        assert.deepEqual(boxes[0], boxes[1]);
        assert(
          await page.evaluate(
            () => document.documentElement.scrollWidth <= innerWidth,
          ),
        );
        console.log(width, boxes[0]);
        await page
          .locator(".radio-library")
          .first()
          .screenshot({ path: "out/actions-" + width + ".png" });
      }
    });
  } else if (process.env.COD_GPX) {
    await session(async (p) => {
      await p
        .locator(".catalog-sections")
        .getByRole("button", { name: "Software" })
        .click();
      await p.getByLabel("Soort software").selectOption("geo");
      await p.locator("[data-source=gpxsee-macos] input").check();
      await p.getByTestId("wiki-download").click();
      const f = dir + "/Software/gpxsee-macos/GPXSee-16.21.dmg";
      for (let i = 0; i < 240 && !existsSync(f); i++) await delay(500);
      assert.equal(
        createHash("sha256").update(readFileSync(f)).digest("hex"),
        JSON.parse(readFileSync("internal/library/software.json")).find(
          (b) => b.ID === "gpxsee-macos",
        ).Digest,
      );
      console.log("GPXSee OK");
    });
  } else if (process.env.COD_MAP_LIVE) {
    await session(async (p) => {
      await p
        .locator(".catalog-sections")
        .getByRole("button", { name: "Kaarten" })
        .click();
      await p.locator("[data-map=map-world6]").waitFor();
      assert.equal(await p.locator("[data-map]").count(), 10);
      assert.equal(await p.locator("[data-map^=map-border]").count(), 0);
      for (const country of ["nld", "bel", "deu"])
        assert.equal(
          await p.locator("[data-map^=map-" + country + "]").count(),
          3,
        );
      await p.locator("[data-map=map-world6]").click();
      await p.screenshot({ path: "out/maps/choose.png", fullPage: true });
      await p.locator(".map-submit button").click();
      const world = JSON.parse(readFileSync("internal/library/mapdata/stable-catalog.json")).find(b => b.ID === "map-world6");
      const f = dir + "/Maps/" + world.ID + "-" + world.Version + ".pmtiles";
      for (let i = 0; i < 180 && !existsSync(f); i++) await delay(500);
      const worldBytes = readFileSync(f);
      assert.equal(worldBytes.length, world.Size);
      assert.equal(worldBytes.subarray(0, 7).toString(), "PMTiles");
      assert.equal(worldBytes[7], 3);
      assert.equal(worldBytes[101], 6);
      const worldPlan = JSON.parse((await import("node:zlib")).gunzipSync(readFileSync("internal/library/mapdata/extracts/" + world.ExtractID + ".json.gz")));
      assert.equal(worldPlan.OutputSize, worldBytes.length);
      const expectedHead = Buffer.from(worldPlan.Head, "base64");
      assert.deepEqual(worldBytes.subarray(0, expectedHead.length), expectedHead);
      console.log("download OK");
      const btn = (name) => p.getByRole("button", { name, exact: true });
      await btn("Losse content").click();
      await p.getByLabel("Alleen geïnstalleerd").check();
      await p
        .locator(".catalog-sections")
        .getByRole("button", { name: "Kaarten" })
        .click();
      await p.locator("[data-installed=map-world6] .wk-remove").click();
      assert(existsSync(f));
      await btn("Definitief verwijderen").click();
      await p
        .locator("[data-installed=map-world6]")
        .waitFor({ state: "detached" });
      assert(!existsSync(f));
      console.log("remove OK");
    });
  } else if (process.env.COD_MAPS) {
    for (const path of ["Maps", "Config/receipts/packages"])
      cpSync(process.env.COD_MAPS + "/" + path, dir + "/" + path, {
        recursive: true,
      });
    await session(async (p) => {
      p.on("console", (m) => {
        if (["warning", "error"].includes(m.type()))
          console.log(m.text().slice(0, 200));
      });
      await p.getByRole("button", { name: "Bibliotheek", exact: true }).click();
      await p
        .locator("header nav")
        .getByRole("button", { name: "Kaarten", exact: true })
        .click();
      console.log(
        await p
          .locator(".wiki")
          .innerText()
          .then((s) => s.slice(0, 350)),
      );
      const select = p.locator(".atlas select");
      await select.selectOption({ index: 1 });
      await p.locator(".atlas-map[data-ready]").waitFor({ timeout: 20000 });
      await p.screenshot({ path: "out/maps/actual.png", fullPage: true });
      const q = p.locator(".atlas input");
      for (const word of ["Maastricht", "Rechtstraat", "supermarkt"]) {
        await q.fill(word);
        const hit = p.locator(".atlas-results button").first();
        await hit.waitFor();
        console.log(await hit.innerText());
        await hit.click();
      }
      await select.selectOption({ index: 2 });
      await p.locator(".atlas-map[data-ready]").waitFor({ timeout: 20000 });
      assert.equal(await p.locator(".atlas [role=alert]").count(), 0);
      const button = (name) => p.getByRole("button", { name, exact: true });
      await button("Content beheren").click();
      await button("Losse content").click();
      await p.getByLabel("Alleen geïnstalleerd").check();
      await p
        .locator(".catalog-sections")
        .getByRole("button", { name: "Kaarten" })
        .click();
      const old = p.locator("[data-installed=map-border12]");
      await old.locator(".wk-remove").click();
      const file = dir + "/Maps/map-border12-20261222.pmtiles";
      assert(existsSync(file));
      await button("Definitief verwijderen").click();
      await old.waitFor({ state: "detached" });
      assert(!existsSync(file));
      console.log("Legacy removal OK");
    });
  } else if (process.env.COD_SUPPLY) await supplyTests();
  else if (process.env.COD_SOFTWARE) await softwareTest();
  else await guideTests();
} finally {
  await browser.close();
}
async function softwareTest() {
  const id = "rufus-portable-win-x64";
  const old = id + "-415";
  const file = dir + "/Software/" + id + "/rufus-4.16p.exe";
  await session(async (p) => {
    const section = (name) =>
      p.locator(".catalog-sections").getByRole("button", { name, exact: true });
    const options = () => p.locator(".wk-controls option").allTextContents();
    assert(
      !(await options()).some(
        (v) => v.includes("Rufus") || v.includes("Software"),
      ),
    );
    await section("Software").click();
    assert((await options()).includes("Rufus"));
    assert(!(await options()).includes("OpenStax"));
    assert.equal(await p.locator(".wk-languages").count(), 0);
    await section("Documenten").click();
    assert((await options()).includes("OpenStax"));
    await section("Software").click();
    for (const width of [320, 390, 1280]) {
      await p.setViewportSize({ width, height: 820 });
      await p.locator(".catalog-sections").scrollIntoViewIfNeeded();
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
      await p.screenshot({ path: "out/add-" + width + ".png" });
    }
    const osFilter = p.locator(".wk-controls").getByLabel("Platform");
    const kind = p.getByLabel("Soort software");
    await kind.selectOption("recovery");
    assert.equal(await p.locator("[data-source]").count(), 4);
    await kind.selectOption("os");
    assert.equal(await p.locator("[data-source]").count(), 3);
    await p.locator("[data-source=ubuntu-desktop-x64] input").check();
    const writer = p.getByLabel("Schrijftool voor deze computer");
    const space = p.locator(".choice-space");
    const before = await space.innerText();
    await writer.selectOption({ index: 2 });
    assert.notEqual(await space.innerText(), before);
    for (const width of [390, 1280]) {
      await p.setViewportSize({ width, height: 820 });
      await writer.scrollIntoViewIfNeeded();
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
      await p.screenshot({ path: "out/media-" + width + ".png" });
    }
    const [guide] = await Promise.all([
      p.waitForEvent("popup"),
      p.locator(".choice-meta .usb-help").click(),
    ]);
    await guide.locator("#nl h1").waitFor();
    await guide.locator("a[href='#en']").click();
    await guide.locator("#en h1").waitFor();
    await guide.close();
    assert(
      readFileSync(dir + "/Config/USB-GUIDE.html", "utf8").includes(
        "Rescuezilla",
      ),
    );
    const batch = "**/api/wiki/batch";
    await p.route(batch, (route) => route.fulfill({ status: 200, json: {} }));
    const writerId = await writer.inputValue();
    const [submission] = await Promise.all([
      p.waitForRequest(batch),
      p.getByTestId("wiki-download").click(),
    ]);
    const ids = submission.postDataJSON();
    assert.equal(ids.length, 2);
    assert.equal(ids[0], writerId);
    assert(ids[1].startsWith("document:") && ids[1] !== ids[0]);
    await writer.waitFor({ state: "hidden" });
    await p.unroute(batch);
    await p.locator("[data-source=debian-live-xfce-x64] input").check();
    assert.equal(await writer.inputValue(), "");
    await osFilter.selectOption("macOS");
    await kind.selectOption("cad");
    await p.locator("[data-source=solidcraft-macos-apple-silicon]").waitFor();
    assert.equal(await p.locator("[data-source=" + id + "]").count(), 0);
    await p.locator(".wk-controls").scrollIntoViewIfNeeded();
    assert.equal(await p.locator(".wk-review").count(), 0);
    const solid = p.locator(
      "[data-source=solidcraft-macos-apple-silicon] input",
    );
    await solid.check();
    for (const width of [390, 1280]) {
      await p.setViewportSize({ width, height: 820 });
      await solid.evaluate((el) => el.scrollIntoView({ block: "center" }));
      const rect = await p.getByTestId("wiki-download").boundingBox();
      assert(rect && rect.y >= 0 && rect.y + rect.height <= 821);
      await p.screenshot({ path: "out/selection-" + width + ".png" });
    }
    await p.screenshot({ path: "out/software-catalog.png" });
    await osFilter.selectOption("Windows");
    await kind.selectOption("usb");
    await p.locator("[data-source=" + id + "] input").check();
    await p.getByTestId("wiki-download").click();
    for (let i = 0; i < 300 && !existsSync(file); i++) await delay(100);
    await installed(p, id);
    await p.locator("[data-source=" + old + "] input").check();
    await p.getByTestId("wiki-download").click();
    const older = dir + "/Software/" + old + "/rufus-4.15p.exe";
    for (let i = 0; i < 300 && !existsSync(older); i++) await delay(100);
    assert(existsSync(older));
    await installed(p, old);
    assert.equal(
      createHash("sha256").update(readFileSync(file)).digest("hex"),
      JSON.parse(readFileSync("internal/library/software.json"))[0].Digest,
    );
  });
  await session(async (p) => {
    const button = (name) => p.getByRole("button", { name, exact: true });
    await button("Bibliotheek").click();
    await button("Software").click();
    await p.locator(".software-path").waitFor();
    await p.getByLabel("Voorkeursversie").selectOption({ label: "4.15" });
    await p
      .locator(".software-path")
      .filter({ hasText: "4.15p.exe" })
      .waitFor();
  });
  await session(async (p) => {
    const button = (name) => p.getByRole("button", { name, exact: true });
    await button("Bibliotheek").click();
    await button("Software").click();
    await p
      .locator(".software-path")
      .filter({ hasText: "4.15p.exe" })
      .waitFor();
    await p.getByLabel("Voorkeursversie").selectOption({ label: "4.16" });
    await p
      .locator(".software-path")
      .filter({ hasText: "4.16p.exe" })
      .waitFor();
    const downloaded = p.waitForEvent("download");
    await button("Kopie opslaan").click();
    const copy = await downloaded;
    assert.equal(copy.suggestedFilename(), "rufus-4.16p.exe");
    assert.deepEqual(readFileSync(await copy.path()), readFileSync(file));
    assert.match(
      await p.locator(".software-description").innerText(),
      /opstartbare USB-stick/,
    );
    for (const width of [1280, 390]) {
      await p.setViewportSize({ width, height: 820 });
      await p.screenshot({ path: "out/software-" + width + ".png" });
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
    }
    await button("Content beheren").click();
    await button("Losse content").click();
    await p.getByLabel("Alleen geïnstalleerd").check();
    await p
      .locator(".catalog-sections")
      .getByRole("button", { name: "Software" })
      .click();
    await p.locator("[data-installed=" + id + "] .wk-remove").click();
    assert(existsSync(file));
    await button("Definitief verwijderen").click();
    await p
      .locator("[data-installed=" + id + "]")
      .waitFor({ state: "detached" });
    assert(!existsSync(file));
  });
  console.log("PASS software");
}
async function guideTests() {
  await session(async (p) => {
    const provider = p.getByLabel("Bron", { exact: true });
    assert.equal(await provider.inputValue(), "");
    if (process.env.COD_OPENSTAX) {
      await provider.selectOption("OpenStax");
      await p.locator("[data-source=openstax-775]").waitFor();
      assert.equal(await p.locator("[data-source=local-support]").count(), 0);
      await provider.selectOption("");
    }
    await p
      .getByLabel("Categorie", { exact: true })
      .selectOption("emergency-plans");
    await p.locator("[data-source=local-fr-note] input").check();
    await p.getByText(/Vereist · Bijlage/).waitFor();
    await p.locator("[data-source=local-support] input").check();
    await p.getByTestId("wiki-download").click();
    await installed(p, "local-support");
    await p.getByRole("button", { name: "Bibliotheek", exact: true }).click();
    await p
      .getByLabel("Categorie", { exact: true })
      .selectOption("emergency-plans");
    await p.getByRole("heading", { name: "Noodplannen" }).waitFor();
    for (const width of [1280, 390]) {
      await p.setViewportSize({ width, height: 880 });
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
      await p.screenshot({
        path: "out/guides-" + width + ".png",
        fullPage: true,
      });
    }
  });
  renameSync(dir, dir + " moved");
  dir += " moved";
  exe = dir + "/Launchers/CarryOnDrive";
  const offline = await browser.newContext({
    offline: true,
    javaScriptEnabled: false,
  });
  const page = await offline.newPage();
  await page.goto(new URL("file://" + dir + "/START-HERE.html").href);
  await page.locator('a[href^="Library/Packages/"]').click();
  await page.getByText("Extra", { exact: false }).waitFor({ timeout: 4000 });
  await offline.close();
  await session(async (p) => {
    await p.getByRole("button", { name: "Bibliotheek", exact: true }).click();
    const opened = p.waitForEvent("popup");
    await p.getByRole("button", { name: "Offline lezen", exact: true }).click();
    const tab = await opened;
    await tab.getByText("Extra", { exact: false }).waitFor({ timeout: 4000 });
    await tab.close();
    await p
      .getByRole("button", { name: "Content beheren", exact: true })
      .click();
    await p.getByRole("button", { name: "Losse content", exact: true }).click();
    await p.getByLabel("Alleen geïnstalleerd").check();
    const del = p
      .locator("[data-installed=local-support]")
      .getByRole("button", { name: "Verwijderen" });
    await del.click();
    await p.getByRole("button", { name: "Annuleren", exact: true }).click();
    await del.click();
    await p.getByRole("button", { name: "Definitief verwijderen" }).click();
    await del.waitFor({ state: "detached" });
  });
  await session(async (p) => {
    await p.locator("[data-source=local-fr-note] input").check();
    await p.getByTestId("wiki-download").click();
    for (const id of ["local-fr-note", "local-support"]) await installed(p, id);
  });
  if (process.env.COD_OPENSTAX) {
    const src = JSON.parse(readFileSync("internal/library/openstax.json")).find(
      (x) => x.ID === "openstax-775",
    );
    await session(async (p) => {
      await p
        .getByLabel("Categorie", { exact: true })
        .selectOption("textbooks");
      await p.locator("[data-source=" + src.ID + "] input").check();
      await p.getByTestId("wiki-download").click();
      await installed(p, src.ID, 90000);
    });
    await session(async (p) => {
      await p.getByRole("button", { name: "Bibliotheek", exact: true }).click();
      await p
        .getByLabel("Categorie", { exact: true })
        .selectOption("textbooks");
      await p.getByText(src.EN, { exact: true }).first().waitFor();
    });
    assert(readFileSync(dir + "/START-HERE.html", "utf8").includes(src.Digest));
    assert.equal(
      createHash("sha256")
        .update(
          readFileSync(
            dir + "/Library/Packages/" + src.ID + "-" + src.Digest + ".pdf",
          ),
        )
        .digest("hex"),
      src.Digest,
    );
    console.log("PASS OpenStax live, restart, offline link and SHA-256");
  }
  if (process.env.COD_GUIDES === "1") {
    const sources = JSON.parse(
      readFileSync("internal/library/guides.json", "utf8"),
    );
    await session(async (p) => {
      for (const src of sources) {
        await p.locator("[data-source=" + src.ID + "] input").check();
        await p.getByTestId("wiki-download").click();
        await installed(p, src.ID, 119000);
      }
    });
    const offline = await browser.newContext({
      offline: true,
      javaScriptEnabled: false,
    });
    const page = await offline.newPage();
    await page.goto(new URL("file://" + dir + "/START-HERE.html").href);
    for (const src of sources) {
      const link = await page
        .locator('a[href*="' + src.Digest + '"]')
        .getAttribute("href");
      const pdf = readFileSync(fileURLToPath(new URL(link, page.url())));
      assert.equal(createHash("sha256").update(pdf).digest("hex"), src.Digest);
    }
    await offline.close();
    console.log("PASS live PDF downloads via UI and offline hashes after exit");
  }
  console.log(
    "PASS guides desktop/mobile, offline file links, restart and removal",
  );
}

async function installed(p, id, timeout = 30000) {
  await p.waitForFunction(
    async (id) => {
      const r = await fetch("/api/wiki/state", {
        method: "POST",
        headers: { "X-Session": sessionStorage.getItem("session") },
      });
      return (await r.json()).Installed.some((b) => b.Name === id);
    },
    id,
    { polling: 400, timeout },
  );
}
async function supplyTests() {
  const file = dir + "/Personal/emergency-supplies.json";
  const go = async (p) => {
    await p
      .locator("header")
      .getByRole("button", { name: "Hulpmiddelen" })
      .click();
    await p
      .getByRole("button", { name: "Voorraadplanner", exact: true })
      .click();
    await p.waitForFunction(
      () => document.querySelector(".supplies fieldset")?.disabled === false,
    );
  };
  await session(async (p) => {
    await go(p);
    await p.getByLabel("Kinderen").fill("1");
    await p.getByLabel("Tampons nodig").fill("8");
    await p.getByLabel("Tampons in huis").fill("2");
    await p.getByLabel("Toiletpapier nodig").fill("4");
    await p.getByRole("button", { name: "Bibliotheek", exact: true }).click();
    assert.equal(await p.locator(".supplies").count(), 0);
    await go(p);
    assert.equal(await p.getByLabel("Tampons in huis").inputValue(), "2");
    for (const width of [320, 390, 768, 900, 1181, 1280]) {
      await p.setViewportSize({ width, height: 820 });
      await p.evaluate(() => scrollTo(0, 0));
      await p.screenshot({ path: "out/tools-" + width + ".png" });
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
    }
    const radio = p.getByLabel("Radio op batterijen in huis");
    await radio.press("ArrowUp");
    assert.equal(await radio.inputValue(), "1");
    await radio.fill("0.01");
    assert(await p.getByText("Plan opslaan").isDisabled());
    await radio.press("ArrowUp");
    assert.equal(await radio.inputValue(), "1");
    await p.getByLabel("Huisdieren").fill("1");
    await p.getByLabel("Dagen", { exact: true }).fill("5");
    assert(
      (await p.locator(".sup-line").first().innerText()).includes("Nog 30 L"),
    );
    await p.getByLabel("Dagen", { exact: true }).fill("3");
    await p.getByLabel("Water in huis").fill("4.5");
    assert(
      (await p.locator(".sup-line").first().innerText()).includes("13,5 L"),
    );
    await p.getByLabel("Water houdbaar tot").fill("2020-01-01");
    assert(
      (await p.locator(".sup-line").first().innerText()).includes("Nog 18 L"),
    );
    await p.getByLabel("Eigen artikel").fill("Zakdoeken");
    await p.locator(".sup-add button").click();
    assert(!existsSync(file));
    for (const width of [320, 390, 1280]) {
      await p.setViewportSize({ width, height: 820 });
      await p.evaluate(() => scrollTo(0, 0));
      await p.locator(".supplies").evaluate((e) => e.scrollIntoView());
      await p.screenshot({ path: "out/supply-" + width + ".png" });
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
    }
    await p.getByText("Plan opslaan").click();
    await p.getByText("Opgeslagen op deze schijf.", { exact: true }).waitFor();
  });
  await session(async (p) => {
    await go(p);
    assert.equal(await p.getByLabel("Water in huis").inputValue(), "4.5");
    await p.getByRole("button", { name: /Boodschappen/ }).click();
    const [dl] = await Promise.all([
      p.waitForEvent("download"),
      p.getByText("Lijst opslaan (.txt)").click(),
    ]);
    await p.emulateMedia({ media: "print" });
    assert(await p.locator(".sup-print").isVisible());
    assert(!(await p.getByLabel("Water in huis").isVisible()));
    assert(!(await p.locator(".sup-house").isVisible()));
    await p.pdf({ path: "out/supply-print.pdf", format: "A4" });
    await p.emulateMedia({ media: "screen" });
    const data = readFileSync(await dl.path(), "utf8");
    assert(
      data.includes("Zakdoeken") &&
        data.includes("Water — 18 L") &&
        data.includes("Dierenvoer — 3") &&
        data.includes("Tampons — 6") &&
        data.includes("Toiletpapier — 4 rollen") &&
        !data.includes("Maandverband"),
    );
    p.once("dialog", (d) => d.dismiss());
    await p.getByText("Plan verwijderen").click();
    assert(existsSync(file));
    p.once("dialog", (d) => d.accept());
    await p.getByText("Plan verwijderen").click();
    await p.getByText("Plan verwijderen").waitFor({ state: "hidden" });
    assert(!existsSync(file));
  });
  const old = {
    Revision: "legacy",
    Adults: 1,
    Children: 0,
    Pets: 0,
    Days: 3,
    Items: [
      { ID: "hygiene", Name: "", Goal: 2, Stock: 1, Date: "" },
      { ID: "custom", Name: "Eigen test", Goal: 3, Stock: 2, Date: "" },
    ],
  };
  writeFileSync(file, JSON.stringify(old));
  await session(async (p) => {
    await go(p);
    assert.equal(await p.getByLabel("Hygiënepakket in huis").inputValue(), "1");
    assert.equal(await p.getByLabel("Eigen test in huis").inputValue(), "2");
    assert.equal(await p.getByLabel("Tampons nodig").inputValue(), "0");
    assert.deepEqual(JSON.parse(readFileSync(file, "utf8")), old);
  });
  console.log("PASS supply offline, expiry, export, restart, delete");
}
