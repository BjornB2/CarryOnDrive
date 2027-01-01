import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import fs from "node:fs/promises";
const browser = await chromium.launch({ channel: "chrome" }),
  p = await browser.newPage({
    locale: "nl-NL",
    viewport: { width: 1440, height: 1000 },
  });
p.setDefaultTimeout(12000);
const errors = [];
p.on("pageerror", (e) => errors.push(e.message));
const variant = (id, platform) => ({
  ID: id,
  Title: "Fixture · CPU",
  Platform: platform,
  Compute: "CPU",
  Format: "GGUF",
  Quantization: "Q4_K_M",
  Parameters: "4B",
  Status: "complete",
  Warning: "",
  Integrity: "source-sha256",
  Revision: "v1.0",
  Engines: ["llama.cpp"],
  Files: [{ Name: "fixture.gguf", Size: 100 }],
  Size: 100,
  PackageID: "fixture-" + id,
  Present: false,
});
const entry = (name, vars) => ({
  ID: name,
  Source: "engines",
  Name: name,
  Author: "Test fixture",
  Type: "llm",
  License: "MIT",
  Variants: vars,
  Card: "Synthetic test instructions.",
  Languages: ["nl"],
  Downloads: 100,
  Likes: 1,
});
const engine = entry("Fixture engine", [
  variant("x64", "Windows x64"),
  variant("arm64", "Windows ARM64"),
  { ...variant("uncertain", "Linux x64"), Status: "uncertain" },
  { ...variant("incomplete", "Linux ARM64"), Status: "incomplete" },
]);
const model = {
  ...entry("Fixture model", [variant("model", "")]),
  Source: "huggingface",
};
const voice = {
  ...model,
  ID: "fixture-voice",
  Name: "Fixture voice",
  Source: "piper",
  Variants: null,
};
const empty = {
  ...model,
  ID: "unsupported-fixture",
  Name: "Unsupported fixture",
  Variants: null,
};
let emptyInspections = 0;
let queuedIDs = [];
let enqueued = false;
let rejectEnqueue = true;
await p.route("**/api/connection*", (r) =>
  r.fulfill({ json: { State: "online", Unavailable: [] } }),
);
await p.route("**/api/wiki/state", async (r) => {
  if (!enqueued) return r.continue();
  const response = await r.fetch();
  const state = await response.json();
  const Queue = queuedIDs.map((ID, i) => ({
    ID,
    Name: ID,
    Title: "Queued fixture " + i,
    Category: "software",
    Purpose: "ai-file",
    Format: "ZIP",
    Language: "en",
    Size: 100,
    Date: "v1",
    File: "Software/fixture.zip",
  }));
  await new Promise((resolve) => setTimeout(resolve, 150));
  return r.fulfill({
    json: {
      ...state,
      Queue,
      Job: { ID: Queue[0].ID, Status: "paused", Size: 100, Received: 0 },
      Pending: [],
    },
  });
});
await p.route("**/api/ai-library", (r) => {
  const q = r.request().postDataJSON();
  if (q.Action === "search")
    return r.fulfill({
      json: {
        Entries:
          q.Source === "engines"
            ? [engine]
            : q.Source === "piper"
              ? [voice]
              : q.Cursor
                ? [
                    model,
                    {
                      ...model,
                      ID: "fixture-next",
                      Name: "Next page fixture",
                      Variants: [variant("next-model", "")],
                    },
                  ]
                : [
                    model,
                    empty,
                    ...Array.from({ length: 23 }, (_, i) => ({
                      ...model,
                      ID: "additional-" + i,
                      Name: "Additional fixture " + i,
                      Variants: [variant("additional-" + i, "")],
                    })),
                  ],
        At: "2027-01-01T10:00:00Z",
        Next:
          q.Source === "huggingface" && !q.Cursor
            ? "https://huggingface.co/api/models?cursor=fixture"
            : "",
        Cached: false,
      },
    });
  if (q.Action === "inspect" && q.ID === empty.ID) {
    emptyInspections++;
    return r.fulfill({
      json: {
        ...empty,
        Variants: [],
        VariantsChecked: true,
        Description:
          "Geen ondersteunde modelbestanden gevonden voor deze engines.",
      },
    });
  }
  if (q.Action === "inspect")
    return r.fulfill({
      json: {
        ...model,
        ID: "voices/repository",
        Scope: voice.ID,
        Name: voice.Name,
      },
    });
  if (q.Action === "installed")
    return r.fulfill({
      json: {
        Entries: [
          {
            ...engine,
            Variants: engine.Variants.map((v) => ({ ...v, Present: true })),
          },
          {
            ...model,
            Variants: model.Variants.map((v) => ({ ...v, Present: true })),
          },
        ],
      },
    });
  if (q.Action === "plan")
    return r.fulfill({
      json: {
        IDs: q.IDs,
        Files: [
          {
            Name: "Fixture",
            Size: 100,
            Download: 100,
            Integrity: "source-sha256",
          },
        ],
        Bytes: 100,
        Download: 100,
        Workspace: 0,
        Peak: 100,
        Warnings: [],
      },
    });
  if (q.Action === "enqueue") {
    if (rejectEnqueue) {
      rejectEnqueue = false;
      return r.fulfill({
        status: 422,
        body: "Fixture: download tijdelijk niet beschikbaar",
      });
    }
    enqueued = true;
    queuedIDs = q.IDs;
    return r.fulfill({ json: true });
  }
  return r.fulfill({ json: { Entries: [] } });
});
try {
  await p.goto(process.argv[2]);
  await p.getByRole("button", { name: "Content beheren", exact: true }).click();
  const loose = p.getByRole("button", { name: "Losse content", exact: true });
  if (await loose.count()) await loose.click();
  await p.locator(".lib-side").filter({ hasText: /^AI$/ }).click();
  assert.equal(
    await p.locator(".lib-side").filter({ hasText: "Lokale AI" }).count(),
    0,
  );
  await p
    .getByText(
      "Download modellen voor chatten en vragen over je bibliotheek in CarryOnDrive.",
      { exact: false },
    )
    .waitFor();
  assert.equal(await p.locator(".ai-purpose-tabs button").count(), 3);
  assert.equal(await p.locator(".ai-library-tabs").count(), 0);
  await p
    .locator(".ai-purpose-tabs")
    .getByRole("button", { name: "AI-programma’s", exact: true })
    .click();
  assert.equal(
    await p.getByRole("button", { name: "Op de schijf", exact: true }).count(),
    0,
  );
  await p.locator(".ai-library-summary").first().click();
  await p.locator(".ai-library-variant input").first().check();
  const bulk = p.getByRole("checkbox", {
    name: "Alle platformen selecteren voor Fixture engine",
    exact: true,
  });
  assert(await bulk.evaluate((el) => el.indeterminate));
  await p.getByLabel("Platform", { exact: true }).selectOption("Windows ARM64");
  assert.equal(await p.locator(".ai-library-variant:visible").count(), 1);
  await bulk.check();
  assert.match(
    await p.locator(".ai-library-selection").innerText(),
    /2 gekozen/,
  );
  await bulk.uncheck();
  assert.equal(
    await p.locator(".ai-library-selection").count(),
    0,
    "empty selection bar should not occupy space",
  );
  await bulk.check();
  assert.match(
    await p.locator(".ai-library-selection").innerText(),
    /2 gekozen/,
  );
  await p
    .locator(".ai-purpose-tabs")
    .getByRole("button", { name: "Losse modellen", exact: true })
    .click();
  await p.locator(".ai-library-summary").first().click();
  await p.locator(".ai-library-variant input").first().check();
  assert.match(
    await p.locator(".ai-library-selection").innerText(),
    /3 gekozen/,
  );
  await p.getByRole("button", { name: "Meer resultaten", exact: true }).click();
  await p
    .locator(".ai-library-row")
    .filter({ hasText: "Next page fixture" })
    .waitFor();
  assert.match(
    await p.locator(".ai-library-selection").innerText(),
    /3 gekozen/,
  );
  assert.equal(
    await p
      .locator(".ai-library-row")
      .filter({ hasText: "Fixture model" })
      .count(),
    1,
  );
  const unsupported = p
    .locator(".ai-library-row")
    .filter({ hasText: "Unsupported fixture" });
  await unsupported.locator(".ai-library-summary").click();
  await unsupported
    .getByText("Geen ondersteunde modelbestanden gevonden voor deze engines.", {
      exact: true,
    })
    .waitFor();
  assert.match(
    await unsupported.locator(".ai-library-summary").innerText(),
    /0 varianten/,
  );
  await unsupported.locator(".ai-library-summary").click();
  assert.equal(await unsupported.count(), 0);
  assert.equal(emptyInspections, 1);
  await p.locator(".ai-library select").first().selectOption("piper");
  await p.locator(".ai-library-summary").first().click();
  await p.locator(".ai-library-variant").first().waitFor();
  await p.locator(".ai-library select").first().selectOption("huggingface");
  await p.getByLabel("Alleen geïnstalleerd", { exact: true }).check();
  await p.locator(".ai-library-variant input:disabled").first().waitFor();
  assert.equal(await p.locator(".ai-library-variant:visible").count(), 1);
  await p
    .locator(".ai-purpose-tabs")
    .getByRole("button", { name: "CarryOnDrive-modellen", exact: true })
    .click();
  assert(
    await p.getByLabel("Alleen geïnstalleerd", { exact: true }).isChecked(),
  );
  await p
    .locator(".ai-purpose-tabs")
    .getByRole("button", { name: "Losse modellen", exact: true })
    .click();
  assert(
    await p.getByLabel("Alleen geïnstalleerd", { exact: true }).isChecked(),
  );
  await p.getByLabel("Alleen geïnstalleerd", { exact: true }).uncheck();
  await p.locator(".ai-library-variant input:not(:disabled)").first().waitFor();
  assert.match(
    await p.locator(".ai-library-selection").innerText(),
    /3 gekozen/,
  );
  await p
    .locator(".ai-purpose-tabs")
    .getByRole("button", { name: "AI-programma’s", exact: true })
    .click();
  await p.getByLabel("Platform", { exact: true }).selectOption("");
  const output = process.env.COD_AI_REVIEW || "/private/tmp/cod-ai-review";
  await fs.mkdir(output, { recursive: true });
  const selectStyle = await p
    .locator(".ai-library select")
    .first()
    .evaluate((n) => ({
      minHeight: getComputedStyle(n).minHeight,
      radius: getComputedStyle(n).borderRadius,
      background: getComputedStyle(n).backgroundImage,
    }));
  assert.equal(selectStyle.minHeight, "48px");
  assert.equal(selectStyle.radius, "7px");
  assert.match(selectStyle.background, /linear-gradient/);
  for (const width of [1440, 390, 320]) {
    await p.setViewportSize({ width, height: 1000 });
    assert(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
      "horizontal overflow " + width,
    );
    for (const button of await p
      .locator(".ai-library .wk-controls > button")
      .all()) {
      assert.equal(
        await button.evaluate((el) =>
          Math.round(el.getBoundingClientRect().height),
        ),
        48,
        "filter action stretched with label row",
      );
    }
    await p.locator(".ai-library").scrollIntoViewIfNeeded();
    await p
      .locator(".ai-library")
      .screenshot({ path: output + "/ai-library-content-" + width + ".png" });
    await p.screenshot({
      path: output + "/ai-library-" + width + ".png",
      fullPage: false,
    });
  }
  await p.getByRole("button", { name: "Bekijk selectie", exact: true }).click();
  await p
    .getByRole("dialog")
    .getByRole("button", { name: /Toevoegen aan wachtrij/ })
    .click();
  await p
    .getByRole("dialog")
    .getByRole("alert")
    .filter({ hasText: "Fixture: download tijdelijk niet beschikbaar" })
    .waitFor();
  assert.equal(
    await p.locator(".ai-library-plan-row").count(),
    3,
    "failed enqueue lost selection",
  );
  const refresh = p.waitForRequest(
    (r) => new URL(r.url()).pathname === "/api/wiki/state",
  );
  await p
    .getByRole("dialog")
    .getByRole("button", { name: /Toevoegen aan wachtrij/ })
    .click();
  await refresh;
  assert(enqueued);
  assert.deepEqual(
    queuedIDs.sort(),
    ["fixture-x64", "fixture-arm64", "fixture-model"].sort(),
  );
  await p.getByRole("status").filter({ hasText: "Toegevoegd aan" }).waitFor();
  await p.getByRole("button", { name: "Bekijk wachtrij", exact: true }).click();
  await p.waitForFunction(
    () => document.querySelector(".wk-download-queue")?.open === true,
  );
  await p.waitForFunction(() =>
    document.activeElement?.matches(".wk-download-queue > summary"),
  );
  assert.deepEqual(errors, []);
  console.log(
    "AI library: navigation, native dropdown styling, multiselect, tab/filter persistence, review/queue and 1440/390/320px passed.",
  );
} finally {
  await browser.close();
}
