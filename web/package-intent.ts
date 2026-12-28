import type { Book } from "./wiki";

type PackageIntent = {
  kind: "software" | "radio";
  query: string;
  platform?: string;
};
const group =
  "(software|programmas|programma's|apps|lora(?:[- ](?:software|firmware|apps|pakketten|packages))?)";
const inventory = new RegExp(
  "^(?:(?:welke|which|what) " +
    group +
    " (?:staat|staan|is|are) (?:er )?(?:installed )?(?:op|on) (?:de |the |my |mijn )?(?:carryon(?:drive)?|usb|drive|schijf)|(?:welke|which|what) " +
    group +
    " (?:heb ik|do i have)|(?:toon|open|bekijk|show|list) (?:me )?(?:(?:de|mijn|alle|the|my|all|installed|beschikbare) )?" +
    group +
    ")$",
  "i",
);
const search = new RegExp(
  "^(?:zoek|vind|toon|find|search for|show) (.{1,90}) in (?:de |the |my |mijn )?" +
    group +
    "$",
  "i",
);

export function packageIntent(question: string): PackageIntent | undefined {
  if (question.length > 220 || /[\r\n]/.test(question)) return;
  let q = question
    .trim()
    .replace(/\s+/gu, " ")
    .replace(/[?!.]+$/, "")
    .replace(/^(?:kun je|kan je|please|can you|could you) /i, "");
  const suffix = q.match(
    / (?:voor|for) (windows|linux|macos|mac|android|ios|browser|esp32(?:-?[scp]\d)?|nrf52840|rp2040|rp2350|stm32)$/i,
  );
  if (suffix) q = q.slice(0, -suffix[0].length);
  const match = inventory.exec(q);
  const named = search.exec(q);
  const category = match?.slice(1).find(Boolean) || named?.[2];
  if (!category) return;
  const query = named?.[1] || "";
  if (query && !/^[\p{L}\p{M}\p{N} ._+#'’()-]+$/u.test(query)) return;
  const result: PackageIntent = {
    kind: /^lora/i.test(category) ? "radio" : "software",
    query,
  };
  if (suffix) result.platform = suffix[1].replace(/^mac$/i, "macOS");
  return result;
}

const normalize = (s: string) =>
  s.toLowerCase().normalize("NFD").replace(/\p{M}/gu, "").replace(/[-_]/g, " ");
export function packageMatches(intent: PackageIntent, books: Book[]): Book[] {
  const tokens = normalize(intent.query).split(/\s+/).filter(Boolean);
  const platform = normalize(intent.platform || "").replaceAll(" ", "");
  return books.filter((b) => {
    if (b.Broken || b.Purpose === "ai") return false;
    if (
      intent.kind === "radio"
        ? b.Purpose !== "radio"
        : b.Purpose === "radio" || b.Category !== "software"
    )
      return false;
    if (
      platform &&
      !normalize(b.Platform || "")
        .replaceAll(" ", "")
        .startsWith(platform)
    )
      return false;
    const label = normalize(
      [b.Title, b.Name, b.Publisher, b.SoftwareSeries, b.Platform, b.Date].join(
        " ",
      ),
    );
    return tokens.every((token) => label.includes(token));
  });
}
