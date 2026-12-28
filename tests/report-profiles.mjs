import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import assert from "node:assert/strict";
import {
  profileSizes,
  groupsFor,
  compose,
  rules,
  levels,
} from "../web/composition.ts";
const Books = JSON.parse(readFileSync(process.argv[2], "utf8"));
function csv(name, rows) {
  const cell = (x) =>
    '"' +
    String(x ?? "")
      .replace(/^([\s]*[=+@-])/, "'$1")
      .replaceAll('"', '""') +
    '"';
  writeFileSync(
    "out/" + name + ".csv",
    "\uFEFF" + rows.map((r) => r.map(cell).join(";")).join("\r\n"),
  );
}
const fields = [
  "Name",
  "Category",
  "Title",
  "Language",
  "Flavour",
  "MB",
  "Date",
  "Author",
  "Publisher",
  "Description",
  "File",
  "ID",
];
const data = (b) =>
  fields.map((k) =>
    k === "MB" ? (b.Size / 1e6).toFixed(3).replace(".", ",") : b[k],
  );
csv("Kiwix-inventaris", [fields, ...Books.map(data)]);
Books.push(
  ...JSON.parse(
    execFileSync("./dev", ["run", "./cmd/inventory", "--documents"], {
      encoding: "utf8",
    }),
  ),
);
const names = Object.keys(rules),
  rows = [["Profiel", "Omvang", ...fields]],
  previous = {},
  totals = {};
const preview = (manual = {}) =>
  profileSizes(
    { Books, Installed: Books, Job: {} },
    { prefs: { Countries: ["NL"] }, regions: { NL: "150" } },
    { Coverage: { NL: ["maps_en_netherlands"] } },
    ["nld", "eng"],
    manual,
  );
const sizes = preview();
for (const Level of levels) {
  const groups = groupsFor(
    Books,
    { prefs: { Countries: ["NL"] }, regions: { NL: "150" } },
    { Coverage: { NL: ["maps_en_netherlands"] } },
    ["nld", "eng"],
    Level,
  );
  const result = (Profiles) =>
    compose(
      groups,
      { Profiles, Level, Manual: {} },
      { Books, Installed: [], Job: {} },
    );
  for (const profiles of [["Voyager", "Maritime"], ["Maritime"]])
    assert.equal(
      result(profiles).orders.filter(
        (r) => r.book.Name === "maps_en_netherlands",
      ).length,
      1,
    );
  assert.equal(
    result(["Maker", "IT & Computing"]).orders.filter(
      (r) => r.book.Name === "openstax-775",
    ).length,
    1,
  );
  assert.deepEqual(result(["Complete"]).orders, result(names).orders);
  for (const name of [...names, "Complete"]) {
    const { orders, bytes } = result([name]);
    if (name !== "Complete" && orders.length)
      assert.equal(sizes.get(name + "/" + Level), bytes);
    const label = name === "Complete" ? "Alle profielen" : name;
    if (name === "Essential" || name === "Preparedness") {
      assert(orders.some((r) => r.book.Name === "nl-denk-vooruit"));
      assert(!orders.some((r) => r.book.Name === "be-noodplan"));
    }
    const keys = orders.map((r) => r.g.key);
    assert(previous[name]?.every((k) => keys.includes(k)) ?? true);
    assert.equal(new Set(orders.map((r) => r.book.ID)).size, orders.length);
    assert(!orders.some((r) => r.book.Name === "phet_mul_all"));
    assert.equal(
      orders.some((r) => r.book.Name === "wikipedia_en-simple_all"),
      Level === "extended" && ["Education", "Complete"].includes(name),
    );
    if (name !== "Complete")
      console.log(
        name,
        orders
          .filter((r) => !previous[name]?.includes(r.g.key))
          .map((r) => r.book.Name)
          .join(" "),
      );
    previous[name] = keys;
    for (const r of orders) rows.push([label, Level, ...data(r.book)]);
    (totals[label] ??= []).push(
      orders.length + " / " + (bytes / 1e9).toFixed(3).replace(".", ","),
    );
  }
}
csv("Kiwix-profielkeuzes", rows);
writeFileSync(
  "out/profieltabel.md",
  Object.entries(totals)
    .map(([k, v]) => "| " + [k, ...v].join(" | ") + " |")
    .join("\n") + "\n",
);
const check = (Countries, Manual = {}) =>
  compose(
    groupsFor(
      Books,
      { prefs: { Countries }, regions: {} },
      { Coverage: {} },
      ["eng", "nld"],
      "compact",
      Manual,
    ),
    { Profiles: ["Essential", "Education"], Level: "compact", Manual },
    { Books, Installed: [], Job: {} },
  ).orders;
