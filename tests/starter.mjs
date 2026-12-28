import { groupsFor } from "../web/composition.ts";
import { readFileSync } from "node:fs";
import assert from "node:assert/strict";
const docs = JSON.parse(
  readFileSync("internal/library/guides.json", "utf8"),
).map((p) => ({
  Name: p.ID,
  Language: p.Language === "nl" ? "nld" : "eng",
  Format: "PDF",
  Category: "emergency-plans",
  Country: p.Country,
}));
const books = docs.concat(
  ["ifixit_nl_all", "energypedia_en_all"].map((Name) => ({
    Name,
    Language: Name.includes("_nl_") ? "nld" : "eng",
    Category: Name.split("_")[0],
  })),
);
const chosen = (Countries, codes,level="standard") =>
  groupsFor(
    books,
    { prefs: { Countries }, regions: {} },
    { Coverage: {} },
    codes,
    level,
  )
    .filter((g) => g.profiles.includes("Starter"))
    .map((g) => g.books[0].Name);
assert.deepEqual(chosen(["NL"], ["nld"]), ["nl-denk-vooruit", "ifixit_nl_all"]);
assert.deepEqual(chosen(["BE"], ["nld"]), [
  "be-noodplan",
  "be-first-aid",
  "ifixit_nl_all",
]);
assert.equal(chosen(["BE", "NL"], ["nld", "eng"]).length, 8);

assert.deepEqual(chosen(["NL"],["nld"],"compact"),["nl-denk-vooruit"]);
