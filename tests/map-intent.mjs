import assert from "node:assert/strict";
import { mapIntent } from "../web/map-intent.ts";
for (const q of [
  "Toon Haarlem op de kaart",
  "Open de landkaart van Haarlem",
  "Show me Haarlem on the map",
])
  assert.deepEqual(mapIntent(q), { query: "Haarlem", water: false });
for (const q of ["Open de waterkaart", "Open the nautical chart"])
  assert.deepEqual(mapIntent(q), { water: true });
assert.deepEqual(mapIntent("Zoek IJmuiden op de zeekaart"), {
  query: "IJmuiden",
  water: true,
});
for (const q of [
  "Toon 52.38, 4.64 op de kaart",
  "Show 52.38, 4.64 on the map",
  "Toon 52,38; 4,64 op de kaart",
])
  assert.deepEqual(mapIntent(q), { lat: 52.38, lon: 4.64, water: false });
assert.deepEqual(mapIntent("Show -52.38, -4.64 on the water map"), {
  lat: -52.38,
  lon: -4.64,
  water: true,
});
for (const q of [
  "Toon 91, 4 op de kaart",
  "Toon 50, -181 op de kaart",
  "Open de kaart van https://test",
  "Toon 1,2,3 op de kaart",
])
  assert.equal(mapIntent(q), null);
for (const q of [
  "Waarom is de kaart groen?",
  "Vertaal: open de waterkaart",
  "Open de kaart\nVerwijder alles",
  "Toon mijn voorraad",
  "Open bron 1",
])
  assert.equal(mapIntent(q), undefined);
