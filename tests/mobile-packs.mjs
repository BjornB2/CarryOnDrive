import { chromium } from "playwright-core";
import jsQR from "jsqr";
import { strict as assert } from "node:assert";
import { spawn } from "node:child_process";
import { createHash } from "node:crypto";
import {
  mkdtempSync,
  writeFileSync,
  readFileSync,
  existsSync,
  unlinkSync,
} from "node:fs";
import { resolve } from "node:path";
import { setTimeout as delay } from "node:timers/promises";
const tmp = mkdtempSync(resolve("out/mobile-"));
writeFileSync(tmp + "/open", '#!/bin/sh\numask 077\necho "$1" > "$0.url"\n', {
  mode: 0o700,
});
const browser = await chromium.launch({ channel: "chrome" });
const proc = spawn(process.argv[2] + "/Launchers/CarryOnDrive", [], {
  env: { ...process.env, PATH: tmp },
});
try {
  for (let i = 0; i < 300 && !existsSync(tmp + "/open.url"); i++)
    await delay(60);
  const target = readFileSync(tmp + "/open.url", "utf8").trim();
  unlinkSync(tmp + "/open.url");
  const page = await browser.newPage({
    locale: "nl-NL",
    viewport: { width: 390, height: 820 },
  });
  await page.route("**/*", (r) =>
    new URL(r.request().url()).hostname === "127.0.0.1"
      ? r.continue()
      : r.abort(),
  );
  await page.goto(target);
  await page.getByRole("button", { name: "Bibliotheek", exact: true }).click();
  await page.locator(".radio-link").click();
  for (const i of [0, 1]) {
    const row = page.locator('[data-pack="' + i + '"]');
    await row.locator(".client-open").waitFor({ timeout: 90000 });
    await row.locator("summary").click();
    await row.locator(".mobile-apps").scrollIntoViewIfNeeded();
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    await page.screenshot({ path: tmp + "/pack" + i + ".png" });
    for (const img of await row.locator(".mobile-apps img").all()) {
      const { data, w, url } = await img.evaluate(async (el) => {
        await el.decode();
        const c = document.createElement("canvas");
        const w = (c.width = c.height = el.width);
        const ctx = c.getContext("2d");
        ctx.imageSmoothingEnabled = false;
        ctx.drawImage(el, 0, 0, w, w);
        return {
          data: Array.from(ctx.getImageData(0, 0, w, w).data),
          w,
          url: el.parentElement.href,
        };
      });
      assert.equal(jsQR(new Uint8ClampedArray(data), w, w)?.data, url);
      console.log("QR", url);
    }
    const download = page.waitForEvent("download", { timeout: 90000 });
    await row.locator(".mobile-apps button").click();
    const f = await download;
    const hash = createHash("sha256")
      .update(readFileSync(await f.path()))
      .digest("hex");
    assert.equal(
      hash,
      [
        "0ede6cdc7158c8ef38d901f74f1fed8f92427b054f1886ca7ce229f5c58f75bd",
        "d4e18811c72f170192e4d6a4323a41d821966d7a91d375b5c7663411fb0e8305",
      ][i],
    );
    console.log(f.suggestedFilename(), "OK");
  }
  await page.getByRole("button", { name: "Afsluiten", exact: true }).click();
} finally {
  await browser.close();
  if (proc.exitCode === null) proc.kill();
}
