import { setupDutch } from "./welcome.mjs";
import { chromium } from "playwright-core";
import { once } from "node:events";
import { spawn } from "node:child_process";
import { resolve } from "node:path";
import { createHash } from "node:crypto";
import {
  copyFileSync,
  createReadStream,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  statSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
import assert from "node:assert/strict";

if (!process.argv[2]) throw Error("Gebruik node tests/resume.mjs <launcher>");
const queue = process.env.COD_QUEUE === "1";
const dir = resolve(mkdtempSync("out/resume-"));
console.log("Bewijsmap", dir);
mkdirSync(dir + "/Launchers");
const exe = dir + "/Launchers/CarryOnDrive";
copyFileSync(process.argv[2], exe);
writeFileSync(dir + "/open", '#!/bin/sh\numask 077\necho "$1" > "$0.url"\n', {
  mode: 0o700,
});
const json = (path) => JSON.parse(readFileSync(path, "utf8"));
const browser = await chromium.launch({
  channel: "chrome",
  args: ["--disable-background-networking"],
});
async function session(run) {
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
    await page.goto(target);
    await setupDutch(page);
    await page
      .getByRole("button", { name: "Content beheren", exact: true })
      .click();
    await page
      .getByRole("button", { name: "Losse content", exact: true })
      .click();
    await run(page);
    await page.getByRole("button", { name: "Afsluiten", exact: true }).click();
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
  const state = dir + "/Updates/wiki.json";
  const part = (d) => dir + "/Updates/staging/" + d.Digest + ".part";
  await session(async (page) => {
    await page.getByTestId("wiki-refresh").click();
    await page.getByTestId("wiki-nl-top-mini").check({ timeout: 95000 });
    await page.getByTestId("wiki-download").click();
    for (let i = 0; i < 6000; i++) {
      if (
        existsSync(state) &&
        statSync(part(json(state)), { throwIfNoEntry: false })?.size > 0
      )
        break;
      await delay(15);
    }
    if (queue) {
      await page
        .getByLabel("Categorie", { exact: true })
        .selectOption("wikivoyage");
      await page.getByTestId("wiki-wikivoyage-nl-all-nopic").check();
      const button = page.getByTestId("wiki-download");
      await button.click();
      const list = page.getByRole("region", { name: "Wachtrij" });
      await list.waitFor();
      assert.equal(json(dir + "/Updates/kiwix-queue.json").length, 2);
      await list.getByRole("button", { name: /^Download annuleren/ }).click();
      await page.getByRole("button",{name:"Definitief annuleren"}).click();
      await list.waitFor({ state: "hidden" });
      await page.getByTestId("wiki-wikivoyage-nl-all-nopic").check();
      await button.click();
      await list.waitFor();
    }
    await page.getByText("Pauzeren", { exact: true }).click();
    await page.getByText("Hervatten", { exact: true }).waitFor();
    await page.screenshot({ path: dir + "/paused.png" });
  });
  const d = json(state);
  assert.match(d.File, /^wikipedia_nl_top_mini_.*\.zim$/);
  assert.match(d.Digest, /^[0-9a-f]{64}$/);
  const saved = statSync(part(d));
  console.log("Pauze", saved.size, d.Size);
  assert.ok(saved.size > 0 && saved.size < d.Size);
  let minimum;
  await session(async (page) => {
    if (queue) await page.getByRole("region", { name: "Wachtrij" }).waitFor();
    const bar = page.locator(".wk-progress progress");
    await bar.waitFor();
    assert.equal(Number(await bar.getAttribute("value")), saved.size);
    assert.equal(Number(await bar.getAttribute("max")), d.Size);
    await page.evaluate(() => {
      window.minimum = Infinity;
      function sample() {
        const el = document.querySelector(".wk-progress progress");
        if (el?.getClientRects().length)
          window.minimum = Math.min(window.minimum, el.value);
        requestAnimationFrame(sample);
      }
      sample();
    });
    await page.getByText("Hervatten", { exact: true }).click();
    await page
      .getByRole("button", { name: "Bibliotheek", exact: true })
      .click();
    await page
      .getByTestId("wiki-open-nl-top-mini")
      .first()
      .waitFor({ timeout: 300000 });
    if (queue) {
      await page
        .getByTestId("wiki-open-wikivoyage-nl-all-nopic")
        .first()
        .waitFor({ timeout: 90000 });
      assert.equal(json(dir + "/Updates/kiwix-queue.json").length, 0);
      assert.equal(await page.getByTestId("wiki-download").count(), 0);
      assert.deepEqual(
        await page.locator(".wk-source-list h2").allTextContents(),
        ["Wikipedia", "Wikivoyage"],
      );
      await page.screenshot({ path: "out/read-groups.png" });
      await page
        .getByLabel("Categorie", { exact: true })
        .selectOption("wikivoyage");
      assert.equal(await page.getByTestId("wiki-open-nl-top-mini").count(), 0);
      assert.equal(
        await page.getByTestId("wiki-open-wikivoyage-nl-all-nopic").count(),
        1,
      );
      await page.getByRole("button", { name: "Content beheren" }).click();
      await page
        .getByRole("button", { name: "Losse content", exact: true })
        .click();
      await page.getByLabel("Alleen geïnstalleerd").check();
      assert.equal(
        await page.getByText("Offline lezen", { exact: true }).count(),
        0,
      );
      const del = page.getByTestId("wiki-delete-wikivoyage-nl-all-nopic");
      await del.click();
      await page.getByText("Annuleren", { exact: true }).click();
      assert.ok(
        existsSync(
          dir + "/Library/wikivoyage/wikivoyage_nl_all_nopic_2026-12.zim",
        ) ||
          readFileSync(dir + "/START-HERE.html", "utf8").includes(
            "wikivoyage_nl_all_nopic",
          ),
      );
      await del.click();
      await page.getByText("Definitief verwijderen", { exact: true }).click();
      await del.waitFor({ state: "detached" });
      assert.ok(
        !readFileSync(dir + "/START-HERE.html", "utf8").includes(
          "wikivoyage_nl_all_nopic",
        ),
      );
      console.log("PASS wachtrij, verwijderen, herstart, beide edities gereed");
    }
    minimum = await page.evaluate(() => window.minimum);
    await page.screenshot({ path: dir + "/complete.png" });
  });
  const file = dir + "/Library/Wikipedia/" + d.File;
  assert.equal(statSync(file).size, d.Size);
  assert.equal(statSync(file).ino, saved.ino);
  assert.equal(existsSync(part(d)), false);
  assert.equal(
    json(dir + "/Config/receipts/kiwix/" + d.Digest + ".json").Digest,
    d.Digest,
  );
  const hash = createHash("sha256");
  for await (const chunk of createReadStream(file)) hash.update(chunk);
  assert.equal(hash.digest("hex"), d.Digest);
  console.log("SHA256 OK", d.Digest, "minimum", minimum);
  if (!queue) assert.equal(minimum, saved.size);
} finally {
  await browser.close();
}
