import test from "node:test";
import assert from "node:assert/strict";
import {
  articleEntry,
  classification,
  entryText,
  bestPassage,
} from "../web/ai-evidence.ts";
const src =
  "# Knoop (touw)\n## Soorten knopen\n### Vastmaken aan een vast punt\n Mastworp: om een lijn aan een (staande of liggende) paal vast te maken\nPaalsteek: om een niet schuivende lus in het eind van een lijn te maken";
test("heading hierarchy supports multiple question wordings", () => {
  const e = articleEntry(src, "mastworp");
  for (const q of [
    "Is een mastworp een knoop?",
    "En mastworp is toch een knoop?",
    "Een mastworp is toch een knoop?",
    "En is een mastworp toch een knoop?",
  ]) {
    assert.match(
      classification(q, e, true),
      /^Ja.*Soorten knopen.*paal.*\[1\]/,
    );
  }
  assert.doesNotMatch(entryText(e), /Paalsteek/);
});
test("unrelated categories, instructions and ambiguous entries do not trigger shortcut", () => {
  const e = articleEntry(src, "mastworp");
  for (const q of [
    "Is een mastworp een lus?",
    "Hoe maak ik een mastworp?",
    "Is een paalsteek een knoop?",
  ])
    assert.equal(classification(q, e, true), "");
  assert.equal(
    articleEntry(src + "\nMastworp: iets anders", "mastworp"),
    undefined,
  );
  assert.equal(
    classification(
      "Is een mastworp een knoop?",
      articleEntry(src.replace("Soorten knopen", "Over knopen"), "mastworp"),
      true,
    ),
    "",
  );
});
test("second language and different subject", () => {
  const e = articleEntry("## Types of tools\nHammer: drives nails", "hammer");
  assert.match(classification("Is a hammer a tool?", e, false), /^Yes/);
});
test("retain same-section context and numeric row", () => {
  const actual = bestPassage(
    "# Lighthouse\n" +
      "old history ".repeat(140) +
      "\n## North tower\nHeight 75 m\n## South tower\nHeight 20 m",
    "initial",
    (s) => Number(s.includes("North tower")) + Number(s.includes("75 m")),
  );
  assert.equal(actual, "North tower\nHeight 75 m");
  assert.equal(
    bestPassage("foo", "bar", () => 1),
    "bar",
  );
});
import { englishCoverage } from "../web/ai-evidence.ts";
test("translated query matches English forms but not unrelated substrings", () => {
  assert.equal(
    englishCoverage("Planting tomatoes outside", ["tomato", "plant"]),
    2,
  );
  assert.equal(englishCoverage("Plant tomatoes", ["planting", "tomatoes"]), 2);
  assert.equal(
    englishCoverage("the chairman described joinery", ["chair", "joint"]),
    0,
  );
  assert.equal(englishCoverage("joints", ["joint", "joints"]), 1);
  assert.equal(englishCoverage("apple pies", ["apple", "apple"]), 1);
});
