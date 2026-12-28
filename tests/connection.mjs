import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { once } from "node:events";
import {
  mkdtempSync,
  readFileSync,
  existsSync,
  writeFileSync,
  cpSync,
  unlinkSync,
  renameSync,
} from "node:fs";
import { resolve } from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import assert from "node:assert/strict";
const root = resolve(mkdtempSync("out/connection-")),
  seed = resolve(process.argv[2]);
for (const part of ["Launchers", "Config", "Library", "Apps"])
  cpSync(seed + "/" + part, root + "/" + part, { recursive: true });
const settings = root + "/Config/settings.json";
const prefs = JSON.parse(readFileSync(settings));
delete prefs.connection;
prefs.interfaceLanguage = "nl";
prefs.preferredLanguages = ["nld", "eng"];
prefs.countries = ["NL"];
writeFileSync(settings, JSON.stringify(prefs));
writeFileSync(root + "/open", '#!/bin/sh\necho "$1" > "$0.url"\n', {
  mode: 0o700,
});
const browser = await chromium.launch({
  channel: "chrome",
  args: ["--disable-background-networking"],
});
async function test(phase) {
  const context = await browser.newContext({
    locale: phase === 2 ? "en-US" : "nl-NL",
    serviceWorkers: "block",
  });
  const errors = [],
    outgoing = [];
  let mode = "";
  let holdState;
  await context.route("**/*", async (route) => {
    const u = new URL(route.request().url());
    if (u.hostname !== "127.0.0.1") {
      outgoing.push(u.origin);
      return route.abort();
    }
    if (u.pathname === "/api/wiki/state" && holdState) await holdState;
    if (mode && u.pathname.startsWith("/api/connection"))
      return route.fulfill({
        json: { State: mode, Unavailable: mode === "limited" ? ["Kiwix"] : [] },
      });
    return route.continue();
  });
  const p = await context.newPage();
  p.setDefaultTimeout(11000);
  p.on("pageerror", (err) => errors.push(err.message));
  const exe = root + "/Launchers/CarryOnDrive";
  const proc = spawn(
    phase === 2 ? "/usr/bin/sandbox-exec" : exe,
    phase === 2
      ? [
          "-p",
          '(version 1)(allow default)(deny network-outbound)(allow network-outbound (remote ip "localhost:*"))',
          exe,
        ]
      : [],
    { env: { ...process.env, PATH: root }, stdio: "ignore" },
  );
  const exit = once(proc, "exit");
  const button = (name) => p.getByRole("button", { name, exact: true });
  const state = async (name) => {
    mode = name;
    await p.evaluate(() => window.dispatchEvent(new Event("recheck")));
    await p.locator(".net." + name).waitFor();
  };
  const widths = async (name) => {
    for (let width of [320, 390, 1280]) {
      await p.setViewportSize({ width, height: 900 });
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
        name + " " + width,
      );
      await p.screenshot({
        path: "out/m15-" + name + "-" + width + ".png",
        fullPage: true,
      });
    }
  };
  try {
    for (let i = 0; i < 300 && !existsSync(root + "/open.url"); i++)
      await delay(60);
    await p.goto(readFileSync(root + "/open.url", "utf8").trim());
    unlinkSync(root + "/open.url");
    await p.locator(".finder input:enabled").waitFor();
    assert.equal(await p.locator("[data-installed]").count(), 0);
    if (phase === 1) {
      await p.locator(".net.unset").waitFor();
      await button("Verbinding instellen").click();
      await p.locator(".offline-choice input").uncheck();
      await button("Opslaan").click();
      await p.locator(".net.online").waitFor({ timeout: 18000 });
      await widths("home");
      const input = p.getByRole("searchbox");
      await input.fill("qqzzz");
      await input.press("Enter");
      await p.getByText("Geen lokale resultaten.").waitFor();
      await input.fill("");
      for (const width of [320, 390, 1280]) {
        await p.setViewportSize({ width, height: 900 });
        let release;
        holdState = new Promise((resolve) => {
          release = resolve;
        });
        await button("Content beheren").click();
        await p.locator('.capacity[aria-busy="true"]').waitFor();
        const positions = () =>
          p.locator(".drive-tabs button").evaluateAll((nodes) =>
            nodes.map((el) => {
              const r = el.getBoundingClientRect();
              return [r.x, r.y];
            }),
          );
        const before = await positions();
        assert.equal(before.length, 6);
        release();
        holdState = null;
        await p
          .locator('.capacity[aria-busy="true"]')
          .waitFor({ state: "detached" });
        assert.deepEqual(
          await positions(),
          before,
          "stable navigation at " + width,
        );
        await button("Bibliotheek").click();
        await p.getByRole("searchbox").waitFor();
      }
      await button("Content beheren").click();
      await p.locator(".plan-open").waitFor();
      await p.locator(".inventory li").first().waitFor();
      await widths("manage");
      await button("Losse content").click();
      await p.getByLabel("Alleen geïnstalleerd").check();
      await p.locator(".wk-source-list h2").first().waitFor();
      await widths("local");
      await button("Overzicht").click();
      await p.locator(".inventory li").first().waitFor();
      await button("Bibliotheek").click();
      await p.getByRole("searchbox").waitFor();
      await button("Content beheren").click();
      await state("limited");
      assert(!(await p.getByTestId("tool-updates").count()));
      await button("Losse content").click();
      assert.equal(await p.locator(".wk-local").count(), 0);
      await p.getByLabel("Bron", { exact: true }).selectOption("OpenStax");
      await p.locator("[data-source=openstax-775] input").check();
      assert(await p.getByTestId("wiki-download").isEnabled());
      await state("online");
      await p.locator(".plan-open").click();
      await p.getByLabel("Maker", { exact: true }).check();
      await p.getByText("Selectie op deze schijf bewaard").waitFor();
      await widths("profiles");
      await state("offline");
      assert(await p.locator(".plan-total button.switch").isDisabled());
      assert(await p.getByLabel("Maker", { exact: true }).isChecked());
      await button("Content beheren").click();
      await p.getByTestId("tool-audit").waitFor();
      assert(!(await p.locator(".plan-open").count()));
      await widths("offline");
      mode = "";
      await button("Instellingen").click();
      await p.locator(".offline-choice input").check();
      await button("Opslaan").click();
      await p.locator(".net.manual").waitFor();
    } else {
      await p.locator(".net.manual").waitFor();
      await p.locator(".net").focus();
      await p.keyboard.press("Enter");
      await p.locator(".net-dialog[open]").waitFor();
      await p.keyboard.press("Escape");
      const field = p.getByRole("searchbox");
      await field.fill("Amsterdam");
      await field.press("Enter");
      await p
        .locator(".hit-group[data-archive] .hit span")
        .first()
        .waitFor({ timeout: 30000 });
      await p
        .locator(".finder p[role=status]")
        .filter({ hasText: "Resultaten voor" })
        .waitFor();
      await widths("search");
      const hit = p
        .locator(".hit-group[data-archive] .hit")
        .filter({ has: p.locator("span") })
        .first();
      assert((await p.locator(".hit-group[data-archive]").count()) >= 2);
      assert(
        await p
          .locator(".hit-group[data-archive] .hit")
          .evaluateAll((nodes) =>
            nodes.some(
              (n) =>
                !n
                  .querySelector("strong")
                  .innerText.toLowerCase()
                  .includes("amsterdam") &&
                n
                  .querySelector("span")
                  ?.innerText.toLowerCase()
                  .includes("amsterdam"),
            ),
          ),
      );
      const article = context.waitForEvent("page");
      await hit.click();
      const openedArticle = await article;
      const iframe = openedArticle
        .frameLocator("#content_iframe")
        .locator("body");
      await iframe.waitFor({ timeout: 30000 });
      await openedArticle.waitForFunction(
        () =>
          document
            .querySelector("#content_iframe")
            ?.contentWindow?.location.pathname.includes("/content/") &&
          document.querySelector("#content_iframe").contentDocument.body
            .innerText.length > 60,
      );
      console.log(
        "Article",
        openedArticle.url().split("#")[1],
        await iframe.innerText().then((s) => s.slice(0, 60)),
      );
      await field.fill("Rotterdam");
      await field.press("Enter");
      await p
        .locator(".finder p[role=status]")
        .filter({ hasText: "Rotterdam" })
        .waitFor();
      assert.equal(await openedArticle.evaluate(() => localStorage.getItem("userlang")), "nl");
      await openedArticle.reload();
      await iframe.waitFor({ timeout: 30000 });
      await openedArticle.close();
      await button("Bibliotheek").click();
      await widths("library");
      const opened = context.waitForEvent("page", { timeout: 30000 });
      await button("Offline lezen").first().click();
      const viewer = await opened;
      await viewer
        .frameLocator("#content_iframe")
        .locator("body")
        .waitFor({ timeout: 30000 });
      for (const width of [320, 390, 420, 768, 1280]) {
        await viewer.setViewportSize({ width, height: 800 });
        await viewer.waitForFunction(
          () =>
            getComputedStyle(document.querySelector("#kiwixtoolbar"))
              .getPropertyValue("--carryondrive-reader")
              .trim() === "1",
        );
        assert(
          await viewer.evaluate(
            () => document.documentElement.scrollWidth <= innerWidth,
          ),
        );
        if (width >= 768)
          assert(
            (await viewer.locator("#kiwixtoolbar").boundingBox()).height < 82,
          );
      }
      const searchBox = viewer.locator("#kiwixsearchbox");
      assert.match(await searchBox.getAttribute("placeholder"), /zoek/i);
      await searchBox.fill("Amsterdam");
      await searchBox.press("Enter");
      const frame = viewer.frameLocator("#content_iframe");
      await frame.locator("#cod-results").waitFor({ state: "attached" });
      const first = frame.locator(".results a").first();
      await first.waitFor();
      await first.click();
      await frame.locator("#cod-results").waitFor({ state: "detached" });
      await viewer.waitForFunction(() =>
        document
          .querySelector("#content_iframe")
          .contentWindow.location.pathname.includes("/content/"),
      );
      await frame.locator("#cod-article").waitFor({ state: "attached" });
      await viewer.emulateMedia({ colorScheme: "dark" });
      await viewer.waitForFunction(() => {
        const doc = document.querySelector("#content_iframe").contentDocument;
        return doc.defaultView.getComputedStyle(doc.body).backgroundColor === "rgb(250, 250, 248)";
      });
      assert(!await viewer.locator("#uiLanguageSelectorButton").isVisible());
      const closed = viewer.waitForEvent("close");
      await viewer.getByRole("button", {name:"Terug naar CarryOnDrive"}).click();
      await closed;
      assert(!p.isClosed());
      await button("Instellingen").click();
      await p.locator(".preferences select").first().selectOption("en");
      await button("Opslaan").click();
      await button("Library").click();
      const english = context.waitForEvent("page");
      await button("Read offline").first().click();
      const enViewer = await english;
      await enViewer.frameLocator("#content_iframe").locator("body").waitFor();
      assert.match(await enViewer.locator("#kiwixsearchbox").getAttribute("placeholder"), /search/i);
      await enViewer.setViewportSize({width:390,height:800});
      const closedEnglish = enViewer.waitForEvent("close");
      await enViewer.getByRole("button", {name:"Back to CarryOnDrive"}).click();
      await closedEnglish;
      await button("Settings").click();
      await p.locator(".preferences select").first().selectOption("nl");
      await button("Save").click();
      await button("Content beheren").click();
      await p.getByTestId("tool-audit").waitFor();
      assert(!(await p.locator(".plan-open").count()));
      await p.locator(".home").click();
      renameSync(root + "/Config/write.lock", root + "/Config/lost.lock");
      await p.evaluate(() => window.dispatchEvent(new Event("focus")));
      await p.locator(".drive-lost").waitFor();
      renameSync(root + "/Config/lost.lock", root + "/Config/write.lock");
    }
    assert.deepEqual(errors, []);
    assert.deepEqual(outgoing, []);
    await button("Afsluiten").click();
    assert.equal((await exit)[0], 0);
    console.log("PASS phase", phase);
  } finally {
    if (proc.exitCode === null) proc.kill();
    await context.close();
  }
}
try {
  await test(1);
  await test(2);
} finally {
  await browser.close();
}
