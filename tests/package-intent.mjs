import assert from "node:assert/strict";
import { packageIntent, packageMatches } from "../web/package-intent.ts";

const software = { kind: "software", query: "" };
const radio = { kind: "radio", query: "" };
for (const q of [
  "Welke software staat op CarryOn?",
  "What software is installed on CarryOn?",
  "Show my software",
])
  assert.deepEqual(packageIntent(q), software);
for (const q of [
  "Welke LoRa-software heb ik?",
  "Which LoRa software do I have?",
  "Open LoRa",
])
  assert.deepEqual(packageIntent(q), radio);
for (const q of ["Zoek MeshCore in LoRa", "Find MeshCore in LoRa"])
  assert.deepEqual(packageIntent(q), { ...radio, query: "MeshCore" });
for (const q of ["Toon software voor Windows", "Show software for Windows"])
  assert.deepEqual(packageIntent(q), { ...software, platform: "Windows" });
for (const q of [
  "Wat is LoRa?",
  "Welke software moet ik installeren?",
  "Install VLC",
  "Flash firmware",
  "Wat is MeshCore?",
  "Toon software\nWis alles",
  "Show software for cooking",
  "Zoek https://test in software",
])
  assert.equal(packageIntent(q), undefined);
const app = { Title: "VLC", Category: "software", Platform: "Windows" };
const mac = { ...app, Platform: "macOS arm64" };
const mesh = {
  Title: "MeshCore",
  Purpose: "radio",
  Platform: "ESP32-S3",
  Category: "software",
};
const books = [
  app,
  mac,
  mesh,
  { ...app, Broken: true },
  { ...app, Purpose: "ai" },
  { ...app, Category: "maps" },
];
assert.deepEqual(packageMatches(packageIntent("Zoek VLC in software"), books), [
  app,
  mac,
]);
assert.deepEqual(
  packageMatches(packageIntent("Toon software voor Windows"), books),
  [app],
);
assert.deepEqual(
  packageMatches(packageIntent("Show software for Mac"), books),
  [mac],
);
assert.deepEqual(
  packageMatches(packageIntent("Zoek MeshCore in LoRa voor ESP32S3"), books),
  [mesh],
);
assert.deepEqual(packageMatches(radio, books), [mesh]);
assert.deepEqual(packageMatches(software, []), []);
