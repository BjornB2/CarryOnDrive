import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const browser = await chromium.launch({
  channel: "chrome",
  args: ["--enable-unsafe-swiftshader"],
});
try {
  const p = await browser.newPage();
  const errors = [];
  p.on("pageerror", (e) => errors.push(e.message));
  p.on("response", (r) => {
    if (r.url().endsWith("/api/journeys") && r.status() >= 400)
      errors.push("journey storage unavailable");
    if (r.status() >= 400) console.log(r.status(), new URL(r.url()).pathname);
  });
  p.setDefaultTimeout(13000);
  await p.route("**/*", (r) =>
    new URL(r.request().url()).hostname === "127.0.0.1"
      ? r.continue()
      : r.abort(),
  );
  try {
    await p.goto(process.env.COD_TEST_URL);
    await p
      .getByRole("button", { name: /^(Kaarten|Maps)$/ })
      .first()
      .click();
    const modes = p.locator(".atlas-modes button");
    await modes.first().waitFor();
    assert.equal(await p.locator(".layer-choice input").count(), 6);
    await modes.nth(1).click();
    assert.equal(await p.locator(".layer-choice input").count(), 6);
    await modes.last().click();
    await p.waitForFunction(
      () =>
        document.querySelectorAll(".layer-choice input:enabled").length === 12,
    );
    const search = p.locator(".atlas-tools input");
    await modes.nth(1).click();
    await search.fill("wv ijmond");
    const port = p
      .locator(".atlas-results button")
      .filter({ hasText: "Haven WV IJmond Velsen-Zuid" });
    await port.first().click();
    await p.locator(".atlas-map[data-ready=true]").waitFor();
    const ports = p.locator(".layer-choice input").last();
    await ports.uncheck();
    await search.fill("wv ijmond");
    assert.equal(await port.count(), 0);
    await ports.check();
    await port.first().waitFor();
    await modes.last().click();
    for (const name of ["Nijveensterbrug", "Oosterdijkshornerverlaat"]) {
      await search.fill(name);
      await p
        .locator(".atlas-results button")
        .filter({ hasText: name })
        .first()
        .waitFor();
    }
    await search.fill("H 26");
    await p
      .locator(".atlas-results button")
      .filter({ hasText: /^H 26 ·/ })
      .first()
      .click();
    await p.locator(".atlas-map[data-ready=true]").waitFor();
    const land = p.locator(".layer-choice input").first();
    await land.uncheck();
    await land.check();
    const box = p.locator(".layer-choice input").nth(6);
    await box.uncheck();
    const el = p.locator(".atlas-map");
    const zoom = await el.getAttribute("data-zoom");
    await modes.first().click();
    assert.equal(await p.locator(".layer-choice input").count(), 6);
    await modes.last().click();
    assert.equal(await box.isChecked(), false);
    assert.equal(await el.getAttribute("data-zoom"), zoom);
    await search.fill("H 26");
    assert.equal(
      await p
        .locator(".atlas-results button")
        .filter({ hasText: /^H 26 ·/ })
        .count(),
      0,
    );
    await box.check();
    await p
      .locator(".atlas-results button")
      .filter({ hasText: /^H 26 ·/ })
      .first()
      .waitFor();
    await search.fill("");
    for (const width of [1280, 768, 390, 320]) {
      await p.setViewportSize({ width, height: 900 });
      for (const i of [0, 1, 2]) {
        await modes.nth(i).click();
        assert(
          await p.locator(".layer-line").evaluateAll((lines) =>
            lines.every((line) => {
              const head = line.querySelector("b").getBoundingClientRect();
              const first = line.querySelector("input").getBoundingClientRect();
              if (
                innerWidth === 1280 &&
                Math.abs(
                  head.y + head.height / 2 - first.y - first.height / 2,
                ) > 1
              )
                return false;
              return [...line.querySelectorAll("label")].every((label) => {
                const badge = label.querySelector("small");
                if (!badge) return true;
                const range = document.createRange();
                range.selectNodeContents(badge.previousSibling);
                return (
                  badge.getBoundingClientRect().left -
                    range.getBoundingClientRect().right <=
                    12 && label.scrollWidth <= label.clientWidth + 1
                );
              });
            }),
          ),
          "alignment " + width + " mode " + i,
        );
      }
      if (width === 1280 || width === 390)
        await p
          .locator(".atlas-layers")
          .screenshot({ path: "../../out/m6/controls" + width + ".png" });
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
    }
    if (process.env.COD_M6_NAV === "1") {
      await p.setViewportSize({ width: 1280, height: 900 });
      await (await import("./journeys.mjs")).journeys(p);
    }
    if (process.env.COD_M6_COUNTRIES === "1") {
      await p.setViewportSize({ width: 1280, height: 900 });
      await (await import("./journeys.mjs")).countries(p);
    }
    if (process.env.COD_CHECK_PICKER === "1") {
      await p.setViewportSize({ width: 1280, height: 960 });
      const button = (name) => p.getByRole("button", { name, exact: true });
      await button("Content beheren").click();
      await button("Losse content").click();
      await p.locator(".lib-side").filter({ hasText: "Kaarten" }).click();
      await button("Waterlagen").click();
      const picker = p.locator(".map-picker");
      await picker.getByRole("heading", { name: "Nederland" }).waitFor();
      assert.equal(await picker.locator(".water-row").count(), 6);
      await picker.getByRole("button", { name: /Downloaden/ }).waitFor();
      for (const width of [1280, 390]) {
        await p.setViewportSize({ width, height: 960 });
        assert(
          await picker.evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
        );
        await picker.screenshot({
          path: "../../out/m6/picker-" + width + ".png",
        });
      }
    }
    assert.deepEqual(errors, []);
  } catch (e) {
    console.log((await p.locator("body").innerText()).slice(0, 1600), errors);
    throw e;
  }
} finally {
  await browser.close();
}
