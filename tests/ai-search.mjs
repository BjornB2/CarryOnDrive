import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const browser = await chromium.launch({ channel: "chrome" }),
  page = await browser.newPage({
    locale: "nl-NL",
    viewport: { width: 1440, height: 1000 },
  });
page.setDefaultTimeout(12000);
const errors = [],
  requests = [];
page.on("pageerror", (e) => errors.push(e.message));
const row = (id, status = "complete") => ({
  ID: id,
  Source: "huggingface",
  Name: id,
  Author: "Fixture",
  Type: "llm",
  License: "MIT",
  Languages: ["en"],
  Downloads: 1000,
  Likes: 10,
  VariantsChecked: true,
  Variants: [
    {
      ID: id,
      PackageID: "fixture:" + id,
      Title: "Q4_K_M",
      Format: "GGUF",
      Quantization: "Q4_K_M",
      Parameters: "4B",
      Status: status,
      Engines: ["llama.cpp"],
      Files: [],
      Size: 100,
      Revision: "v1",
    },
  ],
});
let releaseSecond, releaseSlow;
await page.route("**/api/connection*", (r) =>
  r.fulfill({ json: { State: "online", Unavailable: [] } }),
);
await page.route("**/api/ai-library", async (r) => {
  const q = r.request().postDataJSON();
  requests.push(q);
  if (q.Action !== "search") return r.fulfill({ json: { Entries: [] } });
  let Entries = [],
    Next = "";
  if (q.Source === "engines")
    return r.fulfill({ json: { Entries: [], Next: "" } });
  if (!q.Search) {
    if (!q.Cursor) {
      Entries = [
        row("initial-0"),
        row("initial-1"),
        ...Array.from({ length: 28 }, (_, i) =>
          row("uncertain-" + i, "uncertain"),
        ),
      ];
      Next = "page2";
    } else if (q.Cursor === "page2") {
      await new Promise((resolve) => (releaseSecond = resolve));
      Entries = Array.from({ length: 10 }, (_, i) => row("second-" + i));
      Next = "page3";
    } else if (q.Cursor === "page3") {
      Entries = Array.from({ length: 12 }, (_, i) => row("third-" + i));
      Next = "page4";
    } else {
      Entries = [row("fourth")];
    }
  } else if (q.Search === "traag") {
    await new Promise((resolve) => (releaseSlow = resolve));
    Entries = [row("stale-result")];
  } else if (q.Search === "pages") {
    Entries = q.Cursor
      ? [row("another-page")]
      : Array.from({ length: 24 }, (_, i) => row("pages-" + i));
    Next = q.Cursor ? "" : "committed-next";
  } else if (q.Search === "none") {
  } else if (q.Search === "fail") {
    return r.fulfill({ status: 503, body: "Fixture bron niet bereikbaar" });
  } else {
    Entries = [row("remote-only/" + q.Search)];
  }
  try {
    return await r.fulfill({
      json: { Entries, Next, At: "2027-01-01T10:00:00Z" },
    });
  } catch (e) {
    if (!q.Search || q.Search !== "traag") throw e;
  }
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
  await page.locator(".lib-side").filter({ hasText: /^AI$/ }).click();
  await page
    .locator(".ai-purpose-tabs")
    .getByRole("button", { name: "Losse modellen", exact: true })
    .click();
  await page
    .locator(".ai-library-row")
    .filter({ hasText: "initial-0" })
    .waitFor();
  assert.equal(
    await page.getByLabel("Sorteren", { exact: true }).inputValue(),
    "downloads",
  );
  assert(
    await page
      .getByRole("button", { name: "Zoeken / verversen", exact: true })
      .isEnabled(),
    "search blocked while scanning more source pages",
  );
  while (!releaseSecond)
    await new Promise((resolve) => setTimeout(resolve, 10));
  assert.equal(
    await page.locator(".ai-library-row").count(),
    2,
    "unverified variants leaked or first results were blocked",
  );
  releaseSecond();
  await page.waitForFunction(
    () => document.querySelectorAll(".ai-library-row").length === 24,
  );
  assert.equal(
    requests.filter((q) => q.Source === "huggingface" && !q.Search).length,
    3,
    "sparse pages required manual clicks or unbounded eager fetch",
  );
  const field = page.getByPlaceholder("Naam of ontwikkelaar", { exact: true });
  await field.fill("Zephyr");
  await field.press("Enter");
  await page
    .locator(".ai-library-row")
    .filter({ hasText: "remote-only/Zephyr" })
    .waitFor();
  assert.equal(
    await page.locator(".ai-library-row").count(),
    1,
    "old list survived a new global query",
  );
  assert(
    requests.some(
      (q) => q.Search === "Zephyr" && q.Cursor === "" && q.Sort === "downloads",
    ),
  );
  await page.locator(".ai-library-summary").first().click();
  await page.locator(".ai-library-variant input").first().check();
  await field.fill("traag");
  await field.press("Enter");
  while (!releaseSlow) await new Promise((resolve) => setTimeout(resolve, 10));
  assert(
    await page
      .getByRole("button", { name: "Zoeken / verversen", exact: true })
      .isEnabled(),
  );
  await field.fill("Beta");
  await field.press("Enter");
  await page
    .locator(".ai-library-row")
    .filter({ hasText: "remote-only/Beta" })
    .waitFor();
  releaseSlow();
  await page.waitForTimeout(100);
  assert.equal(
    await page
      .locator(".ai-library-row")
      .filter({ hasText: "stale-result" })
      .count(),
    0,
    "slow old query overwrote new search",
  );
  assert.match(
    await page.locator(".ai-library-selection").innerText(),
    /1 gekozen/,
  );
  const trendingResponse = page.waitForResponse((r) => {
    try {
      return r.request().postDataJSON()?.Sort === "trending";
    } catch {
      return false;
    }
  });
  await page.getByLabel("Sorteren", { exact: true }).selectOption("trending");
  const sorted = await trendingResponse;
  assert.equal(sorted.request().postDataJSON().Search, "Beta");
  await field.fill("pages");
  await field.press("Enter");
  await page.waitForFunction(
    () => document.querySelectorAll(".ai-library-row").length === 24,
  );
  await field.fill("unsubmitted");
  await page
    .getByRole("button", { name: "Meer resultaten", exact: true })
    .click();
  await page
    .locator(".ai-library-row")
    .filter({ hasText: "another-page" })
    .waitFor();
  assert.equal(
    requests.at(-1).Search,
    "pages",
    "pagination accidentally submitted new uncommitted text",
  );
  assert.equal(requests.at(-1).Cursor, "committed-next");
  await field.fill("none");
  await field.press("Enter");
  await page
    .getByText(
      "Geen resultaten. Pas de filters aan of haal de catalogus online op.",
      { exact: true },
    )
    .waitFor();
  await field.fill("fail");
  await field.press("Enter");
  await page
    .getByRole("alert")
    .filter({ hasText: "Fixture bron niet bereikbaar" })
    .waitFor();
  assert.match(
    await page.locator(".ai-library-selection").innerText(),
    /1 gekozen/,
  );
  assert.deepEqual(errors, []);
  console.log(
    "PASS AI search: downloads default, progressive 24 matching models from sparse pages, full-source keyword query, stale-search cancellation, live search controls, explicit trending, committed pagination and selection preservation.",
  );
} finally {
  releaseSecond?.();
  releaseSlow?.();
  await browser.close();
}
