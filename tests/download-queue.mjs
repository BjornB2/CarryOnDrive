import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import fs from "node:fs/promises";
const browser = await chromium.launch({ channel: "chrome" });
const page = await browser.newPage({
  locale: "nl-NL",
  viewport: { width: 1440, height: 1000 },
});
page.setDefaultTimeout(12000);
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
const items = Array.from({ length: 200 }, (_, i) => ({
  ID: "document:queue-" + i,
  Name: "queue-" + i,
  Title: `Fixture download ${i + 1} · ${"Lange bestandsnaam ".repeat(i === 4 ? 15 : 2)}`,
  Size: 100000000,
  Category: "software",
  Purpose: "ai-file",
  SoftwareSeries: "queue-" + i,
  Format: "ZIP",
  Language: "en",
  Date: "v1",
  File: "Software/fixture-" + i + ".zip",
  SourceURL:
    "https://github.com/example/fixture/releases/download/v1/fixture.zip",
  Publisher: "Fixture",
  License: "MIT",
}));
let queue = [...items];
let writable = true;
let connectionState = "online";
let failures = [];
let job = {
  ID: items[0].ID,
  Status: "downloading",
  Size: 100000000,
  Received: 25000000,
  Checked: 0,
  Speed: 1000000,
  ETA: 75,
  NextID: items[1].ID,
  NextReceived: 10000000,
};
let original;
const actions = [];
await page.route("**/api/connection*", (r) =>
  r.fulfill({ json: { State: connectionState, Unavailable: [] } }),
);
await page.route("**/api/wiki/*", async (r) => {
  const action = new URL(r.request().url()).pathname.split("/").pop();
  if (
    ![
      "state",
      "progress",
      "activity",
      "pause",
      "download",
      "up",
      "down",
      "cancel",
    ].includes(action)
  )
    return r.continue();
  if (!original) {
    const response = await r.fetch({
      url: new URL("/api/wiki/state", r.request().url()).href,
    });
    original = await response.json();
  }
  const state = () => ({
    ...original,
    Books: items,
    Queue: queue,
    Pending: [{ ...items[0], Received: job.Received }],
    Job: job,
    Failures: failures,
    Writable: writable,
  });
  if (action === "state") return r.fulfill({ json: state() });
  if (action === "progress") return r.fulfill({ json: job });
  if (action === "activity")
    return r.fulfill({
      json: {
        ...original,
        Audit: { Running: false },
        External: { Running: false },
      },
    });
  const data = r.request().postData() ? r.request().postDataJSON() : {};
  actions.push({ action, id: data.ID });
  if (action === "pause") job = { ...job, Status: "paused" };
  if (action === "download") job = { ...job, Status: "downloading" };
  if (action === "up" || action === "down") {
    const i = queue.findIndex((b) => b.ID === data.ID),
      j = i + (action === "up" ? -1 : 1);
    [queue[i], queue[j]] = [queue[j], queue[i]];
  }
  if (action === "cancel") queue = queue.filter((b) => b.ID !== data.ID);
  return r.fulfill({ json: true });
});
try {
  await page.goto(process.argv[2]);
  await page
    .getByRole("button", { name: "Content beheren", exact: true })
    .click();
  const loose = page.getByRole("button", {
    name: "Losse content",
    exact: true,
  });
  if (await loose.count()) await loose.click();
  const details = page.locator(".wk-download-queue");
  await details.waitFor();
  assert.equal(
    await details.getAttribute("open"),
    null,
    "queue must be collapsed initially",
  );
  assert.match(await details.locator("summary").innerText(), /199/);
  assert.match(
    await details.locator("summary").innerText(),
    /19,89 GB/,
    "prefetched bytes not deducted from remaining queue",
  );
  assert.equal(
    await page.locator(".wk-queue-row").count(),
    0,
    "collapsed queue rendered hundreds of rows",
  );
  assert(
    await page
      .getByRole("button", { name: "Pauzeren", exact: true })
      .isVisible(),
    "active download controls hidden by collapsed backlog",
  );
  await page.getByRole("button", { name: "Pauzeren", exact: true }).click();
  await page.getByRole("button", { name: "Hervatten", exact: true }).waitFor();
  await page.getByRole("button", { name: "Hervatten", exact: true }).click();
  await page.getByRole("button", { name: "Pauzeren", exact: true }).waitFor();
  await details.locator("summary").focus();
  await page.keyboard.press("Enter");
  await page.waitForFunction(
    () => document.querySelectorAll(".wk-queue-row").length === 199,
  );
  const moving = queue[3];
  await page
    .getByRole("button", { name: "Omhoog · " + moving.Title, exact: true })
    .click();
  assert(
    await details.evaluate((el) => el.open),
    "queue collapsed after reordering",
  );
  assert.equal(actions.at(-1).action, "up");
  assert.equal(actions.at(-1).id, moving.ID);
  const cancel = page.getByRole("button", {
    name: "Download annuleren · " + queue[5].Title,
    exact: true,
  });
  await cancel.click();
  const dialog = page.getByRole("dialog", {
    name: "Download definitief annuleren?",
    exact: true,
  });
  await dialog.waitFor();
  await dialog.getByRole("button", { name: "Terug", exact: true }).click();
  assert.equal(queue.length, 200, "dismissing cancellation removed an item");
  const output =
    process.env.COD_AI_REVIEW || "/private/tmp/cod-download-queue-review";
  await fs.mkdir(output, { recursive: true });
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 1000 });
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
      "horizontal overflow " + width,
    );
    const region = page.getByRole("region", {
      name: "Wachtende downloads",
      exact: true,
    });
    assert(
      await region.evaluate(
        (el) => el.scrollHeight > el.clientHeight && el.clientHeight <= 600,
      ),
      "long queue is not bounded",
    );
    await details.locator("summary").click();
    await page.waitForFunction(
      () => document.querySelectorAll(".wk-queue-row").length === 0,
    );
    assert(
      (await details.boundingBox()).height < 220,
      "collapsed queue too tall",
    );
    await details.scrollIntoViewIfNeeded();
    await page.screenshot({
      path: output + "/download-queue-collapsed-" + width + ".png",
    });
    await details.locator("summary").click();
    await page.waitForFunction(
      () => document.querySelectorAll(".wk-queue-row").length === 199,
    );
    await page.screenshot({
      path: output + "/download-queue-open-" + width + ".png",
    });
  }
  async function reopen() {
    await page.reload();
    await page
      .getByRole("button", { name: "Content beheren", exact: true })
      .click();
    const loose = page.getByRole("button", {
      name: "Losse content",
      exact: true,
    });
    if (await loose.count()) await loose.click();
  }
  writable = false;
  await reopen();
  await page.locator(".wk-download-queue").waitFor();
  assert.equal(
    await page.locator(".wk-download-queue").getAttribute("open"),
    null,
    "new session should start collapsed",
  );
  assert(
    await page
      .getByRole("button", { name: "Pauzeren", exact: true })
      .isDisabled(),
    "read-only session offers pause mutation",
  );
  await page.locator(".wk-download-queue summary").click();
  await page.waitForFunction(
    () => document.querySelectorAll(".wk-queue-row").length === 199,
  );
  for (const button of await page.locator(".wk-queue-row button").all())
    assert(await button.isDisabled(), "read-only queue mutation enabled");
  writable = true;
  connectionState = "manual";
  job = { ...job, Status: "paused" };
  await reopen();
  assert(
    await page
      .getByRole("button", { name: "Hervatten", exact: true })
      .isDisabled(),
    "offline resume was offered",
  );
  connectionState = "online";
  job = { ...job, Status: "error", Error: "Fixture: download gestopt" };
  failures = [{ Book: items[0], Error: "Fixture: download gestopt" }];
  await reopen();
  await page.getByText("Fixture: download gestopt", { exact: true }).waitFor();
  assert.equal(
    await page.locator(".wk-download-queue").getAttribute("open"),
    null,
    "error state expanded long backlog",
  );
  await page.locator(".wk-download-queue summary").click();
  await page.waitForFunction(
    () => document.querySelectorAll(".wk-queue-row").length === 199,
  );
  const remove = queue.at(-1);
  await page
    .getByRole("button", {
      name: "Download annuleren · " + remove.Title,
      exact: true,
    })
    .click();
  await page
    .getByRole("dialog", {
      name: "Download definitief annuleren?",
      exact: true,
    })
    .getByRole("button", { name: "Definitief annuleren", exact: true })
    .click();
  await page.waitForFunction(() =>
    document
      .querySelector(".wk-download-queue summary")
      ?.textContent.includes("198"),
  );
  assert.equal(queue.length, 199);
  assert.equal(actions.at(-1).action, "cancel");
  assert.equal(actions.at(-1).id, remove.ID);
  failures = [];
  queue = [];
  job = { ID: "", Status: "idle" };
  await reopen();
  assert.equal(
    await page.locator(".wk-download-queue").count(),
    0,
    "empty queue retained empty drawer",
  );
  assert.deepEqual(errors, []);
  console.log(
    "PASS 200-item queue: collapsed/lazy by default, count, pause/resume, keyboard expansion, reorder, safe cancellation, bounded scrolling and 1440/390/320px. Synthetic downloads only.",
  );
} finally {
  await browser.close();
}
