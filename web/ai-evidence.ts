// Keep the hierarchy and the entry together. A definition alone can lose its category.
export type Entry = { headings: string[]; term: string; description: string };
export function articleEntry(
  article: string,
  focus: string,
): Entry | undefined {
  const path: string[] = [];
  let match: Entry | undefined;
  for (const raw of article.split("\n")) {
    const line = raw.trim();
    const header = /^(#{1,6})\s+(.+)$/.exec(line);
    if (header) {
      path.length = header[1].length - 1;
      path.push(header[2].trim());
      continue;
    }
    const row = /^([^:–—]{2,90}?)\s*[:–—]\s*(.+)$/.exec(line);
    if (!row || row[1].trim().toLowerCase() !== focus.toLowerCase()) continue;
    if (match) return; // Ambiguous term, leave ranking to the ordinary retrieval path.
    match = {
      headings: path.filter(Boolean),
      term: row[1].trim(),
      description: row[2].trim(),
    };
  }
  return match;
}
export function entryText(entry: Entry) {
  return [
    entry.headings.map((h) => h.slice(0, 85)).join(" → "),
    entry.term + ": " + entry.description.slice(0, 400),
  ]
    .filter(Boolean)
    .join("\n");
}
function plain(s: string) {
  return s
    .replace(/[\u0000-\u001f]/g, " ")
    .replace(/[\[\]]/g, (c) => (c === "[" ? "［" : "］"))
    .replace(/[*_~`<>\\]/g, "");
}
export function classification(q: string, e: Entry, nl: boolean) {
  const m =
    /^(?:en\s+)?is\s+(?:(?:een|an?|the|de|het)\s+)?([\p{L}-]+)\s+(?:toch\s+)?(?:een|an?)\s+([\p{L}-]+)[?!., ]*$/iu.exec(
      q
        .trim()
        .replace(/^(?:een|en) ([\p{L}-]+) is toch een /iu, "Is een $1 een "),
    );
  if (
    !m ||
    e.term.toLowerCase() !== m[1].toLowerCase() ||
    e.description.length > 280
  )
    return "";
  const category = m[2].toLowerCase();
  // Only an explicit positive heading can support membership. No inference from mere co-occurrence.
  const positive = e.headings.find((h) => {
    const group = /^(?:soorten|typen|types of|kinds of)\s+([\p{L}-]+)$/iu
      .exec(h.trim())?.[1]
      .toLowerCase();
    return (
      group &&
      (group === category + "s" ||
        group === category + "en" ||
        (category.length > 3 &&
          /([aeou])\1[^aeiou]$/.test(category) &&
          group === category.slice(0, -2) + category.slice(-1) + "en"))
    );
  });
  if (
    !positive ||
    e.headings.some((h) =>
      /\b(?:geen|niet|uitzonderingen|exceptions|not|non)\b/i.test(h),
    )
  )
    return "";
  const term = plain(e.term),
    group = plain(positive),
    desc = plain(e.description);
  return (
    (nl
      ? "Ja. De bron noemt " + term + " onder ‘" + group + "’."
      : "Yes. The source lists " + term + " under “" + group + "”.") +
    " “" +
    desc +
    "” [1]."
  );
}

// Use overlapping windows, but keep headings and complete rows where possible.
// Never mix neighbouring sections.
export function bestPassage(
  article: string,
  original: string,
  score: (text: string) => number,
) {
  let best = original,
    high = score(original);
  const rows = article
    .split(/\n+/)
    .map((s) => s.trim())
    .filter(Boolean);
  let group = "",
    heading = "";
  function consider(s: string) {
    if (!s) return;
    const value = score(s);
    if (value > high) {
      high = value;
      best = s;
    }
  }
  for (const row of rows) {
    if (/^#{1,6} /.test(row)) {
      consider(group);
      heading = row.replace(/^#+ /, "").slice(0, 85);
      group = "";
      continue;
    }
    const prefix = heading ? heading + "\n" : "";
    const limit = 650 - prefix.length;
    if (group.length + row.length + 1 > 650) {
      consider(group);
      group = "";
    }
    if (row.length <= limit) {
      group = (group || prefix) + (group ? "\n" : "") + row;
      continue;
    }
    for (let i = 0; i < row.length; i += limit - 160) {
      const offset = i > 0 ? row.indexOf(" ", i) : 0;
      const start = offset > i && offset < i + 45 ? offset + 1 : i;
      const end = row.lastIndexOf(" ", i + limit);
      consider(
        prefix +
          row.slice(
            start,
            i + limit < row.length && end > i + limit - 50 ? end : i + limit,
          ),
      );
      if (i + limit >= row.length) break;
    }
  }
  consider(group);
  return best;
}

// Compare whole English word forms, never arbitrary substrings or partial identifiers.
function forms(word: string) {
  const values = new Set([word]);
  if (!/^[a-z]{4,}$/.test(word)) return values;
  if (word.endsWith("ies")) values.add(word.slice(0, -3) + "y");
  if (/(?:ch|sh|ss|x|o|z)es$/.test(word)) values.add(word.slice(0, -2));
  if (/[^su]s$/.test(word)) values.add(word.slice(0, -1));
  if (word.length >= 6 && word.endsWith("ing")) {
    const root = word.slice(0, -3);
    values.add(root);
    values.add(root + "e");
    if (/(.)\1$/.test(root)) values.add(root.slice(0, -1));
  }
  return values;
}
export function englishCoverage(text: string, keywords: string[]) {
  if (!keywords.length) return 0;
  const words = new Set<string>();
  for (const token of text.toLowerCase().match(/[a-z0-9-]+/g) ?? []) {
    for (const word of forms(token)) words.add(word);
  }
  const found = new Set<string>();
  for (const key of keywords) {
    for (const word of [...forms(key)].sort((a, b) => a.length - b.length)) {
      if (words.has(word)) {
        found.add(word);
        break;
      }
    }
  }
  return found.size;
}
