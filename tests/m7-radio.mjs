import { chromium } from "playwright-core";
import assert from "node:assert/strict";
for (const path of [process.env.COD_CHROME, process.env.COD_BRAVE]) {
  const browser = await chromium.launch({
    executablePath: path,
    args: [
      "--disable-background-networking",
      "--disable-component-update",
      "--disable-sync",
      "--no-first-run",
    ],
  });
  try {
    for (const [i, url] of process.argv.slice(2).entries()) {
      const p = await browser.newPage({ serviceWorkers: "block" });
      p.setDefaultTimeout(9000);
      await p.route("**/*", (r) =>
        new URL(r.request().url()).hostname === "127.0.0.1"
          ? r.continue()
          : r.abort(),
      );
      await p.goto(url);
      if (i === 3)
        await p
          .locator("flutter-view")
          .first()
          .waitFor({ state: "attached", timeout: 30000 });
      else
        await p.waitForFunction(
          () => document.body.innerText.trim().length > 20,
        );
      console.log(
        browser.version(),
        i,
        await p.evaluate(() => [
          document.title,
          !!navigator.serial,
          !!navigator.usb,
          !!navigator.bluetooth,
        ]),
      );
      if (i === 2) {
        p.on("dialog", (d) => d.accept());
        for (const id of [
          "wadamesh-tdeck-merged",
          "wadamesh-tdeck",
          "wadamesh-tdisplay-p4-merged",
        ]) {
          const name = id + ".bin";
          await p
            .getByText("Heltec v3", { exact: false })
            .first()
            .waitFor({ state: "attached" });
          await p
            .locator('input[type=file][accept*=".bin"]')
            .first()
            .setInputFiles(process.env.COD_WADA + "/" + id + "/" + name);
          await p
            .getByText(name, { exact: false })
            .first()
            .waitFor({ state: "attached" });
          console.log("loaded", name);
          await p.reload();
        }
      }
      await p.close();
    }
  } finally {
    await browser.close();
  }
}
