// Similarity scores are independent cosine values, so batches can be merged
// without changing their order or applying per-batch normalization.
export async function collectionScores(
  descriptions: string[],
  score: (batch: string[], last: boolean) => Promise<number[]>,
): Promise<number[] | undefined> {
  const values: number[] = [];
  for (let offset = 0; offset < descriptions.length; offset += 64) {
    const batch = descriptions.slice(offset, offset + 64);
    const scores = await score(batch, offset + batch.length === descriptions.length);
    if (!Array.isArray(scores) || scores.length !== batch.length || scores.some((value) => !Number.isFinite(value))) return undefined;
    values.push(...scores);
  }
  return values;
}

// A bounded AND query can lose recall. Relax only after an empty result,
// preserving the search model's keyword order and never adding topic mappings.
export async function relaxedSearch<T extends { Hits?: unknown[] }>(
  keywords: string[],
  search: (query: string) => Promise<T>,
): Promise<{ result: T; query: string }> {
  const words = keywords.slice(0, 3);
  if (!words.length) throw Error("No search terms");
  let query = words.join(" ");
  let result = await search(query);
  for (let count = words.length - 1; count > 0 && !result.Hits?.length; count--) {
    query = words.slice(0, count).join(" ");
    result = await search(query);
  }
  return { result, query };
}

// Keep the model-ranked best six while visiting every candidate. Independent
// cross-encoder pair scores make merging six winners with six new items exact;
// no request needs more than the existing twelve-candidate limit.
export async function rerankedSelection<T>(
  items: T[],
  rank: (batch: T[], top: number) => Promise<number[]>,
): Promise<T[] | undefined> {
  let winners: T[] = [];
  for (let offset = 0; offset < items.length; offset += 6) {
    const batch = [...winners, ...items.slice(offset, offset + 6)];
    const top = Math.min(6, batch.length);
    const order = await rank(batch, top);
    if (!Array.isArray(order) || order.length !== top || new Set(order).size !== top ||
      order.some((i) => !Number.isInteger(i) || i < 0 || i >= batch.length)) return undefined;
    winners = order.map((i) => batch[i]);
  }
  return winners;
}

export async function boundedVisit<T>(items: T[], concurrency: number, visit: (item: T, index: number) => Promise<void>): Promise<void> {
  let cursor = 0, failed = false;
  let failure: unknown;
  await Promise.all(Array.from({ length: Math.min(items.length, Math.max(1, concurrency)) }, async () => {
    while (!failed) {
      const index = cursor++;
      if (index >= items.length) return;
      try { await visit(items[index], index); }
      catch (error) { failed = true; failure = error; }
    }
  }));
  if (failed) throw failure;
}

