/// <reference types="vite/client" />
import type { Book } from "./wiki";
import worker from "pdfjs-dist/build/pdf.worker.min.mjs?url";

type Translate = (nl: string, en: string) => string;
function request(
  session: string,
  id: string,
  signal?: AbortSignal,
  cache = false,
  body?: string,
) {
  return fetch(cache ? "/api/pdf-pages" : "/api/search-file", {
    method: "POST",
    headers: { "X-Session": session, "X-Document": id },
    signal,
    body,
  });
}
export async function prepareIndexPDF(session:string,id:string,signal:AbortSignal) {
  const cached=await request(session,id,signal,true);
  if(cached.status===200) return;
  if(cached.status!==204) throw Error("cache");
  const file=await request(session,id,signal);
  if(!file.ok) throw Error("file");
  const text=await readPDF(await file.arrayBuffer(),signal);
  signal.throwIfAborted();
  if(!text.some(page=>page.trim())) throw Error("empty");
  const saved=await request(session,id,signal,true,JSON.stringify(text));
  if(!saved.ok) throw Error("save");
}
async function pages(b: Book, session: string, signal: AbortSignal, cachedOnly = false) {
  const persist = b.Format === "PDF";
  if (persist) {
    const res = await request(session, b.ID, signal, true);
    if (res.status === 200) {
      const p = await res.json();
      if (Array.isArray(p) && p.length && p.every((x) => typeof x === "string"))
        return p as string[];
    }
  }
  if (cachedOnly) return undefined;
  const res = await request(session, b.ID, signal);
  if (!res.ok) throw Error();
  if (b.Format !== "PDF") return (await res.json()) as string[];
  const out = await readPDF(await res.arrayBuffer(), signal);
  if (persist && out.some((x) => x.trim()))
    await request(session, b.ID, signal, true, JSON.stringify(out)).catch(
      () => {},
    );
  return out;
}
function clean(s: string) {
  return s
    .normalize("NFKC")
    .replace(/\u00ad/g, "")
    .replace(/(\p{L})-\s*\n\s*(\p{Ll})/gu, "$1$2")
    .replace(/\s+/gu, " ")
    .trim();
}
// Keep normalized passages only while the search screen is mounted.
// Use a conservative charge for array slots and string headers as well as text.
type Entry = { text: string[]; lower: string[]; bytes: number };
export class DocumentIndex {
  private entries = new Map<string, Entry>();
  private bytes = 0;
  prune(ids: Set<string>) {
    for (const [id, e] of this.entries)
      if (!ids.has(id)) {
        this.bytes -= e.bytes;
        this.entries.delete(id);
      }
  }
  has(id: string) {
    return this.entries.has(id);
  }
  async prefetch(books: Book[], session: string, signal: AbortSignal) {
    if (!books.length) return;
    const response = await fetch("/api/doc-search-batch", {
      method: "POST",
      headers: { "X-Session": session },
      body: JSON.stringify(books.map((b) => b.ID)),
      signal,
    });
    if (!response.ok) return;
    const data: Record<string, string> = await response.json();
    for (const b of books) {
      if (signal.aborted) return;
      if (typeof data[b.ID] === "string" && !this.has(b.ID))
        this.add(b.ID, data[b.ID].split("\n"));
    }
  }
  async lookup(b: Book, session: string, signal: AbortSignal) {
    const hit = this.entries.get(b.ID);
    if (hit) return hit;
    const parts = await pages(b, session, signal);
    signal.throwIfAborted();
    if (!parts) throw Error("No document index");
    return this.add(b.ID, parts);
  }
  async lookupCached(b: Book, session: string, signal: AbortSignal) {
    const hit = this.entries.get(b.ID);
    if (hit) return hit;
    const parts = await pages(b, session, signal, true);
    signal.throwIfAborted();
    return parts ? this.add(b.ID, parts) : undefined;
  }
  private add(id: string, parts: string[]) {
    const text = parts.map(clean);
    const lower = text.map((s) => s.toLowerCase());
    const bytes = text.reduce(
      (n, s, i) => n + 96 + 2 * (s.length + lower[i].length),
      256,
    );
    const entry = { text, lower, bytes };
    if (this.bytes + bytes <= 64 * 1024 * 1024 && !this.entries.has(id)) {
      this.entries.set(id, entry);
      this.bytes += bytes;
    }
    return entry;
  }
}
export async function searchDocument(
  indexStore: DocumentIndex,
  b: Book,
  q: string,
  session: string,
  signal: AbortSignal,
  t: Translate,
) {
  const parts = await indexStore.lookup(b, session, signal);
  const key = clean(q).toLowerCase();
  const Hits = [];
  let readable = false;
  const label =
    b.Format === "PDF"
      ? t("Pagina", "Page")
      : b.Format === "EPUB"
        ? t("Alinea", "Paragraph")
        : t("Regel", "Line");
  for (let index = 0; index < parts.text.length; index++) {
    const text = parts.text[index];
    if (!text) continue;
    readable = true;
    const i = parts.lower[index].indexOf(key);
    if (i === -1 || !key) continue;
    const a = Math.max(i - 85, 0),
      z = i + key.length + 120;
    Hits.push({
      Title: label + " " + (index + 1),
      Path: String(index + 1),
      Snippet: (a ? "…" : "") + text.slice(a, z) + (z < text.length ? "…" : ""),
    });
    if (Hits.length >= 100) break;
  }
  return { Hits, Fulltext: readable, Titles: false };
}

