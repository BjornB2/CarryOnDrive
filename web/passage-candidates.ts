// Bounded overlapping windows for passage reranking. Every result is literal
// source text; this splitter does not score relevance or generate content.
export function passageCandidates(text: string): string[] {
  const bytes = new TextEncoder().encode(text);
  const decoder = new TextDecoder("utf-8", { ignoreBOM: true });
  const passages: string[] = [];
  const continuation = (at: number) => (bytes[at] & 0xc0) === 0x80;
  let start = 0;
  while (start < bytes.length && passages.length < 12) {
    while (start < bytes.length && continuation(start)) start++;
    let end = Math.min(start + 1800, bytes.length);
    while (end < bytes.length && end > start && continuation(end)) end--;
    const passage = decoder.decode(bytes.subarray(start, end));
    if (passage.trim()) passages.push(passage);
    if (end === bytes.length) break;
    const next = Math.max(start + 1, end - 200);
    // Prefer a preceding paragraph, then sentence, then word boundary.
    // Backward adjustment only increases overlap and never creates source gaps.
    let aligned = next;
    for (let at = next; at > Math.max(start, next - 200); at--) {
      if (bytes[at - 1] === 10) { aligned = at; break; }
    }
    if (aligned === next) {
      const whitespace = (value: number) => value === 32 || value === 9 || value === 10 || value === 13;
      for (let at = next; at > Math.max(start, next - 400); at--) {
        // A sentence terminator followed by whitespace supplies context without
        // changing, joining, or generating any part of the original passage.
        if ((bytes[at - 1] === 46 || bytes[at - 1] === 33 || bytes[at - 1] === 63) && whitespace(bytes[at])) {
          let boundary = at;
          while (boundary < next && whitespace(bytes[boundary])) boundary++;
          if (boundary <= next && !whitespace(bytes[boundary])) { aligned = boundary; break; }
        }
      }
    }
    if (aligned === next) {
      for (let at = next; at > Math.max(start, next - 40); at--) {
        if (bytes[at - 1] === 32 || bytes[at - 1] === 9) { aligned = at; break; }
      }
    }
    start = aligned;
  }
  return passages;
}
