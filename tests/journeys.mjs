import assert from "node:assert/strict";
import fs from "node:fs";
export async function journeys(p) {
  const bar = p.locator(".journeys");
  await bar.waitFor();
  const btn = (name) => bar.getByRole("button", { name, exact: true });
  const map = p.locator(".atlas-map");
  const click = (x, y) => map.click({ position: { x, y } });
  const name = bar.locator("input:not([type])");
  const stamp = String(Date.now());
  p.on("dialog", (d) => d.accept());
  await btn("Meten").click();
  await p.locator(".atlas-tools select:disabled").waitFor();
  await click(80, 100);
  await click(170, 170);
  await bar.getByText(/ NM$/).first().waitFor();
  await btn("Laatste punt terug").click();
  await click(180, 160);
  await btn("Maak route").click();
  await name.fill("Route & " + stamp);
  await btn("Opslaan").click();
  await bar.locator("details summary").waitFor();
  await btn("Waypoint").click();
  await click(110, 110);
  await name.fill("Punt " + stamp);
  await btn("Opslaan").click();
  await bar.locator("details summary").click();
  await btn("Punt " + stamp).waitFor();
  await btn("GPX exporteren").waitFor();
  const downloading = p.waitForEvent("download");
  await btn("GPX exporteren").click();
  const download = await downloading;
  const xml = fs.readFileSync(await download.path(), "utf8");
  assert(xml.includes("Route &amp; " + stamp) && xml.includes("Punt " + stamp));
  const input = bar.locator("input[type=file]");
  await input.setInputFiles({
    name: "broken.gpx",
    mimeType: "application/gpx+xml",
    buffer: Buffer.from('<gpx><wpt lat="999" lon="0"/></gpx>'),
  });
  await bar.getByText(/Ongeldig/).waitFor();
  await input.setInputFiles({
    name: "sample.gpx",
    mimeType: "application/gpx+xml",
    buffer: Buffer.from(
      "<gpx><trk><name>Test" +
        stamp +
        '</name><trkseg><trkpt lat="52" lon="5"/><trkpt lat="52.1" lon="5"/></trkseg><trkseg><trkpt lat="51" lon="4"/><trkpt lat="51.1" lon="4"/></trkseg></trk></gpx>',
    ),
  });
  await btn("Test" + stamp + " · 2").waitFor();
  await btn("Test" + stamp + " · 2")
    .locator("..")
    .getByRole("button", { name: "Verwijderen" })
    .click();
  await btn("Test" + stamp + " · 2").waitFor({ state: "detached" });
  await btn("Punt " + stamp)
    .locator("..")
    .getByRole("button", { name: "Bewerken" })
    .click();
  await name.fill("Gewijzigd " + stamp);
  await btn("Opslaan").click();
  await btn("Gewijzigd " + stamp).waitFor();
  await bar.locator("details summary").click();
  console.log(
    "measure, undo, route, waypoint, GPX export, invalid import, segments, delete, rename passed",
  );
}

export async function countries(p) {
  const select = p.locator(".atlas-tools select");
  const search = p.locator(".atlas-tools input");
  await p.context().grantPermissions(["geolocation"]);
  await p
    .context()
    .setGeolocation({ latitude: 50.847, longitude: 5.69, accuracy: 20 });
  for (const [country, term, label] of [
    ["nld", "Dokter Bakstraat Maastricht", "Dokter Bakstraat"],
    ["bel", "Rue des Labours Liege", "Rue des Labours"],
    ["deu", "Monheimsallee Aachen", "Monheimsallee"],
  ]) {
    const value = await select
      .locator("option")
      .evaluateAll(
        (xs, c) => xs.find((x) => x.value.includes("map-" + c + "14"))?.value,
        country,
      );
    assert(value, country);
    await select.selectOption(value);
    await p.waitForFunction(id => document.querySelector(".atlas-map")?.dataset.archive === id, value, {timeout: 30000});
    await search.fill(term);
    await p
      .locator(".atlas-results button")
      .filter({ hasText: label })
      .first()
      .click({ timeout: 45000 });
    await p.locator(".atlas-map[data-ready=true]").waitFor();
    if (country === "nld") {
      await search.fill("apotheek");
      await p
        .locator(".atlas-results button")
        .filter({ hasText: /apotheek/i })
        .first()
        .waitFor();
      await search.fill("");
      await p.locator(".maplibregl-ctrl-geolocate").click();
      await p
        .getByText(/Locatie bepaald/)
        .first()
        .waitFor();
    }
    console.log(country, term, "passed");
  }
  await p.locator(".atlas-all input").check();
  await search.fill("Dokter Bakstraat Maastricht");
  await p
    .locator(".atlas-results button")
    .filter({ hasText: "Dokter Bakstraat" })
    .first()
    .waitFor({ timeout: 45000 });
  await search.fill("52.429163, 4.713745");
  await p
    .locator(".atlas-results button")
    .filter({ hasText: "WGS84" })
    .first()
    .click();
  console.log("Cross-border index, WGS84 OK");
}
