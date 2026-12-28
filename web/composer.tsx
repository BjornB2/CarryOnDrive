import {displayNames, intlLocales} from "./intl.ts";
import {translatePair as uiPair} from "./i18n.ts";
import { filesFor, ModelPicker, useModels } from "./model-picker";
import { LibraryLink } from "./library-link";
import { editionLabel } from "./i18n.ts";
import {
  useLayoutEffect,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "preact/hooks";
import type { Geography, Overview } from "./overview";
import {
  levels,
  groupsFor,
  profileSizes,
  languageRank,
  languageCodes,
  compose,
  variant,
  type Catalog,
  type Plan,
  type Book,
} from "./composition";
import "./composer.css";

export type SetupSelection = {
  plan: Plan;
  ids: string[];
  titles: string[];
  bytes: number;
  reserved: number;
  invalid: boolean;
  reader: boolean;
};
function SetupSnapshot({ selection, report }: { selection: SetupSelection; report: (selection: SetupSelection) => void }) {
  useLayoutEffect(() => report(selection), [selection.plan, selection.invalid, selection.bytes, report]);
  return null;
}
export function Composer({
  setup,
  focusThemes,
  catalog,
  installed,
  removeButton,
  geo,
  session,
  total,
  free,
  manage,
  offline,
  unavailable,
}: {
  setup?: { draft?: Plan; report: (s: SetupSelection) => void };
  focusThemes: boolean;
  catalog: Catalog;
  installed: import("./wiki").Book[];
  removeButton: (
    book: import("./wiki").Book,
  ) => import("preact").ComponentChildren;
  geo: Geography;
  session: string;
  total: number;
  free: number;
  manage: () => void;
  offline: boolean;
  unavailable: string[];
}) {
  const ai = useModels(session);
  const [aiStep, setAiStep] = useState(false);
  const steps = useRef<HTMLElement>(null);
  const pendingFocus = useRef(focusThemes);
  function openStep(next: boolean) {
    if (next === aiStep) return;
    pendingFocus.current = true;
    setAiStep(next);
  }
  useLayoutEffect(() => {
    const nav = steps.current;
    if (!pendingFocus.current || !nav) return;
    pendingFocus.current = false;
    nav
      .querySelector<HTMLButtonElement>('[aria-current="step"]')
      ?.focus({ preventScroll: true });
    nav.scrollIntoView({ block: "start" });
  });
  const locale = geo.prefs.Language;
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  const [meta, overview] = useState<Overview>(),
    [plan, set] = useState<Plan>();
  const [query, search] = useState(""),
    [browse, show] = useState(false),
    [limit, more] = useState(40);
  const [saving, status] = useState(""),
    [busy, wait] = useState(false),
    [error, fail] = useState("");
  const [removed, report] = useState<{
    name: string;
    ids: string[];
    kept: number;
  }>();
  const writes = useRef(Promise.resolve());
  async function api(route: string, body?: unknown) {
    const r = await fetch("/api/" + route, {
      method: "POST",
      headers: { "X-Session": session },
      body: body ? JSON.stringify(body) : undefined,
    });
    if (!r.ok) throw Error(await r.text());
    return r.json();
  }
  useEffect(() => {
    let alive = true;
    Promise.all([api("composition"), api("library")])
      .then(([p, m]) => {
        if (alive) {
          set(setup ? {...(setup.draft ?? p), Models: []} : p);

          overview(m);
        }
      })
      .catch(() =>
        fail(t("Selectie laden mislukt.", "Could not load selection.")),
      );
    return () => {
      alive = false;
    };
  }, [session]);
  const defaults = useMemo(
    () =>
      geo.prefs.Preferred.length
        ? geo.prefs.Preferred
        : [locale === "nl" ? "nld" : "eng"],
    [geo.prefs],
  );
  const codes = plan?.Languages ?? defaults;
  const [extra, remember] = useState<string[]>([]);
  const groups = useMemo(
    () =>
      catalog && meta && plan
        ? groupsFor(
            catalog.Books,
            geo,
            meta,
            codes,
            plan.Level,
            plan.Manual,
            plan.Levels,
          )
        : [],
    [
      catalog.Books,
      meta,
      geo.prefs,
      codes,
      plan?.Level,
      plan?.Manual,
      plan?.Levels,
    ],
  );
  const previews = useMemo(
    () =>
      catalog && meta && plan
        ? profileSizes(catalog, geo, meta, codes, plan.Manual)
        : new Map<string, number>(),
    [catalog.Books, meta, geo.prefs, codes, plan?.Manual],
  );
  if (!catalog || !plan || !meta)
    return (
      <p role="status">{error || t("Selectie laden…", "Loading selection…")}</p>
    );
  const p = plan;
  const {
    rows,
    orders,
    bytes: contentBytes,
    reserved,
  } = compose(groups, p, {
    ...catalog,
    Installed: installed,
  });
  const models = p.Models || [];
  const aiFiles = filesFor(ai, models).map((f) =>
    catalog.Books.find((b) => b.ID === f.ID),
  );
  const present = new Set(
    [...installed, ...(catalog.Queue || [])].map((b) => b.ID),
  );
  const aiOrders = aiFiles.filter((b): b is Book => !!b && !present.has(b.ID));
  const ids = [...orders.map((r) => r.book.ID), ...aiOrders.map((b) => b.ID)];
  const bytes =
    contentBytes +
    aiOrders.reduce(
      (v, b) =>
        v +
        b.Size + (b.UnpackedSize || 0) -
        (catalog.Pending?.find((x) => x.ID === b.ID)?.Received || 0),
      0,
    );
  const retained = new Set(
    rows.filter((r) => r.selected).map((r) => r.book.ID),
  );
  const leftovers = installed.filter(
    (b) => removed?.ids.includes(b.ID) && !retained.has(b.ID),
  );
  const deselection = () =>
    removed && (
      <div class="profile-result">
        <p role="status">
          <b>{removed.name}</b> · {t("Uitgevinkt", "Deselected")} ·{" "}
          {removed.ids.length - removed.kept}{" "}
          {t("uit selectie", "removed from selection")}
          {removed.kept > 0 && (
            <>
              {" "}
              · {removed.kept}{" "}
              {t(
                "blijven geselecteerd via andere profielen of eigen keuzes",
                "still selected by other profiles or manual choices",
              )}
            </>
          )}
          {catalog.Queue?.some(
            (b) => removed.ids.includes(b.ID) && !retained.has(b.ID),
          ) && (
            <>
              {" "}
              ·{" "}
              {t("De wachtrij blijft ongewijzigd.", "The queue is unchanged.")}
            </>
          )}
        </p>
        {leftovers.length > 0 && (
          <>
            <p>
              {t(
                "Deze bestanden blijven in je bibliotheek totdat je ze zelf verwijdert.",
                "These files stay in your library until you remove them.",
              )}
            </p>
            {leftovers.map((b) => (
              <div class="wk-row" key={b.ID}>
                <div>
                  <LibraryLink book={b} locale={locale}>
                    {b.Title}
                  </LibraryLink>{" "}
                  · {b.Date} · {size(b.Size)}
                </div>
                {saving === "saved" && removeButton(b)}
              </div>
            ))}
          </>
        )}
      </div>
    );
  const selected = rows.filter((r) => r.selected);
  const unknown = Object.keys(p.Manual).filter(
    (k) => p.Manual[k].Selected && !groups.some((g) => g.key === k),
  );
  const blocked = orders.some((r) =>
    unavailable.includes(r.book.Format ? r.book.Publisher || "" : "Kiwix"),
  );
  const invalid =
    (models.length > 0 && (!ai || aiFiles.some((b) => !b) || aiOrders.some(b => b.DownloadAvailable === false))) ||
    unknown.length > 0 ||
    selected.some((r) => r.missing || r.absent.length > 0);
  function sourceKey(row: (typeof rows)[number]) {
    const b = row.book;
    if (
      row.g.key.includes("/wikipedia_") &&
      row.g.key.includes("_all/") &&
      b.Name.endsWith("_top")
    )
      return "series/wikipedia/all";
    const series = /^(.+?)_[a-z]{2,3}_(all|medicine|top)$/.exec(b.Name);
    return series ? ["series", series[1], series[2]].join("/") : row.g.key;
  }
  const selectedSources = new Set(selected.map(sourceKey));
  const matches = rows
    .filter((r) =>
      browse
        ? r.g.search.includes(query.trim().toLowerCase())
        : r.selected ||
          r.reasons.length ||
          r.manual ||
          (selectedSources.has(sourceKey(r)) &&
            !/_mul_(all|medicine|top)$/.test(r.book.Name) &&
            languageRank(r.book, codes) < codes.length),
    )
    .sort(
      (a, b) =>
        (browse ? 0 : Number(b.selected) - Number(a.selected)) ||
        languageRank(a.book, codes) - languageRank(b.book, codes) ||
        a.book.Title.localeCompare(b.book.Title, locale),
    );
  const sections = new Map<string, { title: string; items: typeof matches }>();
  for (const row of matches.slice(0, browse ? limit : undefined)) {
    const b = row.book;
    const id = browse ? row.g.key : sourceKey(row);
    const section = sections.get(id) ?? {
      title: b.Title,
      items: [] as typeof matches,
    };
    section.items.push(row);
    sections.set(id, section);
  }
  for (const section of sections.values()) {
    section.items.sort(
      (a, b) => languageRank(a.book, codes) - languageRank(b.book, codes),
    );
    const name = section.items[0].book.Name;
    if (/^wikipedia_[a-z]{2,3}_all$/.test(name)) section.title = "Wikipedia";
    if (/^gutenberg_[a-z]{2,3}_all$/.test(name))
      section.title = "Project Gutenberg";
    if (name === "gutenberg_en_lcc-pr")
      section.title = t(
        "Project Gutenberg · Engelse literatuur",
        "Project Gutenberg · English literature",
      );
    if (name === "wikipedia_en-simple_all")
      section.title = t(
        "Wikipedia in eenvoudig Engels",
        "Wikipedia in Simple English",
      );
    if (/^wikipedia_[^_]+_medicine$/.test(name)) section.title = "WikiMed";
    if (
      section.items[0].g.key.includes("_all/") &&
      /^wikipedia_[^_]+_top$/.test(name)
    )
      section.title = "Wikipedia";
    else if (/^wikipedia_[^_]+_top$/.test(name))
      section.title = t("Het beste van Wikipedia", "Wikipedia highlights");
    if (/^ifixit_[^_]+_all$/.test(name)) section.title = "iFixit";
    if (/^scoutwiki.org_[^_]+_all$/.test(name)) section.title = "ScoutWiki";
    if (/^phet_[^_]+_all$/.test(name)) section.title = "PhET";
    if (/^wiktionary_[^_]+_all$/.test(name))
      section.title = t("WikiWoordenboek", "Wiktionary");
  }
  const change = (next: Plan) => {
    const previous = p.Profiles.includes("Complete") ? profiles : p.Profiles;
    const off = next.Profiles.includes("Complete")
      ? []
      : previous.filter((name) => !next.Profiles.includes(name));
    if (off.length) {
      const ids = selected
        .filter((r) => r.reasons.some((reason) => off.includes(reason)))
        .map((r) => r.book.ID);
      const after = compose(groups, next, catalog).rows.filter(
        (r) => r.selected,
      );
      report({
        name: off.length === 1 ? off[0] : t("Alle profielen", "All profiles"),
        ids,
        kept: after.filter((r) => ids.includes(r.book.ID)).length,
      });
    } else report(undefined);
    set(next);
    if (setup) return;
    status("saving");
    fail("");
    const task = writes.current.then(() => api("composition", next));
    writes.current = task.catch(() => {});
    const current = writes.current;
    task.then(
      () => {
        if (writes.current === current) status("saved");
      },
      () => {
        if (writes.current === current) status("failed");
      },
    );
  };
  function edit(key: string, selected: boolean, variant: string) {
    change({
      ...p,
      Manual: { ...p.Manual, [key]: { Selected: selected, Variant: variant } },
    });
  }
  function reset(key: string) {
    const Manual = { ...p.Manual };
    delete Manual[key];
    change({ ...p, Manual });
  }
  const languages = displayNames(locale, { type: "language" });
  const lang = (code: string) => {
    try {
      return languages.of(code) || code;
    } catch {
      return code;
    }
  };
  const visible = [...new Set([...defaults, ...codes, ...extra])];
  const options = [...new Set(catalog.Books.flatMap(languageCodes))]
    .filter((c) => !visible.includes(c))
    .sort((a, b) => lang(a).localeCompare(lang(b), locale));
  function setLanguages(next: string[]) {
    if (!next.length) return;
    remember([...new Set([...extra, ...codes, ...next])]);
    change({ ...p, Languages: next });
    more(40);
  }
  const outside = selected.filter(
    (r) => languageRank(r.book, codes) === codes.length,
  );
  const fmt = new Intl.NumberFormat(intlLocales(locale), { maximumFractionDigits: 2 });
  const gb = (n: number) =>
    (n > 0 && n < 1e7 ? "< " + fmt.format(0.01) : fmt.format(n / 1e9)) + " GB";
  const size = (n: number) =>
    n >= 1e9 ? gb(n) : fmt.format(Math.max(0.01, n / 1e6)) + " MB";
  const space = free - reserved - bytes - (ids.length ? 2 * 1024 * 1024 : 0);
  const readonly = busy || !catalog.Writable;
  const names = {
    compact: t("Compact", "Compact"),
    standard: t("Standaard", "Standard"),
    extended: t("Uitgebreid", "Extended"),
  };
  const label = (b: Book) =>
    b.Format ||
    editionLabel(locale, b.Flavour) ||
    t("Enige editie", "Only edition");
  const sizeHelp = {
    compact: t(
      "Volledige tekst, bij voorkeur zonder afbeeldingen. Voor Wikipedia kiezen we waar mogelijk alleen populaire artikelen.",
      "Full text, preferably without images. For Wikipedia, we select popular articles only where available.",
    ),
    standard: t(
      "Bij voorkeur de volledige tekst zonder afbeeldingen.",
      "Prefer full text without images.",
    ),
    extended: t(
      "Bij voorkeur de volledige tekst met afbeeldingen.",
      "Prefer full text with images.",
    ),
  };
  const descriptions: Record<string, string> = {
    Starter: t(
      "Noodgidsen, tuin, energie en reparatie · afhankelijk van land en taal",
      "Emergency guides, gardening, energy and repairs · varies by country and language",
    ),
    Essential: t("Basiskennis en geneeskunde", "Reference and medicine"),
    Voyager: t("Reizen, kaarten en taal", "Travel, maps and language"),
    Maritime: t(
      "Knopen en landkaarten · geen waterkaarten",
      "Knots and land maps · no nautical charts",
    ),
    "Off-grid": t(
      "Tuinieren en zelfvoorziening",
      "Gardening and self-sufficiency",
    ),
    Preparedness: t(
      "Noodsituaties en buitenleven",
      "Emergencies and outdoor skills",
    ),
    Maker: t(
      "Reparatie, elektronica en 3D-printen",
      "Repair, electronics and 3D printing",
    ),
    Education: t(
      "Encyclopedieën en studieboeken",
      "Encyclopedias and textbooks",
    ),
    Radio: t(
      "Amateurradio, signaalverwerking en meshclients",
      "Amateur radio, signal processing and mesh clients",
    ),
    Medical: t(
      "Medische naslagwerken en geneesmiddelen",
      "Medical references and medicines",
    ),
    "IT & Computing": t(
      "Programmeren en systeembeheer",
      "Programming and system administration",
    ),
    "Books & Culture": t(
      "Literatuur, citaten en bronteksten",
      "Literature, quotations and original texts",
    ),
  };
  const profiles = Object.keys(descriptions);
  const activeProfiles = p.Profiles.includes("Complete")
    ? profiles
    : p.Profiles;
  const all = profiles.every((name) => activeProfiles.includes(name));
  async function download() {
    wait(true);
    fail("");
    try {
      await api("wiki/batch", ids);
      manage();
    } catch {
      fail(
        t(
          "Selectie niet toegevoegd. Controleer de vrije ruimte en de catalogus in Beheren.",
          "Selection not added. Check free space and the catalogue in Manage.",
        ),
      );
      wait(false);
    }
  }
  return (
    <div class="composer">
      {setup && <SetupSnapshot report={setup.report} selection={{
        plan: p, ids, bytes, reserved, invalid,
        reader: orders.some(r => !r.book.Format) && !catalog.Reader,
        titles: selected.map(r => r.book.Title)
      }}/>}
      {!groups.length ? (
        <>
          <p>
            {t(
              "Haal eerst de Kiwix-catalogus op.",
              "Get the Kiwix catalogue first.",
            )}
          </p>
          {!setup && <button onClick={manage}>{t("Naar Beheren", "Open Manage")}</button>}
        </>
      ) : (
        <>
          {(offline || blocked) && (
            <p role="status" class="net-note">
              {t(
                "Downloaden wacht op verbinding. Je kunt je selectie blijven aanpassen.",
                "Downloads require a connection. You can still edit your selection.",
              )}
            </p>
          )}
          {!setup && !catalog.Reader && selected.some((r) => !r.book.Format) && (
            <p>
              {t(
                "Voor ZIM-bestanden heb je de Kiwix-lezer nodig. Je kunt die via Beheren ophalen.",
                "Reading ZIM files requires the Kiwix reader. Get it in Manage.",
              )}{" "}
              <button onClick={manage}>
                {t("Naar Beheren", "Open Manage")}
              </button>
            </p>
          )}
          {!setup && <nav
            ref={steps}
            class="pack-steps"
            aria-label={t("Stappen voor themapakketten", "Theme pack steps")}
          >
            <button
              aria-current={!aiStep ? "step" : undefined}
              onClick={() => openStep(false)}
            >
              1. {t("Thema’s en onderdelen", "Themes and items")}
            </button>
            <button
              aria-current={aiStep ? "step" : undefined}
              onClick={() => openStep(true)}
            >
              2. {t("Lokale AI", "Local AI")}{" "}
              {models.length
                ? "(" + models.length + ")"
                : t("· optioneel", "· optional")}
            </button>
          </nav>}
          {aiStep ? (
            <ModelPicker
              data={
                ai && {
                  ...ai,
                  Packages: ai.Packages.map((f) => ({
                    ...f,
                    Ready: installed.some((b) => b.ID === f.ID),
                    Queued: catalog.Queue?.some((b) => b.ID === f.ID) ?? false,
                  })),
                }
              }
              selected={models}
              change={(Models) => change({ ...p, Models })}
              nl={locale === "nl"}
              disabled={readonly}
            />
          ) : (
            <>
              <fieldset class="profile-languages" disabled={readonly}>
                <legend>
                  {t("Talen voor profielen", "Profile languages")}
                </legend>
                <div>
                  {visible.map((code) => (
                    <label key={code}>
                      <input
                        type="checkbox"
                        value={code}
                        checked={codes.includes(code)}
                        disabled={codes.length === 1 && codes.includes(code)}
                        onChange={() =>
                          setLanguages(
                            visible.filter((c) =>
                              c === code
                                ? !codes.includes(c)
                                : codes.includes(c),
                            ),
                          )
                        }
                      />
                      {lang(code)}
                    </label>
                  ))}
                  <select
                    aria-label={t("Taal toevoegen", "Add language")}
                    value=""
                    onChange={(e) => {
                      const code = e.currentTarget.value;
                      if (code) setLanguages([...codes, code]);
                      e.currentTarget.value = "";
                    }}
                  >
                    <option value="">
                      {t("Taal toevoegen", "Add language")}
                    </option>
                    {options.map((c) => (
                      <option key={c} value={c}>
                        {lang(c)} ({c})
                      </option>
                    ))}
                  </select>
                  {p.Languages && (
                    <button
                      class="plan-reset"
                      onClick={() => {
                        remember([]);
                        change({ ...p, Languages: null });
                      }}
                    >
                      {t("Voorkeurstalen gebruiken", "Use preferred languages")}
                    </button>
                  )}
                </div>
                {outside.length > 0 && (
                  <p role="status">
                    {t(
                      "Handmatig gekozen buiten deze talen",
                      "Manually selected outside these languages",
                    )}{" "}
                    · {outside.length}
                  </p>
                )}
              </fieldset>
              <fieldset disabled={readonly}>
                <legend>{t("Gebruiksprofielen", "Profiles")}</legend>
                <div class="profile-tools">
                  <label>
                    <input
                      type="checkbox"
                      checked={all}
                      onChange={() =>
                        change({ ...p, Profiles: all ? [] : ["Complete"] })
                      }
                    />
                    {t("Alle profielen", "All profiles")}
                  </label>
                  <details>
                    <summary>
                      {t("Wat betekent de omvang?", "About collection sizes")}
                    </summary>
                    <p>
                      {t(
                        "Bij gedeelde titels geldt de ruimste keuze. Je eigen variant gaat voor.",
                        "Shared titles use the largest requested edition. Your own choice takes priority.",
                      )}
                    </p>
                    <p>
                      {t(
                        "De grootte per profiel is inclusief geïnstalleerde titels. Onderaan telt elke titel één keer.",
                        "Profile sizes include installed titles. Each title counts once in the total.",
                      )}
                    </p>
                    {levels.map((l) => (
                      <p key={l}>
                        <b>{names[l]}</b> · {sizeHelp[l]}
                      </p>
                    ))}
                  </details>
                </div>
                {removed && !profiles.includes(removed.name) && deselection()}
                <div class="profile-options">
                  {profiles.map((name) => {
                    const count = groups.filter((g) =>
                      g.profiles.includes(name),
                    ).length;
                    const on = activeProfiles.includes(name);
                    const level = p.Levels?.[name] ?? p.Level;
                    const toggle = (next = level) =>
                      change({
                        ...p,
                        Profiles:
                          on && level === next
                            ? activeProfiles.filter((k) => k !== name)
                            : on
                              ? p.Profiles
                              : [...activeProfiles, name],
                        Levels: { ...p.Levels, [name]: next },
                      });
                    return (
                      <div key={name}>
                        <div class="profile-choice">
                          <label>
                            <input
                              type="checkbox"
                              checked={on}
                              disabled={!on && !count}
                              aria-label={name}
                              onChange={() => toggle()}
                            />
                            <span>
                              <b>{name}</b>{" "}
                              <span class="profile-count">({count})</span>
                              <small>
                                {count
                                  ? descriptions[name]
                                  : t(
                                      "Geen titels bij deze omvang en talen",
                                      "No titles for this size and languages",
                                    )}
                              </small>
                            </span>
                          </label>
                          <div
                            class="profile-sizes"
                            role="group"
                            aria-label={t("Omvang voor ", "Size for ") + name}
                          >
                            {levels.map((l) => {
                              const amount = previews.get(name + "/" + l);
                              return (
                                <button
                                  type="button"
                                  key={l}
                                  data-level={l}
                                  aria-pressed={on && level === l}
                                  onClick={() => toggle(l)}
                                >
                                  {names[l]}
                                  <span>
                                    {amount === undefined ||
                                    !Number.isFinite(amount)
                                      ? "—"
                                      : amount === 0
                                        ? "0 MB"
                                        : size(amount)}
                                  </span>
                                </button>
                              );
                            })}
                          </div>
                        </div>
                        {removed?.name === name && deselection()}
                      </div>
                    );
                  })}
                </div>
              </fieldset>

              <div class="plan-head">
                <h2>
                  {browse
                    ? t("Alle titels", "All titles")
                    : t("Mijn selectie", "My selection")}{" "}
                  ({browse ? matches.length : selected.length})
                </h2>
                <button
                  onClick={() => {
                    show(!browse);
                    search("");
                    more(40);
                  }}
                >
                  {browse
                    ? t("Terug naar selectie", "Back to selection")
                    : t("Handmatig kiezen", "Choose manually")}
                </button>
              </div>
              {browse && (
                <input
                  type="search"
                  placeholder={t(
                    "Zoek op bron, onderwerp of taalcode",
                    "Search by source, topic or language code",
                  )}
                  aria-label={t("Titel zoeken", "Search titles")}
                  value={query}
                  onInput={(e) => {
                    search(e.currentTarget.value);
                    more(40);
                  }}
                />
              )}
              {unknown.map((key) => (
                <p role="alert">
                  {t("Niet meer beschikbaar", "No longer available")} · {key}{" "}
                  <button disabled={readonly} onClick={() => reset(key)}>
                    {t("Verwijderen", "Remove")}
                  </button>
                </p>
              ))}
              {!matches.length && (
                <p>
                  {browse
                    ? t("Geen resultaten.", "No results.")
                    : t(
                        "Kies een profiel of voeg zelf titels toe.",
                        "Choose a profile or add titles.",
                      )}
                </p>
              )}
              {[...sections].map(([key, section]) => (
                <div
                  key={key}
                  class={browse ? "" : "plan-source"}
                  role="group"
                  aria-label={section.title}
                >
                  {!browse && <h3>{section.title}</h3>}
                  {section.items.map((r) => {
                    const { g, book: b } = r;
                    const languages = languageCodes(b).sort(
                      (a, b) =>
                        (codes.includes(a) ? codes.indexOf(a) : codes.length) -
                        (codes.includes(b) ? codes.indexOf(b) : codes.length),
                    );
                    const language =
                      languages.slice(0, 3).map(lang).join(", ") +
                        (languages.length > 3
                          ? " +" + (languages.length - 3)
                          : "") || t("Taal onbekend", "Unknown language");
                    return (
                      <div class="plan-row" key={g.key} data-package={b.Name}>
                        <label>
                          <input
                            type="checkbox"
                            checked={r.selected}
                            disabled={readonly || !!r.requiredBy.length}
                            onChange={() =>
                              edit(g.key, !r.selected, r.manual?.Variant || "")
                            }
                          />
                          <span>
                            <b>{browse ? b.Title : language}</b>
                            {browse && (
                              <small>
                                {language} ·{" "}
                                {b.Category === "textbooks"
                                  ? t("Studieboeken", "Textbooks")
                                  : b.Category === "emergency-plans"
                                    ? t("Noodplannen", "Emergency plans")
                                    : b.Category === "maps"
                                      ? t("Kaart", "Map")
                                      : b.Category.replaceAll("_", " ")}
                              </small>
                            )}
                            <small>
                              {b.Format ? b.Publisher : "Kiwix"}
                              {r.requiredBy.length ||
                              r.absent.length ||
                              b.Broken ||
                              r.reasons.length ||
                              r.manual ||
                              !browse ||
                              r.installed ||
                              r.queued
                                ? " · "
                                : ""}
                              {r.requiredBy.length
                                ? t("Nodig voor ", "Required by ") +
                                  r.requiredBy.join(", ") +
                                  " · "
                                : ""}
                              {r.absent.length
                                ? t("Ontbreekt ", "Missing ") +
                                  r.absent.join(", ") +
                                  " · "
                                : ""}
                              {b.Broken
                                ? t(
                                    "Bestand ontbreekt of is beschadigd · ",
                                    "Missing or damaged file · ",
                                  )
                                : ""}
                              {r.reasons.join(" · ") ||
                                (r.manual
                                  ? t("Handmatig", "Manual")
                                  : browse
                                    ? ""
                                    : t("Ook beschikbaar", "Also available"))}
                              {r.manual?.Variant && r.reasons.length > 0
                                ? t(" · Eigen keuze", " · Custom edition")
                                : ""}
                              {r.installed ? (
                                <>
                                  {" "}
                                  · <LibraryLink book={b} locale={locale} />
                                </>
                              ) : r.queued ? (
                                t(" · In wachtrij", " · Queued")
                              ) : r.remaining < b.Size ? (
                                t(" · Hervatten", " · Resume")
                              ) : (
                                ""
                              )}
                            </small>
                          </span>
                        </label>
                        <div>
                          {g.books.length > 1 || r.missing ? (
                            <select
                              disabled={readonly}
                              value={r.missing ? "" : variant(b)}
                              aria-label={
                                t("Variant van ", "Edition of ") +
                                section.title +
                                " · " +
                                language
                              }
                              onChange={(e) =>
                                edit(g.key, true, e.currentTarget.value)
                              }
                            >
                              {r.missing && (
                                <option value="" disabled>
                                  {t("Kies opnieuw", "Choose again")}
                                </option>
                              )}
                              {g.books.map((x) => (
                                <option key={variant(x)} value={variant(x)}>
                                  {variant(x).startsWith("top:")
                                    ? t("Populair · ", "Popular · ")
                                    : /^wikipedia_[a-z]{2,3}_all$/.test(x.Name)
                                      ? t(
                                          "Alle artikelen · ",
                                          "All articles · ",
                                        )
                                      : ""}
                                  {label(x)}
                                  {browse || x.ID !== b.ID
                                    ? " · " + size(x.Size)
                                    : ""}
                                </option>
                              ))}
                            </select>
                          ) : (
                            <span>
                              {label(b)}
                              {browse ? " · " + size(b.Size) : ""}
                            </span>
                          )}
                          {r.manual && (
                            <button
                              class="plan-reset"
                              disabled={readonly}
                              onClick={() => reset(g.key)}
                            >
                              {t(
                                "Profielkeuze herstellen",
                                "Restore profile default",
                              )}
                            </button>
                          )}
                        </div>
                        {!browse && (
                          <b class="plan-size">
                            {r.missing ? "—" : size(b.Size)}
                          </b>
                        )}
                      </div>
                    );
                  })}
                </div>
              ))}
              {browse && matches.length > limit && (
                <button onClick={() => more(limit + 40)}>
                  {t("Meer tonen", "Show more")}
                </button>
              )}
            </>
          )}
          <div class="plan-total">
            {catalog.Job.Status === "paused" && !!catalog.Queue?.length && (
              <small>
                {t(
                  "De wachtrij is gepauzeerd. Hervat deze in Beheren.",
                  "Queue paused. Resume it in Manage.",
                )}
              </small>
            )}
            {space < 0 && (
              <p role="alert">
                {t(
                  "Kies kleinere varianten of vink titels uit om ruimte vrij te houden.",
                  "Choose smaller editions or uncheck titles to fit this drive.",
                )}
              </p>
            )}
            <div class="plan-bar" aria-hidden="true">
              {[total - free, reserved, bytes].map((n) => (
                <i
                  style={{
                    width:
                      Math.min(
                        100,
                        Math.max(0, (100 * n) / Math.max(1, total)),
                      ) + "%",
                  }}
                />
              ))}
            </div>
            <div class="plan-info">
              <span>
                {gb(total - free)} {t("bezet", "used")}
              </span>
              {reserved > 0 && (
                <span>
                  {gb(reserved)} {t("in wachtrij", "queued")}
                </span>
              )}
              <span>
                {gb(bytes)} {t("geselecteerd", "selected")}
              </span>
              <b>
                {space < 0
                  ? gb(-space) + t(" tekort", " short")
                  : gb(space) + t(" vrij", " free")}{" "}
                {t("van", "of")} {gb(total)}
              </b>
            </div>
            {!setup && <div class="plan-head">
              <small role="status">
                {aiStep && orders.length > 0 && (
                  <span>
                    {t("Uit themapakketten", "From theme packs")} ·{" "}
                    {size(contentBytes)}
                    <br />
                  </span>
                )}
                {!aiStep && aiOrders.length > 0 && (
                  <span>
                    {t("Inclusief lokale AI", "Includes local AI")} ·{" "}
                    {size(bytes - contentBytes)}
                    <br />
                  </span>
                )}
                {!catalog.Writable
                  ? t("Alleen lezen", "Read only")
                  : saving === "failed"
                    ? t("Opslaan mislukt", "Save failed")
                    : saving === "saving"
                      ? t("Opslaan…", "Saving…")
                      : t(
                          "Selectie op deze schijf bewaard",
                          "Selection saved on this drive",
                        )}
              </small>
              <button class="pack-next" onClick={() => openStep(!aiStep)}>
                {aiStep
                  ? t("Terug naar thema’s", "Back to themes")
                  : t("Verder naar AI", "Continue to AI")}
              </button>
              <button
                class="switch"
                disabled={
                  readonly ||
                  saving === "saving" ||
                  saving === "failed" ||
                  offline ||
                  blocked ||
                  !ids.length ||
                  space < 0 ||
                  invalid ||
                  total <= 0
                }
                onClick={download}
              >
                {t("Selectie downloaden", "Download selection")} ({ids.length})
              </button>
            </div>}
            {invalid && (
              <p role="alert">
                {t(
                  "Controleer ontbrekende edities.",
                  "Review unavailable editions.",
                )}
              </p>
            )}
            {error && <p role="alert">{error}</p>}
          </div>
        </>
      )}
    </div>
  );
}
