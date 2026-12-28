import { setupDutch, verifyManage } from "./welcome.mjs";
import { selection } from "./selection.mjs";
import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { resolve } from "node:path";
import {
  chmodSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  unlinkSync,
  writeFileSync,
  statfsSync,
} from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
const source = resolve(process.argv[2]);
const local = resolve(mkdtempSync("out/test-"));
const root = process.argv[3]
  ? resolve(mkdtempSync(process.argv[3] + "/M0-"))
  : local;
const exe = "/Launchers/CarryOnDrive";
const read = (p) => readFileSync(p, "utf8");
const browser = await chromium.launch({
  channel: "chrome",
  args: ["--disable-background-networking"],
});
const external = [];
writeFileSync(local + "/open", '#!/bin/sh\necho "$1" > "$0.url"\n', {
  mode: 0o700,
});
async function verify(dir, width = 1280, languageTest = "") {
  const page = await browser.newPage({
    locale:
      languageTest === "quit"
        ? "fr-FR"
        : languageTest === "empty"
          ? "en-GB"
          : "nl-BE",
    viewport: { width, height: 850 },
  });
  page.setDefaultTimeout(5000);
  await page.route("**/*", (route) => {
    const u = new URL(route.request().url());
    if (u.hostname === "127.0.0.1") return route.continue();
    external.push(u.hostname);
    return route.abort();
  });
  const proc = spawn(dir + exe, [], { env: { ...process.env, PATH: local } });
  const exit = once(proc, "exit");
  try {
    for (let i = 0; i < 200 && !existsSync(local + "/open.url"); i++)
      await delay(40);
    const target = read(local + "/open.url").trim();
    unlinkSync(local + "/open.url");
    await page.goto(target);
    await page.locator("h1").waitFor();
    assert.equal(
      await page.locator(".wordmark span").innerText(),
      "Keep calm and",
    );
    if (languageTest === "locked" || languageTest === "permissions") {
      const notice = page.locator(".read-notice");
      assert.match(
        await notice.innerText(),
        languageTest === "locked" ? /andere sessie/ : /schrijfrechten/,
      );
      await page.getByRole("button", { name: "Content beheren" }).click();
      assert.equal(await page.locator(".plan-open").count(), 0);
      await notice.waitFor();
      await page.screenshot({
        path: "out/" + languageTest + ".png",
        clip: { x: 0, y: 0, width, height: 470 },
      });
      await page.getByText("Afsluiten", { exact: true }).click();
      assert.equal((await exit)[0], 0);
      return;
    }
    assert.equal(await page.locator(".read-notice").count(), 0);
    if (languageTest === "return") {
      assert.equal(await page.locator(".welcome").count(), 0);
    } else {
      await page.locator(".welcome").waitFor();
      const english = ["quit", "empty"].includes(languageTest);
      assert.equal(
        await page.locator(".preferences select").first().inputValue(),
        english ? "en" : "nl",
      );
      assert.deepEqual(
        await page.locator(".preferences li span").allTextContents(),
        languageTest === "quit"
          ? ["French", "English"]
          : english
            ? ["English"]
            : ["Nederlands", "Engels"],
      );
      await page
        .getByRole("button", {
          name: english ? "Next" : "Volgende",
          exact: true,
        })
        .click();
      const country = page.getByLabel(english ? "Main country" : "Hoofdland", {
        exact: true,
      });
      assert.equal(await country.inputValue(), "");
      assert.ok((await country.locator("option").count()) > 240);
      if (!english) {
        await country.selectOption("NL");
        await page.getByLabel("Extra land toevoegen").selectOption("BE");
      }
      await page
        .getByRole("button", { name: english ? "Back" : "Terug", exact: true })
        .click();
      if (english)
        await page.getByLabel("Interface language").selectOption("nl");
      if (!english)
        await page.screenshot({
          path: "out/welcome-" + width + ".png",
          fullPage: true,
        });
      await page.getByLabel("Interfacetaal").selectOption("en");
      await page.getByText("Welcome to CarryOnDrive").waitFor();
      if (languageTest === "quit") {
        await page.getByLabel("Add preferred language").selectOption("deu");
        assert.deepEqual(
          await page.locator(".preferences li span").allTextContents(),
          ["French", "English", "German"],
        );
        await page.getByText("Quit", { exact: true }).click();
        assert.equal((await exit)[0], 0);
        return;
      }
      await page.getByLabel("Interface language").selectOption("nl");
      if (languageTest === "empty") {
        await page.getByRole("button", { name: "Engels verwijderen" }).click();
        const steps = [];
        page.on("request", (r) => {
          const action = new URL(r.url()).pathname.split("/").pop();
          if (["reader", "refresh", "download", "batch"].includes(action))
            steps.push(action);
        });
        if (!process.env.COD_SETUP)
          await page.route(/\/api\/wiki\/(reader|refresh|setup-catalogue)$/, (r) =>
            r.fulfill({ status: 503, body: "Offline" }),
          );
        for (let i = 0; i < 3; i++) {
          await page
            .getByRole("button", { name: "Volgende", exact: true })
            .click();
        }
        await page
          .getByRole("button", { name: "Later instellen", exact: true })
          .click();
        await page.locator(".profile-options").waitFor({timeout:220000});
        assert.equal(await page.locator(".profile-options input:checked").count(),0);
        await page.getByRole("button",{name:"Volgende",exact:true}).click();
        await page.getByRole("button",{name:"Aan de slag"}).click();
        await page.locator(".setup-tips button").first().click();
        if (process.env.COD_SETUP) assert.ok(existsSync(dir+"/Config/catalog/kiwix.xml"));
        assert.deepEqual(steps,[]);
        console.log("PASS automatic setup", steps);
        await verifyManage(page);
      } else await setupDutch(page);
    }
    if (languageTest === "return") {
      assert.equal(
        await page.locator("h1").innerText(),
        "What are you looking for?",
      );
      assert.equal(await page.locator("html").getAttribute("lang"), "en");
      await page.getByRole("button", { name: "Settings" }).click();
      assert.equal(
        await page.locator(".preferences li span").first().innerText(),
        "English",
      );
      await page.screenshot({
        path: "out/settings-mobile.png",
        fullPage: true,
      });
      assert.equal(await page.getByLabel("Main country").inputValue(), "NL");
      await page.getByRole("button", { name: "Belgium remove" }).waitFor();
      await page.getByLabel("Interface language").selectOption("nl");
      await page.getByRole("button", { name: "Save", exact: true }).click();
      await page.getByText("Wat zoek je?", { exact: true }).waitFor();
    }
    const id = JSON.parse(read(dir + "/Config/library.json")).ID;
    assert.equal(await page.locator(".mode").getAttribute("data-id"), id);
    assert.equal(await page.locator(".mode").getAttribute("data-path"), dir);
    assert.match(
      await page.locator(".mode").innerText(),
      /Lezen en schrijven/i,
    );
    assert.ok(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    const disk = statfsSync(dir);
    await page.getByRole("button", { name: "Content beheren" }).click();
    await page.locator(".capacity").waitFor();
    assert.equal(
      +(await page.locator(".capacity").getAttribute("data-total")),
      disk.blocks * disk.bsize,
    );
    await page.locator(".home").click();
    assert.equal(page.url().includes("#"), false);
    await page.screenshot({
      path: "out/start-" + width + ".png",
      fullPage: true,
    });
    if (languageTest === "empty") await verify(dir, 390, "locked");
    if (process.env.COD_SELECTION === "1") await selection(page, width);
    if (languageTest === "save") {
      await page.getByRole("button", { name: "Instellingen" }).click();
      await page.getByLabel("Voorkeurstaal toevoegen").selectOption("eng");
      await page.getByRole("button", { name: "Engels omhoog" }).click();
      await page.getByLabel("Interfacetaal").selectOption("en");
      await page.getByRole("button", { name: "Opslaan", exact: true }).click();
      await page
        .getByText("What are you looking for?", { exact: true })
        .waitFor();
      await page
        .getByRole("button", { name: "Manage content", exact: true })
        .click();
      await page
        .getByRole("button", { name: "Individual items", exact: true })
        .click();
      await page.screenshot({ path: "out/english.png" });
      await page.getByText("Quit", { exact: true }).click();
    } else await page.getByText("Afsluiten", { exact: true }).click();
    assert.equal((await exit)[0], 0);
    return id;
  } finally {
    proc.kill();
    await page.close();
  }
}
try {
  const a = root + "/A",
    b = root + "/B",
    moved = root + "/Test één";
  for (const d of [a, b]) {
    mkdirSync(d + "/Launchers", { recursive: true });
    copyFileSync(source + exe, d + exe);
  }
  await verify(a, 390, "quit");
  const first = await verify(a, 390);
  const settings = a + "/Config/settings.json";
  writeFileSync(settings, '{"check":"retained"}');
  await verify(a, 1280, "save");
  assert.deepEqual(JSON.parse(read(settings)), {
    connection: "auto",
    check: "retained",
    countries: ["NL", "BE"],
    preferredLanguages: ["eng", "nld"],
    interfaceLanguage: "en",
  });
  renameSync(a, moved);
  assert.equal(await verify(moved, 390, "return"), first);
  assert.deepEqual(JSON.parse(read(moved + "/Config/settings.json")), {
    connection: "auto",
    check: "retained",
    countries: ["NL", "BE"],
    preferredLanguages: ["eng", "nld"],
    interfaceLanguage: "nl",
  });
  assert.notEqual(first, await verify(b, 1280, "empty"));
  assert.deepEqual(
    JSON.parse(read(b + "/Config/settings.json")).preferredLanguages,
    [],
  );
  assert.deepEqual(external, []);
  const blocked = local + "/blocked";
  copyFileSync(source + exe, blocked);
  chmodSync(blocked, 0o600);
  assert.equal(spawnSync(blocked).error?.code, "EACCES");
  assert.ok(read(b + "/START-HERE.html").includes("Leeswijzer"));
  const lock = local + "/readonly";
  mkdirSync(lock + "/Launchers", { recursive: true });
  copyFileSync(source + exe, lock + exe);
  const inspect = () =>
    JSON.parse(
      spawnSync(lock + exe, ["--inspect"], { encoding: "utf8" }).stdout,
    );
  assert.equal(inspect().Mode, "write");
  chmodSync(lock + "/Config/write.lock", 0o444);
  assert.equal(inspect().Mode, "read");
  assert.equal(inspect().OtherSession, false);
  await verify(lock, 390, "permissions");
  assert.ok(read(lock + "/START-HERE.html").includes("Leeswijzer"));
  console.log(
    "PASS 2 IDs, move and restart, retained settings, disk GB, shutdown, no external page requests, blocked copy, read mode",
  );
} finally {
  await browser.close();
}
