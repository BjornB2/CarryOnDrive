import { useEffect, useRef, useState } from "preact/hooks";
import { translatePair as uiPair } from "./i18n";
import "./ai-library.css";

type File = {
  Name: string;
  URL: string;
  SHA256: string;
  Role: string;
  Size: number;
};
type Variant = {
  Builtin?: boolean;
  ID: string;
  Title: string;
  Platform: string;
  Compute: string;
  Format: string;
  Quantization: string;
  Parameters: string;
  Status: string;
  Warning: string;
  Integrity: string;
  Revision: string;
  Engines: string[];
  Files: File[];
  Size: number;
  PackageID: string;
  Present: boolean;
};
type Entry = {
  ID: string;
  Scope?: string;
  VariantsChecked?: boolean;
  Source: string;
  Name: string;
  Author: string;
  Type: string;
  License: string;
  Published: string;
  Modified: string;
  Languages: string[];
  Downloads: number;
  Likes: number;
  Trending: number | null;
  Variants: Variant[] | null;
  Card: string;
  Description: string;
};
type Page = {
  Entries: Entry[];
  At: string;
  Next: string;
  Warning: string;
  Cached: boolean;
};
type Plan = {
  Files: {
    Name: string;
    Path: string;
    Integrity: string;
    Size: number;
    Download: number;
  }[];
  Bytes: number;
  Download: number;
  Workspace: number;
  Peak: number;
  Warnings: string[];
};
const platforms = [
  "Windows x64",
  "Windows ARM64",
  "macOS Apple Silicon",
  "macOS Intel",
  "Linux x64",
  "Linux ARM64",
];
const engines = [
  "llama.cpp",
  "KoboldCpp",
  "whisper.cpp",
  "Piper",
  "Sherpa-ONNX",
];
const sources = [
  ["huggingface", "Hugging Face (GGUF)"],
  ["whisper", "Whisper"],
  ["piper", "Piper voices"],
  ["sherpa", "Sherpa-ONNX"],
];
// Keep selections independent of paging, filters, source and engine/model tabs.
type Pick = { row: Entry; v: Variant };
export function AILibrary({
  session,
  locale,
  offline,
  free,
  writable,
  installedOnly,
  active,
  tab,
  onQueued,
  showQueue,
}: {
  session: string;
  locale: string;
  offline: boolean;
  free: number;
  writable: boolean;
  installedOnly: boolean;
  active: boolean;
  tab: "engines" | "models";
  onQueued: () => void;
  showQueue: () => void;
}) {
  const t = (nl: string, en: string) => uiPair(locale, nl, en);
  const [source, setSource] = useState("huggingface"),
    [query, setQuery] = useState(""),
    [order, setOrder] = useState("downloads");
  const [page, setPage] = useState<Page>(),
    [busy, setBusy] = useState(false),
    [loading, setLoading] = useState(false),
    [searched, setSearched] = useState(""),
    [error, setError] = useState(""),
    [message, setMessage] = useState("");
  const [selected, setSelected] = useState<Record<string, Pick>>({}),
    [expanded, setExpanded] = useState<Record<string, boolean>>({}),
    [inspecting, setInspecting] = useState("");
  const [filters, setFilters] = useState<Record<string, string>>({}),
    [more, setMore] = useState(false),
    [plan, setPlan] = useState<Plan>(),
    [confirm, setConfirm] = useState(false);
  const [card, setCard] = useState<Entry>(),
    [reviewing, setReviewing] = useState(false),
    [removing, setRemoving] = useState<string[]>([]);
  const dialog = useRef<HTMLDialogElement>(null),
    generation = useRef(0),
    loadController = useRef<AbortController | null>(null),
    submittedQuery = useRef("");
  const fmt = new Intl.NumberFormat(locale, { maximumFractionDigits: 2 });
  const size = (n: number) =>
    fmt.format(n / (n >= 1e9 ? 1e9 : 1e6)) + (n >= 1e9 ? " GB" : " MB");
  const key = (r: Entry) => r.Source + ":" + r.ID + ":" + (r.Scope || "");
  const typeName = (value: string) =>
    value
      .split("+")
      .map(
        (v) =>
          (
            ({
              llm: t("Taalmodel", "Language model"),
              asr: t("Spraakherkenning", "Speech recognition"),
              tts: t("Tekst-naar-spraak", "Text to speech"),
            }) as Record<string, string>
          )[v] || v,
      )
      .join(" + ");
  const sourceName = (value: string) =>
    (
      ({
        builtin: t("Ingebouwde AI", "Built-in AI"),
        engines: "GitHub",
        huggingface: "Hugging Face",
        sherpa: "Sherpa-ONNX",
        piper: "Piper",
      }) as Record<string, string>
    )[value] || value;
  const api = async (
    action: string,
    data: Record<string, unknown> = {},
    signal?: AbortSignal,
  ) => {
    const res = await fetch("/api/ai-library", {
      method: "POST",
      headers: { "X-Session": session, "Content-Type": "application/json" },
      body: JSON.stringify({ Action: action, ...data }),
      signal,
    });
    if (!res.ok)
      throw Error(
        (await res.text()).slice(0, 400) ||
          t("De bewerking is mislukt.", "The operation failed."),
      );
    return res.json();
  };
  async function load(cursor = "", signal?: AbortSignal) {
    loadController.current?.abort();
    const controller = new AbortController();
    loadController.current = controller;
    const abort = () => controller.abort();
    if (signal?.aborted) controller.abort();
    else signal?.addEventListener("abort", abort, { once: true });
    const gen = ++generation.current;
    const searchTerm = cursor ? submittedQuery.current : query;
    if (!cursor) {
      submittedQuery.current = searchTerm;
      setSearched(searchTerm);
      setPage(undefined);
    }
    setLoading(true);
    setError("");
    let aggregate: Page | undefined = cursor ? page : undefined;
    const target = cursor ? countVisible(aggregate?.Entries || []) + 24 : 24;
    let next = cursor;
    const visited = new Set<string>();
    try {
      for (let scanned = 0; scanned < 6; scanned++) {
        if (controller.signal.aborted) break;
        if (visited.has(next)) break;
        visited.add(next);
        const result: Page = await api(
          "search",
          {
            Source: tab === "engines" ? "engines" : source,
            Search: searchTerm,
            Sort: order,
            Cursor: next,
          },
          controller.signal,
        );
        if (gen !== generation.current || controller.signal.aborted) return;
        aggregate = {
          ...result,
          Entries: [
            ...new Map(
              [...(aggregate?.Entries || []), ...(result.Entries || [])].map(
                (r) => [key(r), r],
              ),
            ).values(),
          ],
        };
        setPage(aggregate);
        next = result.Next;
        if (
          tab !== "models" ||
          source !== "huggingface" ||
          !next ||
          result.Cached ||
          offline ||
          countVisible(aggregate.Entries) >= target
        )
          break;
      }
    } catch (e) {
      if (!controller.signal.aborted && gen === generation.current)
        setError(String(e instanceof Error ? e.message : e));
    } finally {
      signal?.removeEventListener("abort", abort);
      if (gen === generation.current) setLoading(false);
    }
  }
  useEffect(() => {
    if (!active) {
      loadController.current?.abort();
      setLoading(false);
      setBusy(false);
      return;
    }
    const abort = new AbortController();
    if (installedOnly) {
      setLoading(false);
      setBusy(true);
      setError("");
      api("installed", {}, abort.signal)
        .then((p) => {
          if (!abort.signal.aborted) setPage(p);
        })
        .catch((e) => {
          if (!abort.signal.aborted) setError(String(e));
        })
        .finally(() => {
          if (!abort.signal.aborted) setBusy(false);
        });
    } else {
      setBusy(false);
      setPage(undefined);
      void load("", abort.signal);
    }
    return () => {
      abort.abort();
      loadController.current?.abort();
      generation.current++;
    };
  }, [tab, source, order, offline, installedOnly, active]);
  useEffect(() => {
    if (reviewing || card) {
      dialog.current?.showModal();
    } else dialog.current?.close();
  }, [reviewing, card]);
  const setFilter = (name: string, value: string) =>
    setFilters((f) => ({ ...f, [name]: value }));
  const select = (
    name: string,
    label: string,
    options: (string | string[])[],
  ) => (
    <label>
      {label}
      <select
        aria-label={label}
        value={filters[name] || ""}
        onChange={(e) => setFilter(name, e.currentTarget.value)}
      >
        <option value="">{t("Alle", "All")}</option>
        {options.map((x) => {
          const [v, label] = Array.isArray(x) ? x : [x, x];
          return <option value={v}>{label}</option>;
        })}
      </select>
    </label>
  );
  const status = (v: Variant) =>
    v.Status === "complete"
      ? t("Compleet", "Complete")
      : v.Status === "incomplete"
        ? t("Onvolledig · geblokkeerd", "Incomplete · blocked")
        : t("Onzeker", "Uncertain");
  const toggle = (r: Entry, v: Variant) =>
    setSelected((old) => {
      const next = { ...old };
      if (next[v.PackageID]) delete next[v.PackageID];
      else next[v.PackageID] = { row: r, v };
      return next;
    });
  async function inspect(r: Entry) {
    const k = key(r);
    setExpanded((x) => ({ ...x, [k]: !x[k] }));
    if (
      r.Variants?.length ||
      r.VariantsChecked ||
      expanded[k] ||
      r.Source === "engines"
    )
      return;
    setInspecting(k);
    setError("");
    try {
      const entry: Entry = await api("inspect", { Source: r.Source, ID: r.ID });
      setExpanded((old) => ({ ...old, [k]: false, [key(entry)]: true }));
      setPage((p) =>
        p
          ? { ...p, Entries: p.Entries.map((x) => (key(x) === k ? entry : x)) }
          : p,
      );
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    } finally {
      setInspecting("");
    }
  }
  async function review() {
    setBusy(true);
    setError("");
    try {
      setRemoving([]);
      setPlan(await api("plan", { IDs: Object.keys(selected) }));
      setConfirm(false);
      setReviewing(true);
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }
  async function enqueue() {
    setError("");
    setBusy(true);
    try {
      await api("enqueue", { IDs: Object.keys(selected), Confirm: confirm });
      setSelected({});
      setReviewing(false);
      onQueued();
      setMessage(
        t(
          "Toegevoegd aan de bestaande downloadwachtrij. Voortgang, pauzeren en hervatten staan boven deze catalogus.",
          "Added to the existing download queue. Progress, pause and resume are above this catalogue.",
        ),
      );
    } catch (e) {
      setError(String(e instanceof Error ? e.message : e));
    } finally {
      setBusy(false);
    }
  }
  function filterRows(rows: Entry[]) {
    let entries = rows
      .filter(
        (r) =>
          !installedOnly ||
          (tab === "engines"
            ? r.Source === "engines"
            : r.Source !== "engines" &&
              r.Variants?.some((v) => v.Format !== "MLX")),
      )
      .filter(
        (r) =>
          !(installedOnly || tab === "engines") ||
          !query ||
          (r.Name + " " + r.Author).toLowerCase().includes(query.toLowerCase()),
      )
      .filter((r) => !filters.type || r.Type.split("+").includes(filters.type));
    entries = entries.filter(
      (r) =>
        !filters.license ||
        r.License.toLowerCase().includes(filters.license.toLowerCase()),
    );
    entries = entries.filter(
      (r) =>
        !filters.language ||
        r.Languages?.some((x) =>
          x.toLowerCase().includes(filters.language.toLowerCase()),
        ),
    );
    return entries;
  }
  function visible(v: Variant) {
    return (
      (tab !== "engines" ||
        !filters.platform ||
        v.Platform === filters.platform ||
        (v.Platform === "macOS Universal" &&
          filters.platform.startsWith("macOS"))) &&
      (tab === "engines" ||
        !filters.engine ||
        v.Engines?.includes(filters.engine)) &&
      (tab !== "engines" ||
        !filters.compute ||
        v.Compute === filters.compute) &&
      (!filters.format || v.Format === filters.format) &&
      (!filters.quant ||
        v.Quantization.toLowerCase().includes(filters.quant.toLowerCase())) &&
      (!filters.params ||
        v.Parameters.toLowerCase().includes(filters.params.toLowerCase())) &&
      (!filters.min || v.Size >= +filters.min * 1e6) &&
      (!filters.max || v.Size <= +filters.max * 1e6) &&
      (!filters.local || (filters.local === "present") === v.Present) &&
      (v.Status === "complete" ||
        filters.status === "all" ||
        filters.status === v.Status)
    );
  }
  function countVisible(rows: Entry[]) {
    return filterRows(rows).filter(
      (r) =>
        r.Variants?.some(visible) ||
        (!r.VariantsChecked && !r.Variants?.length),
    ).length;
  }
  let entries = filterRows(page?.Entries || []);
  if (order === "name")
    entries = [...entries].sort((a, b) => a.Name.localeCompare(b.Name));
  if (order === "small" || order === "large")
    entries = [...entries].sort(
      (a, b) =>
        (order === "small" ? 1 : -1) *
        (Math.min(...(a.Variants || []).map((v) => v.Size)) -
          Math.min(...(b.Variants || []).map((v) => v.Size))),
    );
  const choices = Object.values(selected);
  return (
    <section
      class="ai-library"
      aria-label={t("AI-softwarebibliotheek", "AI software library")}
    >
      <p>
        {tab === "engines"
          ? t(
              "Download AI-programma’s om ze later zonder internet op een computer te installeren. Kies alle platformen tegelijk of vink losse varianten aan.",
              "Download AI programs to install on a computer later without internet. Select all platforms together or choose individual variants.",
            )
          : t(
              "Download losse modellen voor AI-programma’s: taal, spraakherkenning en tekst-naar-spraak. Bij elk model staat welke engine het kan gebruiken.",
              "Download separate models for AI programs: language, speech recognition and text to speech. Each model lists compatible engines.",
            )}
      </p>
      <form
        class="wk-controls software-controls"
        onSubmit={(e) => {
          e.preventDefault();
          if (!installedOnly) void load();
        }}
      >
        {tab === "models" && !installedOnly && (
          <label>
            {t("Bron", "Source")}
            <select
              aria-label={t("Bron", "Source")}
              value={source}
              onChange={(e) => {
                setSource(e.currentTarget.value);
                setPage(undefined);
              }}
            >
              {sources.map(([v, label]) => (
                <option value={v}>{label}</option>
              ))}
            </select>
          </label>
        )}
        <label>
          {t("Zoeken", "Search")}
          <input
            type="search"
            value={query}
            placeholder={t("Naam of ontwikkelaar", "Name or developer")}
            onInput={(e) => setQuery(e.currentTarget.value)}
          />
        </label>
        {select("type", t("Type", "Type"), [
          ["llm", t("Taalmodel", "Language model")],
          ["asr", t("Spraakherkenning", "Speech recognition")],
          ["tts", t("Tekst-naar-spraak", "Text to speech")],
        ])}
        {tab === "engines"
          ? select("platform", t("Platform", "Platform"), platforms)
          : select(
              "engine",
              t("Geschikt voor engine", "Compatible engine"),
              engines,
            )}
        {tab !== "engines" && (
          <label>
            {t("Sorteren", "Sort")}
            <select
              aria-label={t("Sorteren", "Sort")}
              value={order}
              onChange={(e) => setOrder(e.currentTarget.value)}
            >
              {[
                ["trending", "Trending"],
                ["downloads", t("Meest gedownload", "Most downloaded")],
                ["likes", "Likes"],
                ["published", t("Publicatiedatum", "Publication date")],
                ["modified", t("Wijzigingsdatum", "Modified date")],
                ["small", t("Kleinste eerst", "Smallest first")],
                ["large", t("Grootste eerst", "Largest first")],
                ["name", t("Naam", "Name")],
              ].map(([v, label]) => (
                <option value={v}>{label}</option>
              ))}
            </select>
          </label>
        )}
        <button type="submit" disabled={busy || installedOnly}>
          {t("Zoeken / verversen", "Search / refresh")}
        </button>
        <button
          type="button"
          aria-expanded={more}
          onClick={() => setMore(!more)}
        >
          {t("Meer filters", "More filters")}
        </button>
      </form>
      {more && (
        <div class="wk-controls software-controls ai-extra">
          {select("status", t("Volledigheid", "Completeness"), [
            [
              "all",
              t(
                "Ook onzeker en onvolledig",
                "Include uncertain and incomplete",
              ),
            ],
            ["uncertain", t("Ook onzeker", "Include uncertain")],
            ["incomplete", t("Ook onvolledig", "Include incomplete")],
          ])}
          {tab === "engines" ? (
            select("compute", t("Rekenvariant", "Compute variant"), [
              "CPU",
              "CUDA",
              "VULKAN",
              "Metal",
              "NOCUDA",
              "OLDPC",
            ])
          ) : (
            <>
              {select("format", t("Formaat", "Format"), [
                "GGUF",
                "GGML",
                "ONNX",
              ])}
              {[
                ["language", t("Taalcode", "Language code")],
                ["params", t("Parameters", "Parameters")],
                ["quant", t("Quantisatie", "Quantization")],
              ].map(([v, label]) => (
                <label>
                  {label}
                  <input
                    value={filters[v] || ""}
                    onInput={(e) => setFilter(v, e.currentTarget.value)}
                  />
                </label>
              ))}
            </>
          )}
          <label>
            {t("Licentie", "License")}
            <input
              value={filters.license || ""}
              onInput={(e) => setFilter("license", e.currentTarget.value)}
            />
          </label>
          {[
            ["min", t("Minimaal MB", "Minimum MB")],
            ["max", t("Maximaal MB", "Maximum MB")],
          ].map(([v, label]) => (
            <label>
              {label}
              <input
                type="number"
                min="0"
                value={filters[v] || ""}
                onInput={(e) => setFilter(v, e.currentTarget.value)}
              />
            </label>
          ))}
          <button onClick={() => setFilters({})}>
            {t("Filters wissen", "Clear filters")}
          </button>
        </div>
      )}
      <p class="wk-meta">
        {t(
          "Standaard alleen complete varianten. Ondersteuning is gebaseerd op documentatie.",
          "Complete variants by default. Support is based on documentation.",
        )}{" "}
        {page?.At && new Date(page.At).getFullYear() > 2000 && (
          <>
            {t("Catalogus", "Catalogue")}:{" "}
            {new Date(page.At).toLocaleString(locale)}.
          </>
        )}{" "}
        {page?.Cached &&
          t("Bewaarde resultaten · offline", "Cached results · offline")}
      </p>
      {tab !== "engines" && (
        <p class="wk-meta">
          {t(
            "Trending en populariteit volgen de bron. Grootte, naam en afgeleide filters gelden voor de geladen resultaten. Ontbrekende scores zijn onbekend.",
            "Trending and popularity follow the source. Size, name and derived filters apply to loaded results. Missing scores are unknown.",
          )}
        </p>
      )}
      {(error || page?.Warning) && (
        <p role="alert" class="ai-library-warning">
          {error || page?.Warning}
        </p>
      )}
      {message && (
        <p role="status">
          {message}{" "}
          <button type="button" onClick={showQueue}>
            {t("Bekijk wachtrij", "View queue")}
          </button>
        </p>
      )}
      {loading && (
        <p role="status">
          {t("Passende modellen laden…", "Loading matching models…")}{" "}
          {countVisible(page?.Entries || [])} {t("gevonden", "found")}
        </p>
      )}
      {tab === "models" && source === "huggingface" && (
        <p class="wk-meta">
          {searched
            ? t("Zoekresultaten voor: ", "Search results for: ") + searched
            : t(
                "Populaire modellen uit de volledige broncatalogus.",
                "Popular models from the full source catalogue.",
              )}{" "}
          {t(
            "Een nieuwe zoekopdracht doorzoekt de bron, niet alleen deze lijst.",
            "A new search queries the source, not just this list.",
          )}
        </p>
      )}
      <div aria-busy={loading}>
        {entries.map((r) => {
          const k = key(r),
            vs = (r.Variants || []).filter(visible),
            unknown =
              !r.Variants?.length &&
              !r.VariantsChecked &&
              r.Source !== "engines",
            allPlatforms = (r.Variants || []).filter(
              (v) => v.Status === "complete" && v.PackageID,
            ),
            downloadable = allPlatforms.filter((v) => !v.Present),
            allSelected =
              allPlatforms.length > 0 &&
              allPlatforms.every((v) => v.Present || !!selected[v.PackageID]),
            someSelected = allPlatforms.some(
              (v) => v.Present || !!selected[v.PackageID],
            );
          if (
            !vs.length &&
            !expanded[k] &&
            (r.Variants?.length || (r.VariantsChecked && tab !== "engines"))
          )
            return null;
          return (
            <div class="ai-library-row" key={k}>
              <button
                class="ai-library-summary"
                aria-expanded={!!expanded[k]}
                onClick={() => void inspect(r)}
              >
                <svg
                  width="20"
                  height="20"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2"
                  aria-hidden="true"
                >
                  <path d={expanded[k] ? "m6 9 6 6 6-6" : "m9 6 6 6-6 6"} />
                </svg>
                <span>
                  <b>{r.Name}</b>
                  <small>
                    {r.Author} · {typeName(r.Type)} ·{" "}
                    {r.License || t("Licentie onbekend", "License unknown")}
                  </small>
                </span>
                <span>
                  {unknown
                    ? t("Varianten controleren", "Inspect variants")
                    : vs.length + " " + t("varianten", "variants")}
                  <small>{sourceName(r.Source)}</small>
                  {tab !== "engines" && r.Downloads > 0 && (
                    <small>
                      {fmt.format(r.Downloads)} downloads ·{" "}
                      {fmt.format(r.Likes || 0)} likes
                    </small>
                  )}
                </span>
              </button>
              {tab === "engines" && allPlatforms.length > 0 && (
                <label class="ai-library-all-platforms">
                  <input
                    type="checkbox"
                    aria-label={
                      t(
                        "Alle platformen selecteren voor ",
                        "Select all platforms for ",
                      ) + r.Name
                    }
                    checked={allSelected}
                    ref={(el) => {
                      if (el) el.indeterminate = someSelected && !allSelected;
                    }}
                    disabled={!writable || busy || downloadable.length === 0}
                    onChange={() =>
                      setSelected((old) => {
                        const next = { ...old };
                        for (const v of downloadable) {
                          if (allSelected) delete next[v.PackageID];
                          else next[v.PackageID] = { row: r, v };
                        }
                        return next;
                      })
                    }
                  />
                  <span>
                    <b>
                      {t("Alle platformen selecteren", "Select all platforms")}
                    </b>
                    <small>
                      {allPlatforms.length}{" "}
                      {t(
                        "complete varianten · inclusief platformen buiten je filters",
                        "complete variants · including platforms outside your filters",
                      )}
                    </small>
                  </span>
                </label>
              )}
              {expanded[k] && (
                <div class="ai-library-variants">
                  {inspecting === k && (
                    <p role="status">
                      {t(
                        "Bestanden en volledigheid controleren…",
                        "Checking files and completeness…",
                      )}
                    </p>
                  )}
                  {r.Description && <p>{r.Description}</p>}
                  {!unknown &&
                    vs.map((v) => (
                      <label
                        class="ai-library-variant"
                        key={v.PackageID || v.ID}
                      >
                        <input
                          type="checkbox"
                          checked={!!selected[v.PackageID] || v.Present}
                          disabled={
                            !v.PackageID ||
                            v.Present ||
                            v.Status === "incomplete" ||
                            !writable
                          }
                          onChange={() => toggle(r, v)}
                        />
                        <span>
                          <b>
                            {v.Platform && v.Platform + " · "}
                            {v.Title}
                          </b>
                          <small>
                            {v.Engines?.join(" · ")} · {v.Revision}
                          </small>
                          {v.Builtin && (
                            <small>
                              {t(
                                "Ook bruikbaar in CarryOnDrive",
                                "Also usable in CarryOnDrive",
                              )}
                            </small>
                          )}
                          <small
                            class={
                              v.Status === "complete"
                                ? ""
                                : "ai-library-warning"
                            }
                          >
                            {v.Present
                              ? t(
                                  "Aanwezig · gedeelde modelopslag",
                                  "Present · shared model storage",
                                )
                              : status(v)}
                            {v.Warning && " · " + v.Warning}
                          </small>
                          <small>
                            {v.Integrity === "local-sha256"
                              ? t(
                                  "Beperkt gecontroleerd: grootte en lokale SHA-256",
                                  "Limited verification: size and local SHA-256",
                                )
                              : t(
                                  "Bron-SHA-256 en bestandsgrootte",
                                  "Source SHA-256 and file size",
                                )}{" "}
                            · {v.Files?.length} {t("bestanden", "files")}
                          </small>
                        </span>
                        <span>{size(v.Size)}</span>
                      </label>
                    ))}
                  {!vs.length && inspecting !== k && !r.Description && (
                    <p>
                      {t(
                        "Geen aantoonbaar complete variant voor deze filters. Je kunt onzekere en onvolledige sets tonen via Meer filters.",
                        "No proven complete variant for these filters. Include uncertain and incomplete sets under More filters.",
                      )}
                    </p>
                  )}
                  <button onClick={() => setCard(r)}>
                    {tab === "engines"
                      ? t(
                          "Offline installatiegids",
                          "Offline installation guide",
                        )
                      : t("Modelkaart en licentie", "Model card and license")}
                  </button>
                  {installedOnly && r.Source !== "builtin" && vs.length > 0 && (
                    <button
                      disabled={!writable || busy}
                      onClick={async () => {
                        setBusy(true);
                        try {
                          const ids = vs.map((v) => v.PackageID);
                          setPlan(await api("remove", { IDs: ids }));
                          setRemoving(ids);
                          setReviewing(true);
                        } catch (e) {
                          setError(String(e));
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      {t("Pakket verwijderen…", "Remove package…")}
                    </button>
                  )}
                  {installedOnly && vs.length > 0 && (
                    <button
                      onClick={async () => {
                        setBusy(true);
                        try {
                          await api("verify", {
                            IDs: vs.map((v) => v.PackageID),
                          });
                          setMessage(
                            t(
                              "Alle bestanden opnieuw gecontroleerd.",
                              "All files reverified.",
                            ),
                          );
                        } catch (e) {
                          setError(String(e));
                        } finally {
                          setBusy(false);
                        }
                      }}
                    >
                      {t("Offline opnieuw controleren", "Reverify offline")}
                    </button>
                  )}
                </div>
              )}
            </div>
          );
        })}
      </div>
      {!busy &&
        !loading &&
        !entries.some(
          (r) =>
            (r.Variants || []).some(visible) ||
            (!r.VariantsChecked && !r.Variants?.length) ||
            r.Source === "engines",
        ) && (
          <p>
            {t(
              "Geen resultaten. Pas de filters aan of haal de catalogus online op.",
              "No results. Adjust filters or fetch the catalogue online.",
            )}
          </p>
        )}
      {page?.Next && (
        <button
          disabled={busy || loading || offline}
          onClick={() => void load(page.Next)}
        >
          {t("Meer resultaten", "More results")}
        </button>
      )}
      {!installedOnly && choices.length > 0 && (
        <div class="ai-library-selection" aria-live="polite">
          <span>
            <b>
              {choices.length} {t("gekozen", "selected")}
            </b>
            <small>
              {t(
                "Gedeelde bestanden tellen één keer mee in het downloadplan.",
                "Shared files count once in the download plan.",
              )}
            </small>
          </span>
          <button
            disabled={!choices.length || busy}
            onClick={() => setSelected({})}
          >
            {t("Wissen", "Clear")}
          </button>
          <button
            class="primary"
            disabled={!choices.length || busy || offline || !writable}
            onClick={() => void review()}
          >
            {t("Bekijk selectie", "Review selection")}
          </button>
        </div>
      )}
      <dialog
        class="wk-dialog ai-library-dialog"
        ref={dialog}
        onClose={() => {
          setReviewing(false);
          setCard(undefined);
        }}
      >
        {card ? (
          <>
            <h2>{card.Name}</h2>
            <p>
              {card.Author} ·{" "}
              {card.License || t("Licentie onbekend", "License unknown")}
            </p>
            <pre>
              {card.Card ||
                card.Description ||
                t(
                  "Nog geen modelkaart beschikbaar. Klap eerst de regel uit om de brongegevens op te halen.",
                  "No model card available yet. Expand the row to fetch source details.",
                )}
            </pre>
            <p>
              {t(
                "De modelkaart, licentiegegevens en instructies worden als veilige tekst meegenomen.",
                "Model card, license information and instructions are included as safe text.",
              )}
            </p>
          </>
        ) : (
          plan && (
            <>
              <h2>
                {removing.length
                  ? t("Pakket verwijderen", "Remove package")
                  : t("Downloadselectie", "Download selection")}
              </h2>
              {!removing.length &&
                choices.map(({ row, v }) => (
                  <div class="ai-library-plan-row">
                    <span>
                      {row.Name}
                      <small>{v.Title}</small>
                    </span>
                    <button
                      aria-label={t(
                        "Verwijderen uit selectie",
                        "Remove from selection",
                      )}
                      onClick={() => {
                        setSelected((s) => {
                          const n = { ...s };
                          delete n[v.PackageID];
                          return n;
                        });
                        setReviewing(false);
                      }}
                    >
                      {t("Verwijderen", "Remove")}
                    </button>
                  </div>
                ))}
              <dl>
                <dt>
                  {removing.length
                    ? t("Vrij te maken ruimte", "Space to release")
                    : t("Uiteindelijke bestanden", "Final files")}
                </dt>
                <dd>{size(removing.length ? plan.Download : plan.Bytes)}</dd>
                <dt>{t("Nog downloaden", "Remaining download")}</dt>
                <dd>{size(plan.Download)}</dd>
                <dt>
                  {t(
                    "Extra ruimte voor uitpakken (raming)",
                    "Extra extraction space (estimate)",
                  )}
                </dt>
                <dd>{size(plan.Workspace)}</dd>
                <dt>
                  {t(
                    "Minimaal vrij voor deze selectie",
                    "Minimum free space for this selection",
                  )}
                </dt>
                <dd>{size(plan.Peak)}</dd>
                <dt>{t("Nu vrij", "Currently free")}</dt>
                <dd>{size(free)}</dd>
              </dl>
              {removing.length > 0 && (
                <p>
                  {t(
                    "Gedeelde bestanden blijven behouden zolang andere pakketten of de ingebouwde AI ze gebruiken. De standaardmodelkeuze blijft behouden.",
                    "Shared files remain while other packages or built-in AI use them. The default model preference is preserved.",
                  )}
                </p>
              )}
              <details>
                <summary>
                  {t(
                    "Alle bestanden en afhankelijkheden",
                    "All files and dependencies",
                  )}{" "}
                  ({plan.Files.length})
                </summary>
                {plan.Files.map((f) => (
                  <p>
                    {f.Name}
                    <small>
                      {size(f.Size)} ·{" "}
                      {f.Download === 0
                        ? t("reeds aanwezig", "already present")
                        : size(f.Download)}{" "}
                      · {f.Integrity}
                    </small>
                  </p>
                ))}
              </details>
              {plan.Warnings?.length > 0 && (
                <>
                  <p class="ai-library-warning">{plan.Warnings.join(" ")}</p>
                  <label>
                    <input
                      type="checkbox"
                      checked={confirm}
                      onChange={(e) => setConfirm(e.currentTarget.checked)}
                    />
                    {t(
                      "Ik begrijp dat volledigheid of compatibiliteit onzeker is.",
                      "I understand completeness or compatibility is uncertain.",
                    )}
                  </label>
                </>
              )}
              {error && <p role="alert">{error}</p>}
              {removing.length > 0 ? (
                <button
                  class="wk-danger"
                  disabled={busy}
                  onClick={async () => {
                    setBusy(true);
                    try {
                      await api("remove", { IDs: removing, Confirm: true });
                      setReviewing(false);
                      setMessage(
                        t(
                          "Pakket verwijderd; gedeelde bestanden behouden.",
                          "Package removed; shared files retained.",
                        ),
                      );
                      setPage(await api("installed"));
                    } catch (e) {
                      setError(String(e));
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  {t("Definitief verwijderen", "Remove permanently")}
                </button>
              ) : (
                <button
                  class="primary"
                  disabled={
                    busy ||
                    free < plan.Peak ||
                    (plan.Warnings?.length > 0 && !confirm)
                  }
                  onClick={() => void enqueue()}
                >
                  {t("Toevoegen aan wachtrij", "Add to queue")} ·{" "}
                  {size(plan.Download)}
                </button>
              )}
            </>
          )
        )}
        <button onClick={() => dialog.current?.close()}>
          {t("Sluiten", "Close")}
        </button>
      </dialog>
    </section>
  );
}
