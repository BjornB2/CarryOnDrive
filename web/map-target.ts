export type MapTarget = { water: boolean; query?: string; pos?: [number, number] };

// A chat request may only change the visible map, never fetch a URL or start GPS.
export function mapTarget(input: unknown): MapTarget | undefined {
  if (!input || typeof input !== "object") return;
  const { water, query, lat, lon } = input as Record<string, unknown>;
  if (typeof water !== "boolean") return;
  if (query !== undefined) {
    if (lat !== undefined || lon !== undefined || typeof query !== "string" ||
        !query.trim() || query.length > 90 || /[\x00-\x1f\x7f]/.test(query)) return;
    return { water, query: query.trim() };
  }
  if (lat === undefined && lon === undefined) return { water };
  if (typeof lat !== "number" || typeof lon !== "number" ||
      !(Math.abs(lat) <= 90 && Math.abs(lon) <= 180)) return;
  return { water, pos: [lon, lat] };
}
