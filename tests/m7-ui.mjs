import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const browser = await chromium.launch({ channel: "chrome" });
const p = await browser.newPage();
const errors = [];
p.on("pageerror", (e) => errors.push(e.message));
p.setDefaultTimeout(5000);
const btn = (name) => p.getByRole("button", { name, exact: true });
const side = (name) => p.locator(".lib-side").filter({ hasText: name });
try {
  await p.route("**/api/packs?*", (r) =>
    r.fulfill({
      json: [0, 1].map((i) => ({
        Ready: true,
        Store: "123",
        APKURL: "https://example.invalid/test.apk",
        APKSize: 1,
        AndroidVersion: "1",
        ClientVersion: "1",
        Firmware: "test",
        Present: true,
        Total: 1100,
        URL: "/fake-" + i,
        ClientURL: "/fake-client-" + i,
      })),
    }),
  );
  await p.route("**/fake-*", (r) => r.fulfill({ body: "device" }));
  await p.goto(process.argv[2]);
  if (process.env.COD_M7_EN === "1") {
    await btn("Manage content").click();
    await p
      .getByRole("heading", { name: "Manage content", exact: true })
      .waitFor();
    await btn("Theme packs").click();
    await btn("Individual items").click();
    await p.getByLabel("Installed only").waitFor();
    assert.deepEqual(errors, []);
    await browser.close();
    process.exit(0);
  }
  await p.route("**/api/wiki/state", async (r) => {
    const response = await r.fetch();
    const state = await response.json();
    const guide = state.Books.find((b) => b.Name === "nl-denk-vooruit");
    assert(guide);
    await r.fulfill({
      response,
      json: { ...state, Installed: [...state.Installed, guide] },
    });
  });
  await btn("Content beheren").click();
  await btn("Themapakketten").click();
  const starter = p.getByLabel("Starter", { exact: true });
  const compact = p
    .locator(".profile-choice")
    .filter({ has: starter })
    .getByRole("button", { name: /Compact/ });
  await starter.uncheck();
  await compact.click();
  await starter.uncheck();
  await p.locator(".profile-result .wk-remove").first().click();
  await btn("Annuleren").click();
  await compact.click();
  assert.equal(await p.locator(".profile-result").count(), 0);
  await compact.click();
  await p.locator(".profile-result .wk-remove").first().waitFor();
  await p.unroute("**/api/wiki/state");
  await btn("Losse content").click();
  assert.equal(await btn("Op deze schijf").count(), 0);
  const installed = p.getByLabel("Alleen geïnstalleerd");
  await installed.check();
  for (const name of ["Software", "Kaarten", "Documenten", "LoRa"]) {
    await side(name).click();
    assert(await installed.isChecked());
    assert.equal(await p.locator(".catalog-list").count(), 0);
  }
  await p.locator("[data-installed=wadamesh-tdeck] .library-link").click();
  await p.locator("section.wada .radio-row:focus").waitFor();
  assert.equal(
    await p.locator("section.wada option:checked").innerText(),
    "LilyGo T-Deck",
  );
  await btn("Content beheren").click();
  await btn("Losse content").click();
  await side("LoRa").click();
  await p.locator("section.wada .radio-title .library-link").click();
  await p.locator("#library-wada:focus").waitFor();
  await p.locator("section.wada select").waitFor();
  await btn("Content beheren").click();
  await btn("Losse content").click();
  await side("LoRa").click();
  await p.locator(".pack-open").first().waitFor();
  const first = p.context().waitForEvent("page");
  await p.locator(".pack-open").first().click();
  const win = await first;
  const warning = p.waitForEvent("dialog");
  const click = p.locator(".client-open").last().click();
  const msg = await warning;
  assert.match(msg.message(), /andere radiovenster/);
  await msg.accept();
  await click;
  await win.close();
  await p.locator("details.wada summary").click();
  assert.match(
    await p.locator("details.wada summary").innerText(),
    /Command-line tools/,
  );
  const cli = p.locator("details.wada select");
  assert.equal(await cli.locator("option").count(), 7);
  await cli.selectOption({ label: "macOS · arm64" });
  await p
    .locator("details.wada")
    .getByText(/README.txt/)
    .waitFor();
  await p.locator("details.wada summary").click();
  const boards = p.locator("section.wada select");
  if (
    await p
      .locator("section.wada .radio-title")
      .getByText("In bibliotheek", { exact: true })
      .count()
  ) {
    assert.equal(await boards.count(), 0);
  } else {
    await boards.waitFor();
    assert.equal(await boards.locator("option").count(), 29);
    if (process.env.COD_M7_UI?.endsWith("m7-1676855770")) {
      await p.route("**/api/wiki/batch", (r) => r.fulfill({ json: {} }), {
        times: 1,
      });
      const request = p.waitForRequest("**/api/wiki/batch");
      await p.locator("section.wada").getByText("Pakket downloaden").click();
      const ids = (await request).postDataJSON();
      assert.equal(ids.length, 53);
      assert.equal(new Set(ids).size, 53);
      assert(
        ids.every(
          (id) =>
            id.startsWith("document:wadamesh-") &&
            !/:(wadamesh-tdeck(-merged)?|wadamesh-tdisplay-p4-merged)$/.test(
              id,
            ),
        ),
      );
    }
    await boards.selectOption({ label: "LilyGo T-Deck" });
    await p
      .locator("section.wada")
      .getByText("Kopie opslaan")
      .first()
      .waitFor();
    for (const width of [1280, 390]) {
      await p.setViewportSize({ width, height: 880 });
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
      const mesh = await p.locator('[data-pack="1"]').boundingBox();
      const wada = await p.locator("section.wada").boundingBox();
      const tools = await p.locator("details.wada").boundingBox();
      assert(
        wada.y >= mesh.y + mesh.height - 1 &&
          tools.y >= wada.y + wada.height - 1,
      );
      assert(
        Math.abs(wada.x - mesh.x) < 2 && Math.abs(wada.width - mesh.width) < 2,
      );
      await p
        .locator("section.wada")
        .screenshot({ path: "../../out/m7/wada-" + width + ".png" });
    }
    if (
      process.env.COD_M7_UI?.startsWith("/Volumes/TEST/CarryOnDrive-m7-remove-")
    ) {
      const remove = p.locator("section.wada .wk-remove");
      const count = await remove.count();
      assert(count > 0);
      await remove.first().click();
      await btn("Annuleren").click();
      assert.equal(await remove.count(), count);
      await remove.first().click();
      await btn("Definitief verwijderen").click();
      await remove.nth(count - 1).waitFor({ state: "detached" });
      assert.equal(await remove.count(), count - 1);
      assert.equal(
        await boards.locator("option:checked").innerText(),
        "LilyGo T-Deck",
      );
    }
  }
  await p.setViewportSize({ width: 1280, height: 910 });
  await p.getByText("Browser voor de flashers").click();
  await btn("Brave en Chrome bekijken").click();
  await p
    .getByText(/Brave · macOS/)
    .first()
    .waitFor();
  await p.getByLabel("Soort software").selectOption("print");
  await p
    .locator("label")
    .filter({ hasText: "Bambu Studio · macOS" })
    .first()
    .click();
  const pair = p.locator(".usb-pair input");
  const space = p.locator(".choice-space");
  const old = await space.innerText();
  await pair.check();
  assert.notEqual(await space.innerText(), old);
  console.log(old, await space.innerText());
  await p.locator(".wk-review").screenshot({ path: "../../out/m7/print.png" });
  await p.getByLabel("Soort software").selectOption("cad");
  await p
    .locator("label")
    .filter({ hasText: "SolidCraft · macOS Apple Silicon" })
    .first()
    .click();
  const choices = await p.locator(".usb-pair select").innerText();
  assert.match(choices, /Bambu Studio/);
  assert.match(choices, /OrcaSlicer/);
  assert(!choices.includes("Intel"));
  assert.deepEqual(errors, []);
} catch (e) {
  console.log((await p.locator("body").innerText()).slice(0, 800), errors);
  throw e;
} finally {
  await browser.close();
}