const compact = check([]);
for (const code of ["nl", "en"]) {
  const wiki = compact.filter((r) =>
    ["wikipedia_" + code + "_all", "wikipedia_" + code + "_top"].includes(
      r.book.Name,
    ),
  );
  assert.equal(wiki.length, 1);
  assert.equal(wiki[0].book.Name, "wikipedia_" + code + "_top");
  assert.equal(wiki[0].book.Flavour, "nopic");
  assert(
    check([], {
      [wiki[0].g.key]: { Selected: true, Variant: "top:mini" },
    }).some(
      (r) => r.book.Name === wiki[0].book.Name && r.book.Flavour === "mini",
    ),
  );
  assert.equal(
    preview({ [wiki[0].g.key]: { Selected: false, Variant: "" } }).get(
      "Essential/compact",
    ),
    sizes.get("Essential/compact") - wiki[0].book.Size,
  );
  const manual = { [wiki[0].g.key]: { Selected: true, Variant: "nopic" } };
  assert(
    check([], manual).some(
      (r) =>
        r.book.Name === "wikipedia_" + code + "_all" &&
        r.book.Flavour === "nopic",
    ),
  );
}
for (const country of ["NL", "US"]) {
  const groups = groupsFor(
    Books,
    { prefs: { Countries: [country] }, regions: {} },
    { Coverage: {} },
    ["eng"],
    "standard",
  );
  assert.equal(
    groups.some(
      (g) =>
        g.books[0].Name === "ready.gov_en_all" &&
        g.profiles.includes("Preparedness"),
    ),
    country === "US",
  );
}
const langs = [
  ...new Set(Books.flatMap((b) => b.Language.split(",").map((x) => x.trim()))),
];
const mini = Books.find(
  (b) => b.Name === "wikipedia_en_medicine" && b.Flavour === "mini",
);
for (const Level of levels) {
  const run = (books, Manual = {}) =>
    compose(
      groupsFor(
        books,
        { prefs: { Countries: ["US", "NL"] }, regions: {} },
        { Coverage: { NL: ["maps_en_netherlands"] } },
        langs,
        Level,
        Manual,
      ),
      { Profiles: ["Complete"], Level, Manual },
      { Books: books, Installed: [], Job: {} },
    );
  const auto = run(Books).orders;
  assert(!auto.some((r) => r.book.Flavour === "mini"));
  console.log(
    Level,
    langs.length,
    "languages",
    auto.length,
    "packages, no mini",
  );
  const only = run([mini]);
  assert.equal(only.orders.length, 0);
  assert.equal(
    run([mini], { [only.rows[0].g.key]: { Selected: true, Variant: "mini" } })
      .orders.length,
    1,
  );
}

// Two manual packages can share a transitive prerequisite, regardless of language.
const docs = ["one", "two", "support", "base"].map((Name, i) => ({
  Name,
  ID: Name,
  Format: "TXT",
  Language: i > 1 ? "fra" : "eng",
  Title: Name,
  Category: "documents",
  Size: 10,
  Requires: i < 2 ? "support" : i === 2 ? "base" : "",
  Profiles: i < 2 ? "Maker" : "",
}));
function tree(items) {
  const groups = groupsFor(
    items,
    { prefs: { Countries: [] }, regions: {} },
    { Coverage: {} },
    ["eng"],
    "compact",
  );
  return compose(
    groups,
    { Profiles: ["Maker"], Manual: {}, Level: "compact" },
    { Books: items, Installed: [], Job: {} },
  );
}
assert.equal(tree(docs).bytes, 40);
assert.equal(
  tree(docs).rows.find((r) => r.book.Name === "base").requiredBy.length,
  2,
);
assert.deepEqual(tree(docs.slice(0, 3)).rows[0].absent, ["base"]);
