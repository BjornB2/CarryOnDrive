import {displayNames, intlLocales} from "./intl.ts";
import {translatePair as uiPair} from "./i18n.ts";
import { Composer, type SetupSelection } from "./composer";
import type { Catalog } from "./composition";
import type { Book } from "./wiki";
type Destination =
  | "catalog"
  | "files"
  | "tools"
  | "map-downloads"
  | "radio"
  | "software"
  | "index";
import { ModelPicker, useModels, filesFor } from "./model-picker";
import { iso6393To1 } from "iso-639-3";
import { useState, useRef, useEffect } from "preact/hooks";
import { languages, translate, loadLocale, type Locale } from "./i18n.ts";
import { english } from "./main-en";
export type Preferences = {
  Connection?: "" | "auto" | "offline";
  DisableAppUpdateChecks?: boolean;
  Language: Locale;
  Preferred: string[];
  Countries: string[];
};
export function Settings({
  session,
  free,
  total,
  welcome,
  preview,
  current,
  regions,
  available,
  write,
  save,
  close,
}: {
  session: string;
  free: number;
  total: number;
  welcome: boolean;
  preview: (locale: Locale) => void;
  current: Preferences;
  regions: Record<string, string>;
  available: string[];
  write: boolean;
  save: (
    p: Preferences,
    models: string[],
    ids: string[],
    selection?: SetupSelection,
  ) => Promise<void>;
  close: (target?: Destination) => void;
}) {
  const ai = useModels(session);
  const [models, select] = useState<string[]>([]);
  const [ui, setUI] = useState(current.Language);
  const [order, setOrder] = useState(current.Preferred);
  const [countries, setCountries] = useState(current.Countries);
  const [offline, setOffline] = useState(
    current.Connection === "offline" || (!welcome && !current.Connection),
  );
  const [appUpdateChecks, setAppUpdateChecks] = useState(!current.DisableAppUpdateChecks);
  const [step, go] = useState(0);

  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (welcome) {
      heading.current?.focus({ preventScroll: true });
      window.scrollTo(0, 0);
    }
  }, [step, welcome]);
  const [saving, setSaving] = useState(false);
  const [failure, setFailure] = useState(false);

  const locale = current.Language;
  const t = (text: string) => translate(locale, english, text);
  const names = displayNames(locale, { type: "language" });
  function name(code: string) {
    try {
      return names.of(code) || code;
    } catch {
      return code;
    }
  }
  const options = [
    ...new Set([
      ...Object.keys(iso6393To1),
      ...current.Preferred,
      ...available,
    ]),
  ]
    .filter((code) => code && !order.includes(code))
    .sort((a, b) => name(a).localeCompare(name(b), locale));
  const text = (nl: string, en: string) => (uiPair(locale, nl, en));
  const regionNames = displayNames(locale, { type: "region" });
  const region = (code: string) => regionNames.of(code) || code;
  const choices = Object.keys(regions).sort((a, b) =>
    region(a).localeCompare(region(b), locale),
  );
  const option = (code: string) => (
    <option key={code} value={code}>
      {region(code)}
    </option>
  );
  function move(i: number, by: number) {
    const next = [...order];
    next.splice(i, 1);
    next.splice(i + by, 0, order[i]);
    setOrder(next);
  }
  const stages = [
    t("Taal"),
    text("Land", "Country"),
    text("Verbinding", "Connection"),
    text("Lokale AI", "Local AI"),
    text("Themapakketten", "Theme packs"),
    text("Overzicht", "Review"),
    text("Klaar", "Done"),
  ];
  const [catalog, setCatalog] = useState<Catalog & { Installed: Book[] }>();
  const [partial, setPartial] = useState(false);
  const [draft, setDraft] = useState<SetupSelection>();
  const [skipPacks, deferPacks] = useState(false);
  const [skipModels, deferModels] = useState(false);
  const online = welcome && write && !offline;
  useEffect(() => {
    if (step !== 4 || !online || catalog) return;
    const controller = new AbortController();
    const read = async (path: string) => {
      const r = await fetch("/api/wiki/" + path, {
        method: "POST",
        headers: { "X-Session": session },
        signal: controller.signal,
      });
      if (!r.ok) throw Error();
      return r.json();
    };
    (async () => {
      let result = await read("state");
      if (!result.Books?.some((b: Book) => !b.Format)) {
        try {
          result = await read("setup-catalogue");
        } catch {
          if (!controller.signal.aborted) setPartial(true);
        }
      }
      if (!controller.signal.aborted)
        setCatalog({
          ...result,
          Installed: result.Installed || [],
          Books: result.Books || [],
        });
    })().catch(() => {
      if (!controller.signal.aborted) setPartial(true);
    });
    return () => controller.abort();
  }, [step, online, catalog, session]);
  const chosen = online && !skipModels ? models : [];
  const packs = online && !skipPacks ? draft : undefined;
  const files = filesFor(ai, chosen).filter((f) => !f.Ready && !f.Queued);
  const size = (n: number) =>
    new Intl.NumberFormat(intlLocales(locale), { maximumFractionDigits: 2 }).format(
      n >= 1e9 ? n / 1e9 : n / 1e6,
    ) + (n >= 1e9 ? " GB" : " MB");
  const bytes = (packs?.bytes ?? 0) + files.reduce((sum, f) => sum + f.Size, 0);
  const remaining = free - bytes - (packs?.reserved ?? 0);
  async function finish() {
    setFailure(false);
    setSaving(true);
    try {
      await save(
        {
          Connection: write
            ? offline
              ? "offline"
              : "auto"
            : current.Connection,
          DisableAppUpdateChecks: write ? !appUpdateChecks : !!current.DisableAppUpdateChecks,
          Language: ui,
          Preferred: order,
          Countries: countries,
        },
        chosen,
        [...new Set([...files.map((f) => f.ID), ...(packs?.ids ?? [])])],
        packs,
      );
      if (welcome) go(6);
      else close();
    } catch {
      setFailure(true);
    } finally {
      setSaving(false);
    }
  }
  function next(skip: boolean) {
    setFailure(false);
    if (step === 5) {
      void finish();
      return;
    }
    if (step === 3) deferModels(skip);
    if (step === 4) deferPacks(skip);
    go(step + 1);
  }
  const tips: [Destination, string, string][] = [
    [
      "catalog",
      text("Losse content", "Individual content"),
      text(
        "Voeg boeken, Wikipedia-edities en andere bronnen toe.",
        "Add books, Wikipedia editions and other sources.",
      ),
    ],
    [
      "map-downloads",
      text("Offline kaarten", "Offline maps"),
      text(
        "Download kaarten van je omgeving of reisbestemming.",
        "Download local maps or maps for a trip.",
      ),
    ],
    [
      "index",
      text("AI-index", "AI index"),
      text(
        "Kies bronnen en start de indexering handmatig.",
        "Choose sources and start indexing manually.",
      ),
    ],
    [
      "files",
      text("Eigen bestanden", "My files"),
      text(
        "Voeg persoonlijke documenten en handleidingen toe.",
        "Add personal documents and manuals.",
      ),
    ],
    [
      "tools",
      text("Hulpmiddelen", "Tools"),
      text(
        "Plan je voorraad met de offline rekenhulpen.",
        "Plan supplies using offline calculators.",
      ),
    ],
    [
      "radio",
      text("Communicatie", "Communication"),
      text(
        "Ontdek LoRa, Meshtastic en MeshCore.",
        "Explore LoRa, Meshtastic and MeshCore.",
      ),
    ],
    [
      "software",
      "Software",
      text(
        "Bewaar installatiebestanden voor verschillende systemen.",
        "Keep installers for different operating systems.",
      ),
    ],
  ];
  return (
    <div
      class={
        welcome
          ? "settings-page welcome" + (step >= 3 ? " wizard-wide" : "")
          : "settings-page"
      }
    >
      <h1 ref={heading} tabIndex={welcome ? -1 : undefined}>
        {welcome ? t("Welkom bij CarryOnDrive") : t("Instellingen")}
      </h1>
      {welcome && (
        <div class="setup-progress" aria-live="polite">
          <strong>
            {text("Stap", "Step")} {step + 1} {text("van", "of")}{" "}
            {stages.length} · {stages[step]}
          </strong>
          <ol>
            {stages.map((title, i) => (
              <li
                aria-current={i === step ? "step" : undefined}
                class={i <= step ? "reached" : ""}
              >
                {title}
              </li>
            ))}
          </ol>
        </div>
      )}
      <section class="preferences">
        {(!welcome || step === 0) && (
          <>
            <h2>{welcome ? t("Kies je taal") : t("Taal")}</h2>
            <label>
              {t("Interfacetaal")}
              <select
                value={ui}
                onChange={(e) => {
                  const language = e.currentTarget.value as Locale;
                  void loadLocale(language).catch(() => {});
                  setUI(language);
                  if (welcome) preview(language);
                }}
              >
                {Object.entries(languages).map(([code, text]) => (
                  <option key={code} value={code}>
                    {text}
                  </option>
                ))}
              </select>
            </label>
            <h3>{t("Voorkeurstalen voor inhoud")}</h3>
            <p>
              {t(
                "Alle talen blijven beschikbaar. Je kiest hier alleen welke talen je standaard ziet en in welke volgorde.",
              )}
            </p>
            <ol>
              {order.map((code, i) => (
                <li key={code}>
                  <div>
                    <span>{name(code)}</span>
                    <button
                      disabled={!i}
                      aria-label={name(code) + " " + t("omhoog")}
                      onClick={() => move(i, -1)}
                    >
                      ↑
                    </button>
                    <button
                      disabled={i === order.length - 1}
                      aria-label={name(code) + " " + t("omlaag")}
                      onClick={() => move(i, 1)}
                    >
                      ↓
                    </button>
                    <button
                      aria-label={name(code) + " " + t("verwijderen")}
                      onClick={() => setOrder(order.filter((c) => c !== code))}
                    >
                      ×
                    </button>
                  </div>
                </li>
              ))}
            </ol>
            <select
              aria-label={t("Voorkeurstaal toevoegen")}
              value=""
              onChange={(e) => {
                if (e.currentTarget.value)
                  setOrder([...order, e.currentTarget.value]);
                e.currentTarget.value = "";
              }}
            >
              <option value="">{t("Voorkeurstaal toevoegen")}</option>
              {options.map((code) => (
                <option key={code} value={code}>
                  {name(code)} ({code})
                </option>
              ))}
            </select>
          </>
        )}
        {(!welcome || step === 1) && (
          <div class="country-choice">
            <h2>{text("Land", "Country")}</h2>
            <p>
              {text(
                "Je land bepaalt de aanbevelingen. Je houdt toegang tot alle content.",
                "Your country determines suggestions. All content remains available.",
              )}
            </p>
            <label>
              {text("Hoofdland", "Main country")}
              <select
                aria-label={text("Hoofdland", "Main country")}
                value={countries[0] || ""}
                onChange={(e) => {
                  const code = e.currentTarget.value;
                  setCountries(
                    code
                      ? [code, ...countries.slice(1).filter((c) => c !== code)]
                      : [],
                  );
                }}
              >
                <option value="">
                  {text("Geen landvoorkeur", "No country preference")}
                </option>
                {choices.map(option)}
              </select>
            </label>
            {countries.length > 0 && (
              <>
                {countries.slice(1).map((code) => (
                  <div class="extra-country" key={code}>
                    <span>{region(code)}</span>
                    <button
                      aria-label={region(code) + " " + t("verwijderen")}
                      onClick={() =>
                        setCountries(countries.filter((c) => c !== code))
                      }
                    >
                      ×
                    </button>
                  </div>
                ))}
                <select
                  aria-label={text(
                    "Extra land toevoegen",
                    "Add another country",
                  )}
                  value=""
                  onChange={(e) => {
                    const code = e.currentTarget.value;
                    if (code) setCountries([...countries, code]);
                    e.currentTarget.value = "";
                  }}
                >
                  <option value="">
                    {text("Extra land toevoegen", "Add another country")}
                  </option>
                  {choices.filter((c) => !countries.includes(c)).map(option)}
                </select>
              </>
            )}
          </div>
        )}
        {!write && (
          <p>
            {text(
              "Wijzigingen gelden alleen voor deze sessie.",
              "Changes apply only to this session.",
            )}
          </p>
        )}
        {write && (!welcome || step === 2) && (
          <>
            <h2>{text("Verbinding", "Connection")}</h2>
            <label class="app-update-setting">
              <input type="checkbox" checked={appUpdateChecks} disabled={saving || !write} onChange={(e)=>setAppUpdateChecks(e.currentTarget.checked)} />
              <span>{text("Automatisch controleren op appupdates","Automatically check for app updates")}<small>{text("Controleert bij elke start op de achtergrond, alleen met internet.","Checks in the background at each start, only with internet.")}</small></span>
            </label>
            <p>
              {text(
                "Automatisch controleert de bereikbaarheid bij Kiwix en OpenStax en maakt voor downloads contact met uitgevers.",
                "Automatic mode checks Kiwix and OpenStax availability and contacts publishers for downloads.",
              )}
            </p>
            <label class="offline-choice">
              <input
                type="checkbox"
                checked={offline}
                disabled={saving}
                onChange={(e) => {
                  setOffline(e.currentTarget.checked);
                }}
              />
              <span>
                {text("Altijd offline", "Always offline")}
                <small>
                  {text(
                    "Geen externe verzoeken, ook na opnieuw aansluiten. Lopende downloads pauzeren. Hervat ze zelf als je weer automatisch verbindt.",
                    "No external requests, even after reconnecting the drive. Downloads pause. Resume manually after switching back to automatic mode.",
                  )}
                </small>
              </span>
            </label>
          </>
        )}
        {welcome && step === 2 && write && !offline && (
          <p>
            {text(
              "Bij Themapakketten halen we de Kiwix-catalogus op. Je downloads starten pas als je het overzicht bevestigt.",
              "We retrieve the Kiwix catalogue at Theme packs. Your downloads start once you confirm the summary.",
            )}
          </p>
        )}
        {welcome && (step === 3 || step === 4) && !online && (
          <p>
            {text(
              "Voor deze stap heb je internet en schrijfrechten nodig. Je kunt dit later instellen.",
              "This step requires internet access and write permissions. You can set it up later.",
            )}
          </p>
        )}
        {online && step === 4 && (
          <>
            <h2>{stages[4]}</h2>
            {partial && (
              <p role="status">
                {text(
                  "De online catalogus is niet bereikbaar. Je kunt later meer bronnen kiezen in Content beheren.",
                  "Online catalogue unavailable. Choose more sources later under Manage content.",
                )}
              </p>
            )}
            {!catalog && !partial && (
              <p role="status">
                {text("Catalogus ophalen…", "Loading catalogue…")}
              </p>
            )}
            {catalog && (
              <Composer
                setup={{ draft: draft?.plan, report: setDraft }}
                focusThemes={false}
                catalog={catalog}
                installed={catalog.Installed}
                removeButton={() => null}
                geo={{
                  prefs: {
                    Language: ui,
                    Preferred: order,
                    Countries: countries,
                  },
                  regions,
                }}
                session={session}
                total={total}
                free={free}
                manage={() => {}}
                offline={false}
                unavailable={[]}
              />
            )}
          </>
        )}
        {welcome && step === 5 && (
          <>
            <h2>{stages[5]}</h2>
            <p>
              {names.of(ui)} ·{" "}
              {countries.map(region).join(", ") ||
                text("Geen landvoorkeur", "No country preference")}{" "}
              ·{" "}
              {offline
                ? text("Altijd offline", "Always offline")
                : text("Automatisch", "Automatic")}
            </p>
            <p>
              {text("Voorkeurstalen", "Preferred languages")} ·{" "}
              {order.map(name).join(", ")}
            </p>
            <p>
              {stages[3]} ·{" "}
              {ai?.Packages?.filter((f) => chosen.includes(f.Name))
                .map((f) => f.Title)
                .join(", ") || text("Later instellen", "Set up later")}
            </p>
            <p>
              {stages[4]} ·{" "}
              {packs?.plan.Profiles.join(", ") ||
                text("Geen profielen", "No profiles")}
            </p>
            {!!packs?.titles.length && (
              <details>
                <summary>
                  {packs.titles.length} {text("bronnen", "sources")}
                </summary>
                <ul>
                  {packs.titles.map((title) => (
                    <li>{title}</li>
                  ))}
                </ul>
              </details>
            )}
            <p>
              <b>
                {text("Te downloaden", "To download")} · {size(bytes)}
              </b>
              <br />
              {text(
                "Naar verwachting vrij na installatie",
                "Estimated free space after setup",
              )}{" "}
              · {size(Math.max(0, remaining))}
            </p>
            {packs?.reader && (
              <p>
                {text(
                  "De Kiwix-lezer wordt apart opgehaald. De grootte is niet inbegrepen in de schatting.",
                  "The Kiwix reader is fetched separately and excluded from this estimate.",
                )}
              </p>
            )}
            {remaining < 0 && (
              <p role="alert">
                {text(
                  "Te weinig ruimte. Ga terug en selecteer minder onderdelen.",
                  "Not enough space. Go back and select fewer items.",
                )}
              </p>
            )}
          </>
        )}
        {welcome && step === 6 && (
          <>
            <h2>
              {text("Haal meer uit CarryOnDrive", "Get more from CarryOnDrive")}
            </h2>
            <p>
              {bytes > 0 &&
                text(
                  "Downloads gaan op de achtergrond door. ",
                  "Downloads continue in the background. ",
                )}
              {text(
                "Alles hieronder kun je ook later doen.",
                "Everything below is optional.",
              )}
            </p>
            <div class="setup-tips">
              {tips.map(([target, title, description]) => (
                <button key={target} onClick={() => close(target)}>
                  <strong>{title}</strong>
                  <small>{description}</small>
                </button>
              ))}
            </div>
          </>
        )}
        {welcome && step === 3 && write && !offline && (
          <ModelPicker
            data={ai}
            selected={models}
            change={select}
            nl={ui === "nl"}
            disabled={saving}
          />
        )}
        {failure && (
          <p role="alert">
            {text("Instellingen opslaan mislukt.", "Could not save settings.")}
          </p>
        )}
        <div class="pref-actions">
          {welcome && step === 6 ? (
            <button class="switch" onClick={() => close()}>
              {text("Naar de hoofdpagina", "Go to home page")}
            </button>
          ) : welcome ? (
            <>
              {step > 0 && (
                <button
                  disabled={saving}
                  onClick={() => {
                    setFailure(false);
                    go(step - 1);
                  }}
                >
                  {text("Terug", "Back")}
                </button>
              )}
              {step < 5 && step !== 2 && (
                <button disabled={saving} onClick={() => next(true)}>
                  {text("Later instellen", "Set up later")}
                </button>
              )}
              {(step < 3 || step === 5 || online) && (
                <button
                  class="switch"
                  disabled={
                    saving ||
                    (step === 4 && (!draft || draft.invalid)) ||
                    (step === 5 && remaining < 0)
                  }
                  onClick={() => next(false)}
                >
                  {step === 5
                    ? text("Aan de slag", "Get started")
                    : text("Volgende", "Next")}
                </button>
              )}
            </>
          ) : (
            <>
              <button disabled={saving} onClick={() => close()}>
                {t("Annuleren")}
              </button>
              <button class="switch" disabled={saving} onClick={() => finish()}>
                {write ? t("Opslaan") : t("Toepassen")}
              </button>
            </>
          )}
        </div>
      </section>
    </div>
  );
}
