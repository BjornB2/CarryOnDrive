import assert from "node:assert/strict";
import { chromium } from "playwright-core";
const browser = await chromium.launch({
  channel: "chrome",
  args: ["--enable-unsafe-swiftshader"],
});
try {
  for (const missing of [process.env.COD_M6_MISSING === "1"]) {
    const p = await browser.newPage({
      viewport: { width: 1200, height: 840 },
      serviceWorkers: "block",
    });
    p.setDefaultTimeout(30000);
    const external = [],
      errors = [];
    p.on("pageerror", (e) => errors.push(e.message));
    await p.route("**/*", (route) => {
      const req = route.request();
      if (new URL(req.url()).hostname !== "127.0.0.1") {
        external.push(new URL(req.url()).hostname);
        return route.abort();
      }
      if (
        missing &&
        req.url().endsWith("/api/map-range") &&
        req.postData()?.includes("water-hrbbsn")
      )
        return route.fulfill({ status: 404 });
      return route.continue();
    });
    await p.goto(process.env.COD_TEST_URL);
    await p
      .getByRole("button", { name: /^Kaarten$/ })
      .first()
      .click();
    await p.locator(".atlas-modes button").last().click();
    await p.locator(".atlas-map[data-ready=true]").waitFor();
    await p.locator(".layer-credit summary").click();
    assert(
      (await p.locator(".layer-credit details").innerText()).includes(
        "2026-08-27",
      ),
    );
    await p.locator(".layer-credit summary").click();
    if (missing)
      await p
        .getByText(/Laden mislukt.*Havens/)
        .first()
        .waitFor();
    else {
      await p.locator(".journeys details summary").click();
      await p
        .locator(".journeys button")
        .filter({ hasText: /Gewijzigd/ })
        .first()
        .waitFor();
      await p.locator(".journeys details summary").click();
    }
    await p.locator(".atlas-tools input").fill("Nijveensterbrug");
    await p
      .locator(".atlas-results button")
      .filter({ hasText: "Nijveensterbrug" })
      .first()
      .click();
    await p.locator(".atlas-map[data-ready=true]").waitFor();
    if (!missing) {
      await p
        .locator(".atlas-map")
        .screenshot({ path: "../../out/m6/t07-map.png" });
      await p
        .locator(".journeys")
        .screenshot({ path: "../../out/m6/t07-tools.png" });
    }
    assert.deepEqual(errors, []);
    assert.deepEqual(external, []);
    console.log(
      "New profile, no external browser requests, missing harbour layer:",
      missing,
      "OK",
    );
    await p.close();
  }
} finally {
  await browser.close();
}
