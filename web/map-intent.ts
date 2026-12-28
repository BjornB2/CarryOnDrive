export type MapTarget = {
  water: boolean;
  query?: string;
  lat?: number;
  lon?: number;
};

// Only full commands from the user's own question can offer a map button.
// A null result is a recognized command with an unusable destination.
export function mapIntent(question: string): MapTarget | null | undefined {
  if (question.length > 260 || /[\r\n]/.test(question)) return;
  const q = question
    .trim()
    .replace(/\s+/gu, " ")
    .replace(/[?!.]+$/, "")
    .replace(/^(?:kun je|kan je|wil je|could you|can you|please) /i, "");
  const nl = q.match(
    /^(?:toon|open|bekijk|laat zien) (?:de |een )?(kaart|landkaart|waterkaart|zeekaart)(?: (?:van|voor|bij) (.+))?$/i,
  );
  const en = q.match(
    /^(?:open|show|view) (?:me )?(?:the |a )?(map|land map|water map|nautical chart|marine chart)(?: (?:of|for|near) (.+))?$/i,
  );
  const on =
    q.match(
      /^(?:toon|zoek|open|laat zien) (.+?) op (?:de |een )?(kaart|landkaart|waterkaart|zeekaart)$/i,
    ) ??
    q.match(
      /^(?:show|find|locate|open) (?:me )?(.+?) on (?:the |a )?(map|land map|water map|nautical chart|marine chart)$/i,
    );
  if (!nl && !en && !on) return;
  const water = /^(?:water|zee|nautical|marine)/i.test(
    on?.[2] ?? nl?.[1] ?? en![1],
  );
  const query = on?.[1] ?? nl?.[2] ?? en?.[2];
  if (!query) return { water };
  const xy =
    query.match(/^([-+]?\d+(?:\.\d+)?)\s*[,;]\s*([-+]?\d+(?:\.\d+)?)$/) ??
    query.match(/^([-+]?\d+(?:,\d+)?)\s*;\s*([-+]?\d+(?:,\d+)?)$/);
  if (xy) {
    const lat = Number(xy[1].replace(",", ".")),
      lon = Number(xy[2].replace(",", "."));
    return Math.abs(lat) <= 90 && Math.abs(lon) <= 180
      ? { lat, lon, water }
      : null;
  }
  if (
    query.length < 2 ||
    query.length > 90 ||
    !/[\p{L}]/u.test(query) ||
    !/^[\p{L}\p{M}\p{N} .,'’()\-]+$/u.test(query)
  )
    return null;
  return { query, water };
}
