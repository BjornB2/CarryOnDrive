import { dependencies } from "./dependencies.ts";
import rules from "./profiles.json" with { type: "json" };
export { rules };
import type { Geography, Overview } from "./overview";
export type Book = {
  UnpackedSize?: number;
  DownloadAvailable?: boolean;
  LegacyMap?: boolean;
  ManualOnly?: boolean;
  Purpose?: string;
  Requires?: string;
  Format?: string;
  Country?: string;
  Publisher?: string;
  Broken?: boolean;
  Profiles?: string;
  ID: string;
  Name: string;
  Category: string;
  Title: string;
  Flavour: string;
  Language: string;
  Size: number;
  Date: string;
  File: string;
};
export type Catalog = {
  Books: Book[];
  Installed: Book[];
  Queue: Book[] | null;
  Pending: (Book & { Received: number })[] | null;
  Job: { ID: string; Size: number; Received: number; Status: string };
  Writable: boolean;
  Reader: boolean;
};
export const levels = ["compact", "standard", "extended"] as const;
export type Level = (typeof levels)[number];
export type Plan = {
  Models?: string[];
  Profiles: string[];
  Languages: string[] | null;
  Level: Level;
  Levels?: Record<string, Level>;
  Manual: Record<string, { Selected: boolean; Variant: string }>;
};
export type Group = {
  key: string;
  books: Book[];
  profiles: string[];
  search: string;
};
export function variant(b: Book) {
  return (
    (/^wikipedia_[^_]+_top$/.test(b.Name) ? "top:" : "") +
    (b.Flavour || "default")
  );
}
export function pick(books: Book[], level: Level) {
  const order = {
    compact: ["top:nopic", "top:maxi", "top:full", "nopic"],
    standard: ["nopic", "maxi", "full"],
    extended: ["maxi", "full", "nopic"],
  }[level];
  return (
    order.map((v) => books.find((b) => variant(b) === v)).find(Boolean) ??
    books.find((b) => b.Flavour !== "mini") ??
    books[0]
  );
}
export function languageCodes(b: Book) {
  return b.Language.split(",")
    .map((c) => c.trim())
    .filter(
      (c) => c.length <= 32 && /^[a-z]{2,3}(-[a-zA-Z0-9]{1,8})*$/.test(c),
    );
}
export function languageRank(b: Book, codes: string[]) {
  const available = languageCodes(b);
  if (available.includes("mul")) return 0;
  const pos = codes.findIndex((code) => available.includes(code));
  return pos < 0 ? codes.length : pos;
}
const families = new Map([
  ["wikipedia", "reference"],
  ["wikivoyage", "travel"],
  ["wikibooks", "books"],
  ["wiktionary", "dictionary"],
  ["ifixit", "repair"],
  ["phet", "phet"],
  ["medlineplus.gov", "medlineplus.gov"],
  ["wikiquote", "wikiquote"],
  ["wikisource", "wikisource"],
  ["vikidia", "vikidia"],
  ["open-textbook-library", "open-textbook-library"],
  ["wikiversity", "wikiversity"],
  ["scoutwiki.org", "scoutwiki.org"],
]);
export function groupsFor(
  books: Book[],
  { prefs, regions }: Geography,
  meta: Overview,
  langs: string[],
  level: Level,
  manual: Plan["Manual"] = {},
  profileLevels: Plan["Levels"] = {},
) {
  const groups = new Map<string, Group>();
  for (const b of books) {
    if (b.Purpose === "radio" || b.Purpose === "ai") continue;
    const key = [
      b.Format ? "document" : "kiwix",
      b.Category,
      b.Name || b.File,
      b.Language,
    ].join("/");
    const g: Group = groups.get(key) ?? {
      key,
      books: [],
      profiles: [],
      search: [
        b.Name,
        b.Title,
        b.Publisher,
        b.Category === "textbooks" ? "Studieboeken Textbooks" : "",
        b.Language,
        b.Category,
        b.Category === "emergency-plans" ? "Noodplannen Emergency plans" : "",
        b.Country,
        b.Format,
      ]
        .join(" ")
        .toLowerCase(),
    };
    const i = g.books.findIndex((x) => variant(x) === variant(b));
    if (i < 0) g.books.push(b);
    else if (g.books[i].Date < b.Date) g.books[i] = b;
    groups.set(key, g);
  }
  // Keep the full-series key stable across coverage and edition changes.
  for (const [key, top] of groups) {
    if (!/^wikipedia_[^_]+_top$/.test(top.books[0].Name)) continue;
    const full = groups.get(key.replace("_top/", "_all/"));
    if (!full) continue;
    if (manual[key]) {
      // Older plans stored highlights separately. Preserve their original overrides.
      continue;
    }
    full.books.push(...top.books);
    full.search += " " + top.search;
    groups.delete(key);
  }
  const all = [...groups.values()];
  const choices = new Map<string, Group[]>();

  const local = prefs.Countries.flatMap((c) => meta.Coverage[c] ?? []);
  const regional = prefs.Countries.flatMap(
    (c) => meta.Coverage[regions[c]] ?? [],
  );
  for (const g of all) {
    g.books.sort((a, b) => a.Size - b.Size);
    const b = g.books.find((x) => !variant(x).startsWith("top:")) ?? g.books[0];
    if (b.Format) {
      if (
        b.Name.includes(":") ||
        (b.Country &&
          !b.Country.split(" ").some((cc) => prefs.Countries.includes(cc)))
      )
        continue;
      if (languageRank(b, langs) < langs.length && b.Profiles) {
        g.profiles = b.Profiles.split(",").filter((name) =>
          Object.hasOwn(rules, name),
        );
        // Starter's country emergency guides follow the same metadata as
        // Essential and Preparedness; an empty Profiles opt-out stays empty.
        if (b.Category === "emergency-plans" && b.Country &&
            g.profiles.includes("Essential") && g.profiles.includes("Preparedness") &&
            !g.profiles.includes("Starter")) g.profiles.push("Starter");
      }
    }
    const family = /^([^_]+)_[^_]+_all$/.exec(b.Name)?.[1];
    const kind = [
      "wikipedia_en-simple_all",
      "wiktionary_en-simple_all",
      "phet_mul_all",
    ].includes(b.Name)
      ? b.Name
      : /^wikipedia_[^_]+_medicine$/.test(b.Name)
        ? "medicine"
        : family
          ? (families.get(family) ?? b.Name)
          : b.Name;
    const list = choices.get(kind) ?? [];
    list.push(g);
    choices.set(kind, list);
  }
  const maps = (names: string[]) => {
    const candidates = all.filter(g => g.books[0].Format === "PMTILES" && (!g.books[0].ManualOnly || (g.books[0].LegacyMap && !g.books[0].Country?.includes("-") && meta.Series?.[g.books[0].Name]?.Installed)) && names.includes(g.books[0].Name));
    const priorities = level === "compact" ? ["compact", "standard", "full", "world"] : level === "extended" ? ["full", "standard", "compact", "world"] : ["standard", "compact", "full", "world"];
    const byRegion = new Map<string, Group>();
    for (const g of candidates) {
      const b = g.books[0], region = b.Country || b.Name, old = byRegion.get(region);
      const priority = priorities.indexOf(b.Purpose || "standard"), previous = old ? priorities.indexOf(old.books[0].Purpose || "standard") : Infinity;
      if (!old || priority < previous || (priority === previous && meta.Series?.[b.Name]?.Installed && !meta.Series?.[old.books[0].Name]?.Installed)) byRegion.set(region, g);
    }
    return [...byRegion.values()];
  };
  const localMaps = maps(local);
  choices.set("maps", localMaps.length ? localMaps : maps(regional));
  for (const [profile, tiers] of Object.entries(rules)) {
    const keys = levels
      .slice(0, levels.indexOf(profileLevels[profile] ?? level) + 1)
      .flatMap((l) => tiers[l]);
    for (const key of keys) {
      if (key === "ready.gov_en_all" && !prefs.Countries.includes("US"))
        continue;
      const options = choices.get(key) ?? [];
      const targets = options.filter(
        (g) =>
          g.books.some((b) => b.Flavour !== "mini") &&
          languageRank(g.books[0], langs) < langs.length,
      );
      for (const g of targets)
        if (g && !g.profiles.includes(profile)) g.profiles.push(profile);
    }
  }
  return all;
}
export function compose(groups: Group[], plan: Plan, catalog: Catalog) {
  const installed = new Set(catalog.Installed.map((b) => b.ID));
  const queue = new Set((catalog.Queue ?? []).map((b) => b.ID));
  const pending = new Map((catalog.Pending ?? []).map((b) => [b.ID, b]));
  const remaining = (b: Book) => {
    const p = pending.get(b.ID),
      job = catalog.Job;
    return (b.UnpackedSize || 0) + Math.max(
      0,
      job.ID === b.ID &&
        job.Size &&
        ["downloading", "verifying"].includes(job.Status)
        ? job.Size - job.Received
        : p
          ? p.Size - p.Received
          : b.Size,
    );
  };
  const rows = groups.map((g) => {
    const manual = plan.Manual[g.key];
    const reasons = g.profiles.filter(
      (p) => plan.Profiles.includes(p) || plan.Profiles.includes("Complete"),
    );
    const rank = reasons.reduce(
      (highest, name) =>
        Math.max(highest, levels.indexOf(plan.Levels?.[name] ?? plan.Level)),
      -1,
    );
    const suggested = pick(g.books, levels[rank] ?? plan.Level);
    const chosen = g.books.find(
      (b) =>
        variant(b) === manual?.Variant ||
        (g.key.includes("_top/") && variant(b) === "top:" + manual?.Variant),
    );
    const book = chosen ?? suggested;
    const legacyTop =
      g.key.includes("/wikipedia_") &&
      g.key.includes("_all/") &&
      plan.Manual[g.key.replace("_all/", "_top/")]?.Selected;
    const selected = manual?.Selected ?? (!legacyTop && reasons.length > 0);
    const missing = !!manual?.Variant && !chosen;
    return {
      g,
      book,
      manual,
      requiredBy: [] as string[],
      absent: [] as string[],
      reasons,
      selected,
      missing,
      installed: installed.has(book.ID),
      queued: queue.has(book.ID),
      remaining: remaining(book),
    };
  });
  const docs = rows.filter((r) => r.book.Format);
  const lookup = new Map(docs.map((r) => [r.book.Name, r]));
  const resolve = dependencies(docs.map((r) => r.book));
  for (const row of docs.filter((r) => r.selected && r.book.Requires)) {
    const { required, missing } = resolve(row.book);
    row.absent = missing;
    for (const b of required) {
      const dep = lookup.get(b.Name)!;
      dep.selected = true;
      dep.requiredBy.push(row.book.Title);
      dep.reasons = [...new Set([...dep.reasons, ...row.reasons])];
    }
  }
  const orders = rows.filter(
    (r) => r.selected && !r.installed && !r.queued && !r.missing,
  );
  const bytes = orders.reduce((sum, r) => sum + r.remaining, 0);
  const reserved = (catalog.Queue ?? []).reduce(
    (sum, b) => sum + remaining(b),
    0,
  );
  return { rows, orders, bytes, reserved };
}

// Compare each profile in isolation. The storage bar handles overlap and existing files.
export function profileSizes(
  catalog: Catalog,
  geo: Geography,
  meta: Overview,
  codes: string[],
  manual: Plan["Manual"],
) {
  const sizes = new Map<string, number>();
  for (const Level of levels) {
    const groups = groupsFor(
      catalog.Books,
      geo,
      meta,
      codes,
      Level,
      manual,
    ).filter((g) => g.profiles.length || g.books[0].Format);
    const { rows } = compose(
      groups,
      { Level, Profiles: ["Complete"], Manual: manual, Languages: codes },
      catalog,
    );
    for (const row of rows) {
      for (const profile of row.reasons) {
        const key = profile + "/" + Level;
        const bytes = !row.selected ? 0 : row.missing ? NaN : row.book.Size;
        sizes.set(key, (sizes.get(key) ?? 0) + bytes);
      }
    }
  }
  return sizes;
}
