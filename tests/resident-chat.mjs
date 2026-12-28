import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const browser = await chromium.launch({ channel: "chrome" });
const p = await browser.newPage({ locale: "nl-NL" });
p.setDefaultTimeout(9000);
const errors = [];
p.on("pageerror", (e) => errors.push(e.message));
p.on("response", (r) => {
  if (process.env.COD_M8LAB && r.url().endsWith("/api/wiki/search"))
    r.json()
      .then((x) =>
        console.log(
          "search",
          r.request().postData().slice(0, 115),
          x.Hits?.length,
          x.Hits?.[0]?.Title,
        ),
      )
      .catch(() => {});
  if (
    process.env.COD_M8LAB &&
    r.url().endsWith("/api/ask") &&
    r.request().postDataJSON().Mode === "keywords"
  )
    r.text()
      .then((x) => console.log("terms", x.slice(-96)))
      .catch(() => {});
  if (process.env.COD_M8LAB && r.url().endsWith("/api/similarity"))
    r.text()
      .then((x) => console.log("scores", x.slice(0, 180)))
      .catch(() => {});
  if (r.status() >= 400) console.log(r.status(), r.url());
});
await p.route("**/*", (route) =>
  new URL(route.request().url()).hostname === "127.0.0.1"
    ? route.continue()
    : route.abort(),
);
const btn = (name) => p.getByRole("button", { name, exact: true });
async function widths(name) {
  for (const width of [390, 1280]) {
    await p.setViewportSize({ width, height: 850 });
    await p.screenshot({
      path: "../../out/m8/" + name + width + ".png",
      fullPage: true,
    });
    assert(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
  }
}
try {
  await p.goto(process.argv[2]);
  const field = p.locator(".local-ai textarea");
  await field.waitFor({ timeout: 180000 });
  await widths("start");
  assert.equal(await p.getByLabel("Antwoordmodus").inputValue(), "auto");
  if (process.env.COD_KNOT) {
    let payload;
    p.on("request", (r) => {
      if (r.url().endsWith("/api/ask")) payload = r.postDataJSON();
    });
    for (const q of [
      "Ik wil graag weten hoe ik een mastworp maak",
      "Een mastworp is toch een knoop?",
      "Is een mastworp een knoop?",
    ]) {
      const answer = await ask(q);
      console.log(payload.Sources.map((x) => x.Text.slice(0, 138)));
      assert.match(payload.Sources[0]?.Text || "", /mastworp.*paal/i);
      assert.doesNotMatch(answer, /voedsel|dierenvoer|noten of fruit/i);
      if (q.includes("knoop"))
        assert.match(answer, /ja\b|is (?:inderdaad )?een knoop/i);
    }
    const rope = await ask("Hoe maak ik een paalsteek?");
    console.log(payload.Sources.map((x) => x.Text.slice(0, 200)));
    assert.match(payload.Sources[0]?.Text || "", /Paalsteek:.*lus/i);
    assert.doesNotMatch(rope, /mastworp|noodplan/i);
    assert.doesNotMatch(payload.Previous, /mastworp/i);
    await btn("Nieuw gesprek").click();
    const garden = await ask("Hoe begin ik een moestuin?");
    assert.doesNotMatch(JSON.stringify(payload.Sources) + garden, /zone 4b/i);
    assert.deepEqual(errors, []);
  } else if (process.env.COD_BALANCE === "1") {
    p.on("request", (r) => {
      if (r.url().endsWith("/api/ask") && r.postDataJSON().Mode !== "translate")
        console.log(
          "Sources",
          r.postDataJSON().Mode,
          r.postDataJSON().Sources.map((s) => s.Text.split("\n")[0]),
        );
    });
    if (process.env.COD_VISUAL_UI === "1") {
      const answer = await ask("Kun je ook een afbeelding genereren?");
      assert.match(answer, /geen afbeeldingen maken/);
      assert.equal(await p.locator(".ai-ref").count(), 0);
      const data = await p.evaluate(() => {
        const canvas = document.createElement("canvas");
        canvas.width = 500;
        canvas.height = 300;
        const c = canvas.getContext("2d");
        c.fillStyle = "white";
        c.fillRect(0, 0, 500, 300);
        c.fillStyle = "red";
        c.beginPath();
        c.arc(250, 150, 100, 0, 2 * Math.PI);
        c.fill();
        return canvas.toDataURL();
      });
      await field.evaluate((el, data) => {
        const transfer = new DataTransfer();
        transfer.items.add(
          new File(
            [Uint8Array.from(atob(data.split(",")[1]), (c) => c.charCodeAt(0))],
            "lake.png",
            { type: "image/png" },
          ),
        );
        el.dispatchEvent(
          new DragEvent("drop", {
            dataTransfer: transfer,
            bubbles: true,
            cancelable: true,
          }),
        );
      }, data);
      await p.locator(".photo-preview img").waitFor();
      await field.fill("Wat zie je op deze foto? Beschrijf het kort.");
      await field.press("Enter");
      await p
        .locator(".visual-output img")
        .first()
        .waitFor({ timeout: 180000 });
      await p
        .locator(".ai-progress")
        .waitFor({ state: "hidden", timeout: 180000 });
      const result = await p
        .locator("article")
        .last()
        .locator(".ai-answer")
        .innerText();
      console.log("description", result);
      assert.match(result, /rode|rood/i);
      assert.match(result, /cirkel|rond|stip|bol|schijf/i);
      await widths("visual");
      assert.match(await ask("En welke kleur heeft de achtergrond?"), /wit/i);
      await btn("Nieuw gesprek").click();
      await p.locator(".local-ai input[type=file]").setInputFiles({
        name: "test.txt",
        mimeType: "text/plain",
        buffer: Buffer.from("De reservesleutel ligt in vak Kobalt-42."),
      });
      await btn("Document weghalen").waitFor();
      assert.match(await ask("In welk vak ligt de reservesleutel?"), /42/);
      await btn("Nieuw gesprek").click();
      await ask("Schrijf een kort gedicht over een zeilboot.");
      await btn("Nieuw gesprek").click();
    }
    if (process.env.COD_M8LAB) {
      const wood = await ask(
        "Ik wil graag iets weten over houtverbindingen voor een stoel",
      );
      assert.doesNotMatch(wood, /noodsituatie|noodplan/i);
      assert.match(
        (await p.locator(".ai-ref button").allTextContents()).join(" "),
        /Woodworking Q&A/,
      );
      await p.locator(".ai-answer button").first().click();
      await btn("Bron sluiten").click();
      await btn("Gesprekken").click();
      await p
        .locator(".ai-history .library-link")
        .filter({ hasText: "houtverbindingen" })
        .first()
        .click();
      await p.locator(".ai-history").waitFor({ state: "hidden" });
      await btn("Tijdelijk").click();
      let writes = 0,
        searches = 0;
      p.on("request", (r) => {
        if (
          r.url().endsWith("/api/chats") &&
          r.postDataJSON().Action === "save"
        )
          writes++;
        if (/api\/(wiki\/search|similarity|ask)$/.test(r.url())) searches++;
      });
      await field.fill("Welke dag is het vandaag?");
      await field.press("Enter");
      await p.locator(".ai-answer").first().waitFor();
      await btn("Tijdelijk").click();
      assert.equal(writes, 0);
      assert.equal(searches, 0);
    }
    const tomato = await ask("Wanneer kun je het beste tomaten planten?");
    await btn("Nieuw gesprek").click();
    const church = await ask("Hoe hoog is de grote bavo kerk in haarlem");
    assert.match(tomato, /vorst|mei|voorjaar|lente/i);
    assert.doesNotMatch(tomato, /avocado|verstrekte teksten/i);
    assert.match(church, /78/);
    assert((await p.locator(".ai-answer button").count()) > 0);
    if (process.env.COD_VISUAL_UI === "1") {
      await p.locator(".source-media button").first().click();
      await p.locator(".source-media img").first().waitFor();
      console.log("Pictures", await p.locator(".source-media img").count());
    }
    if (process.env.COD_M8LAB) {
      await btn("Nieuw gesprek").click();
      await btn("Zoeken zonder AI").click();
      const search = p.locator(".finder input[type=search]");
      await search.fill("Bavokerk");
      await search.press("Enter");
      const hit = p
        .locator(".hit-group[data-archive] > div")
        .filter({ hasText: "Grote of Sint-Bavokerk" })
        .first();
      await hit.locator("button.library-link").click({ timeout: 60000 });
      await p.locator(".ai-reading").waitFor();
      const answer = await ask("Hoe heet de kerk in dit artikel?");
      assert.match(answer, /Bavo/i);
      await btn("Bron sluiten").click();
      await btn("Zoeken zonder AI").click();
      await search.waitFor();
    }
    assert.deepEqual(errors, []);
  } else if (!process.env.COD_SMALL_CHAT) {
    const answer = ask("Hallo");
    await p
      .locator('.ai-progress[data-stage="check"] progress')
      .waitFor({ timeout: 60000 });
    await widths("progress");
    await p
      .locator('article[aria-busy="true"] .ai-answer')
      .waitFor({ timeout: 60000 });
    assert.doesNotMatch(await answer, /geen onderbouwd/);
    assert.equal(await p.locator(".ai-progress").count(), 0);
    assert.equal(await p.locator(".ai-ref").count(), 0);
    await btn("Nieuw gesprek").click();
  }
  async function ask(q) {
    const count = await p.locator(".ai-answer").count();
    await field.fill(q);
    const start = Date.now();
    await field.press("Enter");
    const a = p.locator(".ai-answer").nth(count);
    await a
      .or(p.locator(".local-ai [role=alert]"))
      .first()
      .waitFor({ timeout: 135000 });
    if (await p.locator(".local-ai [role=alert]").count())
      throw Error(
        await p.locator(".local-ai [role=alert]").first().innerText(),
      );
    await p
      .locator(".ai-progress")
      .waitFor({ state: "hidden", timeout: 135000 });
    console.log(Date.now() - start, (await a.innerText()).slice(0, 200));
    return a.innerText();
  }
  if (process.env.COD_BALANCE !== "1") {
    if (!process.env.COD_SMALL_CHAT) {
      assert.match(
        await ask("Hoeveel is twee plus drie? Geef alleen het getal."),
        /5/,
      );
      await widths("resident");
      assert(
        await p
          .locator(".ai-answer")
          .first()
          .evaluate((n) => parseFloat(getComputedStyle(n).fontSize) < 18),
      );
    }
    if (process.env.COD_ORDER_PDF) {
      let modelCalls = 0;
      p.on("request", (r) => {
        if (r.url().endsWith("/api/ask")) modelCalls++;
      });
      assert.equal(await ask("Hoeveel is (12,50 + 0,25) × 4?"), "51");
      await btn("Nieuw gesprek").click();
      await p
        .locator(".local-ai input[type=file]")
        .setInputFiles(process.env.COD_ORDER_PDF);
      await btn("Document weghalen").waitFor();
      const qs = [
        "Oke, het zijn twee fietsen en een korting. Verdeel de kosten over mijn twee dochters. Eentje heeft een fiets met voorrek en de andere zonder. De korting en de losse ketting worden qua kosten verdeeld.",
        "Welke dochter welke fiets krijgt is niet relevant. Eentje krijgt met, eentje zonder. De kosten van de ketting en de korting worden gelijk verdeeld.",
        "Die aanbetaling is niet relevant voor de kostenverdeling. Geef me even kort de twee totaalbedragen",
      ];
      for (const [i, q] of qs.entries()) {
        const answer = await ask(q);
        assert.match(answer, /Met voorrek.*2\.240,93/);
        assert.match(answer, /Zonder voorrek.*2\.151,92/);
        assert.equal(answer.includes("4.392,85"), i < 2);
      }
      assert.equal(modelCalls, 0);
      await btn("Nieuw gesprek").click();
      assert.match(await ask("Bereken 8 keer 12 plus 5"), /= 101/);
      await btn("Nieuw gesprek").click();
    }
    if (process.env.COD_LONG_REPLY) {
      await p.locator(".local-ai input[type=file]").setInputFiles({
        name: "voorbeeld.txt",
        mimeType: "text/plain",
        buffer: Buffer.from(
          Array.from(
            { length: 60 },
            (_, i) =>
              "Regel " +
              (i + 1) +
              " bevat artikelnummer ABC-" +
              (1000 + i) +
              ".",
          ).join("\n"),
        ),
      });
      await btn("Document weghalen").waitFor();
      const longAnswer = await ask(
        "Schrijf alle 60 regels van het document letterlijk en volledig over, zonder regels over te slaan. Eindig met het woord KLAAR.",
      );
      assert.match(longAnswer, /ABC-1059/);
      assert.match(longAnswer, /KLAAR/i);
      console.log("document characters", longAnswer.length);
      await btn("Nieuw gesprek").click();
    }
    await p.getByLabel("Antwoordmodus").selectOption("library");
    assert.match(await ask("Hallo"), /geen onderbouwd/);
    await p.getByLabel("Antwoordmodus").selectOption("chat");
    const longQuestion =
      "Haarlem en de omgeving.\n".repeat(65) +
      "Schrijf een verhaal van 250 woorden over Haarlem.";
    await field.fill(longQuestion);
    assert.equal(await field.inputValue(), longQuestion);
    assert(await field.evaluate((e) => e.clientHeight > 85));
    await field.press("Enter");
    await p
      .locator('article[aria-busy="true"] .ai-answer')
      .waitFor({ timeout: 30000 });
    const partial = await p.locator(".ai-answer").last().innerText();
    await btn("Stop").click();
    await p.locator(".ai-progress").waitFor({ state: "hidden" });
    assert.equal(await p.locator(".ai-answer").count(), 1);
    assert((await p.locator(".ai-answer").innerText()).startsWith(partial));
    await p.locator(".ai-stopped").waitFor();
    assert.equal(await field.inputValue(), "");
    assert.equal(await p.locator(".local-ai [role=alert]").count(), 0);
    assert.deepEqual(errors, []);
  }
} catch (error) {
  console.log((await p.locator(".local-ai").innerText()).slice(-400));
  throw error;
} finally {
  await browser.close();
}
