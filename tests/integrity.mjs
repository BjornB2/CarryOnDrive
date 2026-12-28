import { setupDutch } from "./welcome.mjs";
import { chromium } from "playwright-core";
import { once } from "node:events";
import { spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { dirname, resolve } from "node:path";
import {
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  realpathSync,
  statSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
import assert from "node:assert/strict";

if (!process.argv[2])
  throw Error("Gebruik node tests/integrity.mjs <installatiemap in out>");
const source = realpathSync(process.argv[2]);
const out = realpathSync("out");
assert.ok(
  source.startsWith(out + "/"),
  "Gebruik een lokale installatie uit out",
);
const dir = mkdtempSync(out + "/integrity-");
console.log("Bewijsmap", dir);
const json = (path) => JSON.parse(readFileSync(path, "utf8"));
const sha = (path) =>
  createHash("sha256").update(readFileSync(path)).digest("hex");
const receipts = "/Config/receipts/kiwix/";
const edition = readdirSync(source + receipts)
  .filter((name) => /^[a-f0-9]{64}\.json$/.test(name))
  .map((name) => json(source + receipts + name))
  .find((doc) => doc.Name === "wikivoyage_nl_all" && doc.Flavour === "nopic");
assert.ok(edition, "Wikivoyage NL nopic ontbreekt");
assert.match(edition.File, /^wikivoyage_nl_all_nopic_\d{4}-\d{2}\.zim$/);
assert.match(edition.Digest, /^[a-f0-9]{64}$/);
const receipt = receipts + edition.Digest + ".json";
const zim = "/Library/wikivoyage/" + edition.File;
function copy(path) {
  const src = realpathSync(source + path);
  assert.ok(src.startsWith(source + "/"));
  mkdirSync(dirname(dir + path), { recursive: true });
  copyFileSync(src, dir + path);
}
copy("/Launchers/CarryOnDrive");
writeFileSync(dir + "/open", '#!/bin/sh\numask 077\necho "$1" > "$0.url"\n', {
  mode: 0o700,
});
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
  const proc = spawn(dir + "/Launchers/CarryOnDrive", [], {
    env: { ...process.env, PATH: dir },
    stdio: "ignore",
  });
  const exit = once(proc, "exit");
  const link = dir + "/open.url";
  try {
    for (let i = 0; i < 300 && !existsSync(link); i++) await delay(50);
    const target = readFileSync(link, "utf8").trim();
    unlinkSync(link);
    assert.equal(new URL(target).hostname, "127.0.0.1");
    await page.goto(target).catch(() => {
      throw Error("Lokale start mislukt");
    });
    await setupDutch(page);
    await page.waitForFunction(() => !!sessionStorage.getItem("session"));
    const api = (action, ID) =>
      page.evaluate(
        async ({ action, ID }) => {
          const result = await fetch("/api/wiki/" + action, {
            method: "POST",
            headers: { "X-Session": sessionStorage.getItem("session") },
            body: ID ? JSON.stringify({ ID }) : undefined,
            signal: AbortSignal.timeout(120000),
          });
          if (!result.ok) throw Error(action + " HTTP " + result.status);
          if (action === "state") {
            const { Audit, Job, Installed } = await result.json();
            return { Audit, Job, Installed };
          }
        },
        { action, ID },
      );
    await run(api, page);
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

async function waitFor(api, ready) {
  const end = Date.now() + 240000;
  while (Date.now() < end) {
    const state = await api("state");
    assert.ok(state.Audit, "Audit ontbreekt");
    if (state.Audit.Error || state.Job?.Status === "error")
      throw Error("Controle of herstel mislukt");
    if (!state.Audit.Running && ready(state)) return state;
    await delay(350);
  }
  throw Error("Tijdslimiet controle of herstel verstreken");
}

async function audit(api, status) {
  await api("audit");
  const { Audit } = await waitFor(api, () => true);
  const item = Audit.Items?.find((i) => i.File === edition.File);
  assert.ok(item, "Wikivoyage ontbreekt in controle");
  assert.equal(item.Status, status);
  console.log(edition.File, status);
  return item;
}

function verify() {
  const doc = json(dir + receipt);
  assert.equal(doc.ID, edition.ID);
  assert.equal(doc.Digest, edition.Digest);
  assert.equal(doc.File, edition.File);
  assert.equal(statSync(dir + zim).size, edition.Size);
  assert.equal(sha(dir + zim), edition.Digest);
}

try {
  // Laat de launcher eerst zelf een lege bibliotheek aanmaken.
  await session(async () => {});
  const id = json(dir + "/Config/library.json").ID;
  assert.ok(id && id !== json(source + "/Config/library.json").ID);
  for (const path of [
    "/Apps/kiwix-serve",
    "/Config/catalog/kiwix.xml",
    receipt,
    zim,
  ])
    copy(path);
  verify();
  await session((api) => audit(api, "ok"));
  if (process.env.COD_UPDATES === "1") {
    // Simulate an earlier edition in this disposable library only.
    const old = {
      ...edition,
      ID: "trial-older-id",
      File: "wikivoyage_nl_all_nopic_2020-01.zim",
      Date: "2020-01-01T00:00:00Z",
    };
    const oldZim = dir + "/Library/wikivoyage/" + old.File;
    const bytes = readFileSync(dir + zim);
    writeFileSync(
      oldZim,
      Buffer.concat([bytes, Buffer.from("previous-test-copy")]),
    );
    old.Digest = sha(oldZim);
    old.Size = statSync(oldZim).size;
    writeFileSync(dir + receipts + old.Digest + ".json", JSON.stringify(old));
    unlinkSync(dir + receipt);
    unlinkSync(dir + zim);
    await session(async (api, page) => {
      const click = (name) =>
        page.getByRole("button", { name, exact: true }).click();
      await click("Content beheren");

      await page.getByTestId("tool-updates").click();
      await page.getByText(/Automatische updates/).click();
      await page.getByLabel("Controleren op nieuwe edities").selectOption("7");
      await click("Instellingen opslaan");
      await page.getByText(/Automatische updates.*Alleen melden/).waitFor();
      await click("Bijwerken");
      await waitFor(api, ({ Installed }) => Installed.length === 2);
      await page
        .getByText("Bijwerken", { exact: true })
        .waitFor({ state: "hidden" });
      assert.equal(sha(oldZim), old.Digest);
      verify();
      await page.keyboard.press("Escape");
      await click("Bibliotheek");
      await page
        .locator(".wk-source-list .wk-row")
        .filter({
          hasText: new Intl.DateTimeFormat("nl", {
            month: "short",
            year: "numeric",
            timeZone: "UTC",
          }).format(new Date(edition.Date)),
        })
        .locator(".wk-source-link")
        .click();
      const dialog = page.locator(".wk-metadata");
      await dialog.getByText("Zoekindex", { exact: true }).waitFor();
      assert.match(await dialog.innerText(), /openZIM/);
      await page.screenshot({ path: "out/source-details.png" });
      await click("Sluiten");
    });
    await session(async (api, page) => {
      await page.getByRole("button", { name: "Content beheren" }).click();
      await page
        .getByRole("button", { name: "Losse content", exact: true })
        .click();
      await page.getByTestId("tool-updates").click();
      await page.getByText(/Automatische updates.*Alleen melden/).waitFor();
      await page.keyboard.press("Escape");
      assert.equal((await api("state")).Installed.length, 2);
    });
    console.log(
      "PASS versie, bewaren, meldingsbeleid, broninformatie en herstart",
    );
  } else {
    unlinkSync(dir + receipt);
    const before = statSync(dir + zim);
    await session(async (api) => {
      const item = await audit(api, "unregistered");
      assert.ok(item.CanRestore && item.ID, "Herregistratie niet beschikbaar");
      await api("restore", item.ID);
      await waitFor(api, () => existsSync(dir + receipt));
      verify();
      const after = statSync(dir + zim);
      assert.equal(after.ino, before.ino);
      assert.equal(after.mtimeMs, before.mtimeMs);
      await audit(api, "ok");
    });
    // Verander één byte buiten de header, met behoud van de bestandsgrootte.
    const data = readFileSync(dir + zim);
    data[Math.floor(data.length / 2)] ^= 1;
    writeFileSync(dir + zim, data);
    assert.notEqual(sha(dir + zim), edition.Digest);
    await session(async (api) => {
      const item = await audit(api, "damaged");
      assert.ok(
        item.CanDownload && item.ID,
        "Hertoevoegen via download niet beschikbaar",
      );
      await api("repair", item.ID);
      await waitFor(
        api,
        ({ Job, Installed }) =>
          !["downloading", "verifying", "queued"].includes(Job?.Status) &&
          Installed?.some((b) => b.ID === edition.ID) &&
          existsSync(dir + receipt) &&
          existsSync(dir + zim) &&
          sha(dir + zim) === edition.Digest,
      );
      verify();
      await audit(api, "ok");
    });
  }
  assert.equal(sha(source + zim), edition.Digest);
  if (!process.env.COD_UPDATES)
    console.log(
      "Registratie hersteld zonder ZIM te vervangen. Herdownload SHA-256 OK",
      edition.Digest,
    );
} finally {
  await browser.close();
}