export function needsLibrary(question: string, hasTerms = true) {
  const q = question.toLowerCase().replace(/\s+/g, " ").trim();
  if (
    /\b(?:bibliotheek|bronnen|library|sources|opzoeken|zoek op|look up)\b/.test(
      q,
    )
  )
    return true;
  if (
    /^(?:hallo|hey|hi|hoi|hello|goedemorgen|goedemiddag|goedenavond|bedankt|dank je(?: wel)?|thanks|thank you|hoe gaat het|how are you|werkt dit|en nu dan|ok[eé]?|prima|duidelijk|ja|nee|top|mooi|great|yes|no)[.!?, ]*$/.test(
      q,
    )
  )
    return false;
  if (
    /^(?:(?:kun|kan|wil) (?:je|jij) |(?:can|could|would) you |please )?(?:schrijf|herschrijf|vertaal|vertalen|bedenk|vat samen|vat dit samen|maak een (?:gedicht|verhaal|grap)|write|rewrite|translate|summari[sz]e|compose|tell me a joke)\b/.test(
      q,
    )
  )
    return false;
  if (
    /\b(?:weten|zoeken|uitleg|informatie|know|learn|information|looking for)\b/.test(
      q,
    )
  )
    return true;
  if (
    /^(?:ik |wij |i |we |dat |dit |that's |that |this )/.test(q) &&
    !q.includes("?")
  )
    return false;
  return hasTerms;
}

// Keep source numbering in the original injected order. Uncited context is visible,
// but it never becomes a claim of attribution or an automatic illustration.
export function sourcePresentation<T>(mode: string, refs: T[], linksOnly: boolean, cited: T[], answer = "") {
  return {
    shown: linksOnly ? [] : refs,
    illustrated: linksOnly || medicalAnswer(answer) ? [] : mode === "auto" ? cited : refs,
    consulted: mode === "auto",
  };
}

// Server-controlled markers are retained in saved answers, including partial turns.
export function medicalAnswer(answer: string) {
  const text = answer.trimStart();
  return text.startsWith("**Medische AI-informatie**") || text.startsWith("**Medical AI information**");
}

// Input already has the existing lexical/native-hit order. Reserve each source's
// best hit before filling the fixed cross-encoder budget; never invent a score.
export function budgetCandidates<T extends { ID: string; Path: string }>(ranked: T[]): T[] {
  const unique: T[] = [];
  const seen = new Set<string>();
  for (const ref of ranked) {
    const key = ref.ID + "\0" + ref.Path;
    if (!seen.has(key)) { seen.add(key); unique.push(ref); }
  }
  const selected = new Set<T>();
  const sources = new Set<string>();
  for (const ref of unique) {
    if (!sources.has(ref.ID)) {
      sources.add(ref.ID); selected.add(ref);
      if (selected.size === 128) break;
    }
  }
  for (const ref of unique) {
    if (selected.size === 128) break;
    selected.add(ref);
  }
  return unique.filter(ref => selected.has(ref));
}

// Lightweight native retrieval: select only among existing literal windows using
// the existing lexical matcher; ties retain source order and no helper is loaded.
export function nativePassage(windows: string[], score: (text: string) => number, signal?: AbortSignal): string {
  let best = "", bestScore = -Infinity;
  for (const window of windows.slice(0, 12)) {
    signal?.throwIfAborted();
    const value = score(window);
    if (window.trim() && value > bestScore) { best = window; bestScore = value; }
  }
  return best;
}

// One native compound spelling variant, merged with original hits rather than
// replacing them. Each response contributes at most twelve literal native hits.
export async function compoundSearch<T extends { Path: string }, R extends { Hits?: T[] }>(
  keywords: string[], original: R, search: (query: string) => Promise<R>, signal?: AbortSignal,
): Promise<R> {
  const words = keywords.slice(0, 3);
  let extra: T[] = [];
  if (words.length >= 2) {
    signal?.throwIfAborted();
    try { extra = (await search([words[0] + words[1], ...words.slice(2)].join(" "))).Hits?.slice(0, 12) || []; }
    catch { signal?.throwIfAborted(); }
  }
  signal?.throwIfAborted();
  const seen = new Set<string>();
  const Hits: T[] = [];
  const native = (original.Hits || []).slice(0, 12);
  for (let i = 0; i < Math.max(native.length, extra.length); i++) {
    for (const hit of [native[i], extra[i]]) {
      if (hit && !seen.has(hit.Path)) { seen.add(hit.Path); Hits.push(hit); }
    }
  }
  return { ...original, Hits };
}
// Even partial indexes take priority after document relevance filtering.
export async function indexFirstSources<T extends { ID: string; Path: string }, R extends { refs: T[] }>(
  indexed: () => Promise<{ refs: T[]; partial: boolean }>, native: () => Promise<R>, signal?: AbortSignal,
): Promise<{ refs: T[]; indexed: boolean; native?: R }> {
  let first: { refs: T[]; partial: boolean } = { refs: [], partial: true };
  try { first = await indexed(); } catch { signal?.throwIfAborted(); }
  signal?.throwIfAborted();
  if (first.refs.length) return { refs: first.refs.slice(0, 6), indexed: true };
  const fallback = await native();
  signal?.throwIfAborted();
  return { refs: fallback.refs, indexed: false, native: fallback };
}
