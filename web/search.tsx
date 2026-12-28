import { Assistant } from "./ai";
import { DocumentIndex, searchDocument } from "./document-search";
import { useEffect, useRef, useState } from "preact/hooks";
import type { Book } from "./wiki";
import "./search.css";

type Hit = { Title: string; Path: string; Snippet: string };
type Result = {
  Next?: number;
  Loading?: boolean;
  PageError?: boolean;
  Hits: Hit[];
  Fulltext: boolean;
  Titles: boolean;
};
type Props = {
  packages: Book[];
  books: Book[];
  session: string;
  reader: boolean;
  ready: boolean;
  busy: boolean;
  txt: (nl: string, en: string) => string;
  open: (id: string, path?: string) => void;
  info: (b: Book) => string;
};
function fragment(text: string, query: string) {
  const at = text.toLowerCase().indexOf(query.toLowerCase());
  if (at < 0) return text;
  return (
    <>
      {text.slice(0, at)}
      <mark>{text.slice(at, at + query.length)}</mark>
      {text.slice(at + query.length)}
    </>
  );
}
export function Search({
  packages,
  books,
  session,
  reader,
  ready,
  busy,
  txt,
  open,
  info,
}: Props) {
  const [scope, filter] = useState("");
  const [input, setInput] = useState(""),
    [query, submit] = useState(""),
    [results, update] = useState<Record<string, Result | null>>({}),
    [counts, expand] = useState<Record<string, number>>({});
  const [visible, show] = useState(20);
  const [index] = useState(() => new DocumentIndex());
  const controller = useRef<AbortController | null>(null);
  const fingerprint = JSON.stringify(books.map((b) => b.ID));
  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    index.prune(new Set(books.map((b) => b.ID)));
    if (query) search(query);
  }, [fingerprint, reader, scope]);
  function priority(b: Book) {
    if (b.Category === "wikipedia" || b.Name.startsWith("wikipedia_")) return 0;
    if (/gutenberg/i.test(b.Name + " " + b.Title)) return 2;
    return 1;
  }
  const currentBooks = scope ? books.filter((b) => b.ID === scope) : books;
  const archives = currentBooks
    .filter((b) =>
      b.Format ? ["PDF", "EPUB", "TXT"].includes(b.Format) : reader,
    )
    .sort((a, b) => priority(a) - priority(b));
  function search(value: string, retry = false) {
    controller.current?.abort();
    const c = new AbortController();
    controller.current = c;
    const q = value.trim();
    submit(q);
    if (retry)
      update((old) =>
        Object.fromEntries(
          Object.entries(old)
            .filter(([, r]) => r !== null)
            .map(([id, r]) => [id, { ...r!, Loading: false }]),
        ),
      );
    else {
      update({});
      expand({});
      show(20);
    }
    if (!q) return;
    const pending = retry
      ? archives.filter((b) => results[b.ID] === null)
      : [...archives];
    async function worker(pending: Book[]) {
      let batch: Record<string, Result | null> = {};
      let last = performance.now();
      let cursor = 0;
      while (cursor < pending.length && !c.signal.aborted) {
        const b = pending[cursor++];
        let result: Result | null = null;
        try {
          if (b.Format)
            result = await searchDocument(index, b, q, session, c.signal, txt);
          else {
            const r = await fetch("/api/wiki/search", {
              method: "POST",
              headers: { "X-Session": session },
              body: JSON.stringify({ ID: b.ID, Query: q }),
              signal: c.signal,
            });
            if (r.ok) result = await r.json();
          }
        } catch {}
        if (c.signal.aborted) return;
        batch[b.ID] = result;
        if (
          cursor === pending.length ||
          performance.now() - last > 45 ||
          !b.Format
        ) {
          const ready = batch;
          batch = {};
          update((old) => ({ ...old, ...ready }));
          if (cursor < pending.length && b.Format)
            await new Promise((resolve) => setTimeout(resolve, 0));
          last = performance.now();
        }
      }
    }
    const zims = pending.filter((b) => !b.Format);
    void worker(zims);
    void worker(zims);
    const small = (b: Book) =>
      b.Format === "TXT" && b.Size <= 65536 && b.ID.startsWith("loose:");
    const texts = pending.filter(small);
    async function batches() {
      for (let pos = 0; pos < texts.length && !c.signal.aborted; pos += 64) {
        const group = texts.slice(pos, pos + 64);
        try {
          await index.prefetch(
            group.filter((b) => !index.has(b.ID)),
            session,
            c.signal,
          );
        } catch {
          /* Retry individually. */
        }
        await worker(group);
      }
    }
    void batches();
    const light = pending.filter(
      (b) => b.Format && b.Format !== "PDF" && !small(b),
    );
    void worker(light.filter((_, i) => i % 2 === 0));
    void worker(light.filter((_, i) => i % 2 === 1));
    void worker(pending.filter((b) => b.Format === "PDF"));
  }
  async function nextPage(id: string, r: Result) {
    const c = controller.current;
    if (!c || !r.Next || r.Loading) return;
    update((old) => ({
      ...old,
      [id]: { ...r, Loading: true, PageError: false },
    }));
    try {
      const res = await fetch("/api/wiki/search", {
        method: "POST",
        headers: { "X-Session": session },
        body: JSON.stringify({ ID: id, Query: query, Start: r.Next }),
        signal: c.signal,
      });
      if (!res.ok) throw Error();
      const page: Result = await res.json();
      if (c.signal.aborted) return;
      const seen = new Set(r.Hits.map((h) => h.Path));
      const Hits = [...r.Hits, ...page.Hits.filter((h) => !seen.has(h.Path))];
      update((old) => ({ ...old, [id]: { ...page, Hits } }));
      expand((old) => ({ ...old, [id]: r.Hits.length + 5 }));
    } catch {
      if (!c.signal.aborted)
        update((old) => ({ ...old, [id]: { ...r, PageError: true } }));
    }
  }
  const metadata = currentBooks.filter((b) =>
    [b.Title, b.Publisher, b.Name, b.File, info(b)]
      .join(" ")
      .toLowerCase()
      .includes(query.toLowerCase()),
  );
  const complete = Object.keys(results).length;
  const running = complete < archives.length;
  const failed = archives.filter((b) => results[b.ID] === null);
  const limited = archives.filter(
    (b) => results[b.ID] && !results[b.ID]?.Fulltext,
  );
  const term = query.toLowerCase();
  function relevance(b: Book) {
    if (b.Format) return 3;
    const hits = results[b.ID]?.Hits || [];
    if (hits.some((h) => h.Title.toLowerCase() === term)) return 0;
    if (hits.some((h) => h.Title.toLowerCase().startsWith(term))) return 1;
    if (hits.some((h) => h.Title.toLowerCase().includes(term))) return 2;
    return 3;
  }
  const matches = archives
    .filter((b) => results[b.ID]?.Hits.length)
    .sort((a, b) => relevance(a) - relevance(b) || priority(a) - priority(b));
  const title = txt("Wat zoek je?", "What are you looking for?");
  return (
    <Assistant
      session={session}
      packages={packages}
      books={books}
      index={index}
      reader={reader}
      open={open}
      t={txt}
      input={input}
      setInput={setInput}
      classic={search}
      scope={scope}
      filter={filter}
    >
      {(discuss, eligible) => (
        <div class={query ? "finder queried" : "finder"}>
          <h1>{query ? txt("Zoekresultaten", "Search results") : title}</h1>
          <form
            role="search"
            onSubmit={(e) => {
              e.preventDefault();
              search(input);
            }}
          >
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <circle cx="10" cy="10" r="7" />
              <path d="M15 15L21 21" />
            </svg>
            <input
              type="search"
              aria-label={txt("Zoek op deze schijf", "Search this drive")}
              placeholder={txt("Zoek in je bestanden…", "Search your files…")}
              required
              maxLength={200}
              disabled={!ready || !books.length}
              value={input}
              onInput={(e) => {
                setInput(e.currentTarget.value);
                if (!e.currentTarget.value) search("");
              }}
            />
            <button
              class="switch"
              aria-label={txt("Zoeken", "Search")}
              disabled={!ready || !books.length}
            >
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <path d="M4 12H20M13 5L20 12L13 19" />
              </svg>
            </button>
          </form>
          {!query && ready && !!books.length && (
            <p class="scope">
              {txt(
                "Zoek in titels en in de tekst van ZIM-, PDF-, EPUB- en TXT-bestanden.",
                "Search titles and text in ZIM, PDF, EPUB and TXT files.",
              )}
            </p>
          )}
          {query && (
            <>
              <p role="status">
                {running
                  ? txt("Bestanden doorzoeken", "Searching files") +
                    " · " +
                    complete +
                    " / " +
                    archives.length
                  : !failed.length && !matches.length && !metadata.length
                    ? txt("Geen lokale resultaten.", "No local results.")
                    : txt("Resultaten voor", "Results for") +
                      " “" +
                      query +
                      "”"}
              </p>
              {running &&
                archives.some(
                  (b) => b.Format === "PDF" && results[b.ID] === undefined,
                ) && (
                  <p class="scope">
                    {txt(
                      "PDF’s worden lokaal doorzocht. De eerste keer kan dit langer duren.",
                      "Searching PDFs locally. The first search may take longer.",
                    )}
                  </p>
                )}
              {!reader && books.some((b) => !b.Format) && (
                <p class="scope">
                  {txt(
                    "Voor ZIM-bestanden zijn alleen titels beschikbaar zonder de lezer.",
                    "Only ZIM titles are available without the reader.",
                  )}
                </p>
              )}
              {metadata.length > 0 && (
                <div class="hit-group">
                  <h2>{txt("Bestanden", "Files")}</h2>
                  {metadata.slice(0, visible).map((b) => (
                    <button
                      key={b.ID}
                      class="hit"
                      disabled={busy || (!reader && !b.Format)}
                      onClick={() => open(b.ID)}
                    >
                      <strong>{b.Title}</strong>
                      <small>{info(b)}</small>
                    </button>
                  ))}
                </div>
              )}
              {matches.slice(0, visible).map((b) => {
                const r = results[b.ID]!,
                  n = counts[b.ID] || 5;
                return (
                  <div class="hit-group" key={b.ID} data-archive={b.Name}>
                    <h2>{b.Title}</h2>
                    <small>{info(b)}</small>
                    {r.Hits.slice(0, n).map((h) => (
                      <div key={h.Path}>
                        <button
                          class="hit"
                          key={h.Path}
                          disabled={busy}
                          onClick={() => open(b.ID, h.Path)}
                        >
                          <strong>{h.Title}</strong>
                          {h.Snippet && (
                            <span>{fragment(h.Snippet, query)}</span>
                          )}
                        </button>
                        {discuss && eligible?.some((x) => x.ID === b.ID) && (
                          <button
                            class="library-link"
                            disabled={busy}
                            onClick={() => discuss(b, h)}
                          >
                            {txt(
                              "Vraag AI over dit resultaat",
                              "Ask AI about this result",
                            )}
                          </button>
                        )}
                      </div>
                    ))}
                    {b.Format && r.Hits.length === 100 && (
                      <small>
                        {txt("Eerste 100 vindplaatsen", "First 100 matches")}
                      </small>
                    )}
                    {r.Hits.length <= n && !!r.Next && (
                      <button
                        class="more"
                        disabled={r.Loading}
                        onClick={() => nextPage(b.ID, r)}
                      >
                        {r.Loading
                          ? txt("Laden…", "Loading…")
                          : r.PageError
                            ? txt("Opnieuw proberen", "Retry")
                            : txt("Meer tonen", "Show more")}
                      </button>
                    )}
                    {r.Hits.length > n && (
                      <button
                        class="more"
                        onClick={() => expand({ ...counts, [b.ID]: n + 5 })}
                      >
                        {txt("Meer tonen", "Show more")}
                      </button>
                    )}
                  </div>
                );
              })}
              {(matches.length > visible || metadata.length > visible) && (
                <button class="more" onClick={() => show((n) => n + 20)}>
                  {txt("Meer bestanden tonen", "Show more files")} ·{" "}
                  {Math.max(matches.length, metadata.length) - visible}
                </button>
              )}
              {limited.length > 0 && (
                <p class="scope">
                  {txt("Alleen titels doorzocht", "Titles only")} ·{" "}
                  {limited.map((b) => b.Title).join(", ")}
                </p>
              )}
              {failed.length > 0 && (
                <p role="alert">
                  {txt("Zoeken mislukt", "Search failed")} ·{" "}
                  {failed.map((b) => b.Title).join(", ")}{" "}
                  <button
                    disabled={running}
                    onClick={() => search(query, true)}
                  >
                    {txt("Opnieuw proberen", "Retry")}
                  </button>
                </p>
              )}
            </>
          )}
        </div>
      )}
    </Assistant>
  );
}