export async function openLoose(
  tab: Window | null,
  b: Book,
  session: string,
  position: number,
) {
  if (!tab) throw Error();
  const res = await request(session, b.ID);
  if (!res.ok) throw Error();
  if (b.Format === "PDF") {
    const url = URL.createObjectURL(await res.blob());
    tab.location.replace(url + (position ? "#page=" + position : ""));
    setTimeout(() => URL.revokeObjectURL(url), 120000);
    return;
  }
  const parts: string[] = await res.json();
  const doc = tab.document;
  doc.title = b.Title;
  const main = doc.createElement("main");
  main.style.cssText =
    "max-width:70ch;margin:3rem auto;padding:0 1rem;font:18px/1.65 system-ui;color:#222a2e;white-space:pre-wrap;overflow-wrap:anywhere";
  const title = doc.createElement("h1");
  title.textContent = b.Title;
  main.append(title);
  doc.body.replaceChildren(main);
  const before = parts.slice(0, Math.max(0, position - 1));
  const sep = b.Format === "EPUB" ? "\n\n" : "\n";
  if (before.length) main.append(before.join(sep) + sep);
  const target = doc.createElement("span");
  target.textContent = parts[Math.max(0, position - 1)] || "";
  main.append(target, sep + parts.slice(Math.max(1, position)).join(sep));
  if (position) {
    target.style.background = "#ffe6aa";
    target.scrollIntoView({ block: "start" });
  }
}

// Render only the cited page, on demand, using the offline PDF worker.
export async function pagePreview(
  session: string,
  id: string,
  n: number,
  signal: AbortSignal,
) {
  const res = await request(session, id, signal);
  if (!res.ok) throw Error();
  const pdf = await import("pdfjs-dist");
  pdf.GlobalWorkerOptions.workerSrc = worker;
  const task = pdf.getDocument({
    data: await res.arrayBuffer(),
    isEvalSupported: false,
    useWorkerFetch: false,
    disableFontFace: true,
  });
  try {
    const doc = await task.promise;
    const page = await doc.getPage(n);
    signal.throwIfAborted();
    const base = page.getViewport({ scale: 1 });
    const viewport = page.getViewport({
      scale: 1000 / Math.max(base.width, base.height),
    });
    const canvas = document.createElement("canvas");
    canvas.width = viewport.width;
    canvas.height = viewport.height;
    await page.render({ canvas, viewport }).promise;
    return canvas.toDataURL("image/jpeg", 0.85);
  } finally {
    await task.destroy();
  }
}

export async function readPDF(data: ArrayBuffer, signal: AbortSignal) {
  const pdf = await import("pdfjs-dist");
  pdf.GlobalWorkerOptions.workerSrc = worker;
  signal.throwIfAborted();
  const task = pdf.getDocument({
    data,
    isEvalSupported: false,
    useWorkerFetch: false,
    disableFontFace: true,
  });
  const out: string[] = [];
  try {
    const doc = await task.promise;
    if (doc.numPages > 10000) throw Error();
    let size = 0;
    for (let n = 1; n <= doc.numPages; n++) {
      signal.throwIfAborted();
      const page = await doc.getPage(n);
      const content = await page.getTextContent();
      const text = content.items
        .map((i) => ("str" in i ? i.str + (i.hasEOL ? "\n" : "") : ""))
        .join("");
      size += text.length;
      if (size > 32 * 1024 * 1024) throw Error();
      out.push(text);
      page.cleanup();
    }
  } finally {
    await task.destroy();
  }
  return out;
}
