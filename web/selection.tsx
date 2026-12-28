import {displayNames, intlLocales} from "./intl.ts";
import {translatePair as uiPair, uiText} from "./i18n.ts";
import { useEffect, useState } from "preact/hooks";

type Choice = {
  Locale: "nl" | "en";
  Countries: string[];
  Languages: string[];
  Profiles: string[];
  Manual: Record<string, boolean>;
};
type Row = {
  ID: string;
  Kind: string;
  Region: string;
  Titles: Record<string, string>;
  Selected: boolean;
  Missing: boolean;
  Required: boolean;
  Size: number;
  Profiles: string[];
  Languages: string[];
};
type Plan = {
  Rows: Row[];
  Regions: Record<string, string>;
  Local: string[];
  Bytes: number;
};
const profiles = [
  "Essential",
  "Voyager",
  "Maritime",
  "Off-grid",
  "Preparedness",
  "Maker",
  "Education",
  "Radio",
  "Complete",
];
const initial: Choice = {
  Locale: "nl",
  Countries: [],
  Languages: ["nl", "en"],
  Profiles: ["Essential"],
  Manual: {},
};
const toggle = (set: string[], key: string) =>
  set.includes(key) ? set.filter((x) => x !== key) : [...set, key];
export function Selection({
  session,
  free,
  total,
}: {
  session: string;
  free: number;
  total: number;
}) {
  const [choice, change] = useState(initial);
  const [plan, show] = useState<Plan>();
  const [error, warn] = useState(false);
  const { Locale: lang, Countries: places } = choice;
  const t = (nl: string, en: string) => (uiPair(lang, nl, en));
  const names = displayNames(lang, { type: "region" });
  const number = new Intl.NumberFormat(intlLocales(lang), { maximumFractionDigits: 2 });
  const size = (n: number, unit = 1e9) =>
    n < 0
      ? "—"
      : (n > 0 && n / unit < 0.01
          ? "< " + number.format(0.01)
          : number.format(n / unit)) + (unit === 1e9 ? " GB" : " MB");
  useEffect(() => {
    const controller = new AbortController();
    fetch("/api/plan", {
      method: "POST",
      headers: { "X-Session": session },
      body: JSON.stringify(choice),
      signal: controller.signal,
    })
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((p) => {
        if (!controller.signal.aborted) {
          show(p);
          warn(false);
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) warn(true);
      });
    return () => controller.abort();
  }, [choice]);
  if (error)
    return (
      <p role="alert">
        {t(
          "Controleer Config/catalog/country.json en open de catalogus opnieuw.",
          "Check Config/catalog/country.json and reopen the catalogue.",
        )}
      </p>
    );
  if (!plan)
    return <p role="status">{t("Catalogus laden…", "Loading catalogue…")}</p>;
  const countries = Object.keys(plan.Regions).sort((a, b) =>
    names.of(a)!.localeCompare(names.of(b)!, lang),
  );
  const update = (patch: Partial<Choice>) => change({ ...choice, ...patch });
  const selected = plan.Rows.filter((p) => p.Selected);
  const remaining = free - plan.Bytes;
  return (
    <div class="selection" lang={lang}>
      <div class="intro">
        <h1>{t("Themapakketten", "Theme packs")}</h1>
        <select
          aria-label={uiText("Interface language")}
          value={lang}
          onChange={(e) =>
            update({ Locale: e.currentTarget.value as Choice["Locale"] })
          }
        >
          <option value="nl">{uiText("Nederlands")}</option>
          <option value="en">{uiText("English")}</option>
        </select>
      </div>
      <p class="lead">
        {t(
          "Kies welke oefenbestanden je wilt meenemen. Je kunt elk pakket afzonderlijk aanpassen.",
          "Choose practice files to take with you. Adjust each package individually.",
        )}
      </p>
      <div class="workspace">
        <div class="filters">
          <label>
            {t("Hoofdland", "Main country")}
            <select
              value={places[0] || ""}
              onChange={(e) => {
                const code = e.currentTarget.value;
                update({
                  Countries: code
                    ? [code, ...places.slice(1).filter((c) => c !== code)]
                    : [],
                });
              }}
            >
              <option value="">
                {t("Geen landvoorkeur", "No country preference")}
              </option>
              {countries.map((c) => (
                <option value={c}>{names.of(c)}</option>
              ))}
            </select>
          </label>
          {places.length > 0 && (
            <>
              <select
                aria-label={t("Extra land", "Additional country")}
                value=""
                onChange={(e) => {
                  update({ Countries: [...places, e.currentTarget.value] });
                  e.currentTarget.value = "";
                }}
              >
                <option value="" disabled>
                  {t("Land toevoegen", "Add country")}
                </option>
                {countries
                  .filter((c) => !places.includes(c))
                  .map((c) => (
                    <option value={c}>{names.of(c)}</option>
                  ))}
              </select>
              {places.slice(1).map((c) => (
                <button
                  onClick={() => update({ Countries: toggle(places, c) })}
                >
                  {names.of(c)} ×
                </button>
              ))}
            </>
          )}
          {places
            .filter((c) => !plan.Local.includes(c))
            .map((c) => (
              <p>
                {names.of(c)} · {t("geen lokaal pakket", "no local package")}
              </p>
            ))}
          <fieldset>
            <legend>{t("Brontalen", "Content languages")}</legend>
            {["nl", "en"].map((c) => (
              <label>
                <input
                  type="checkbox"
                  checked={choice.Languages.includes(c)}
                  onChange={() =>
                    update({ Languages: toggle(choice.Languages, c) })
                  }
                />
                {c === "nl" ? "Nederlands" : "English"}
              </label>
            ))}
          </fieldset>
          <fieldset>
            <legend>{t("Profielen", "Profiles")}</legend>
            {profiles.map((name) => (
              <label>
                <input
                  type="checkbox"
                  checked={choice.Profiles.includes(name)}
                  onChange={() =>
                    update({ Profiles: toggle(choice.Profiles, name) })
                  }
                />
                {name}
              </label>
            ))}
          </fieldset>
        </div>
        <div class="results">
          <h2>{t("Themapakketten", "Theme packs")}</h2>
          {plan.Rows.map((row) => (
            <label class="package" key={row.ID}>
              <input
                type="checkbox"
                disabled={row.Required || row.Missing}
                checked={row.Selected}
                onChange={() =>
                  update({
                    Manual: { ...choice.Manual, [row.ID]: !row.Selected },
                  })
                }
              />
              <span>
                {row.Titles[lang]}
                <small>
                  {row.Required
                    ? t("Nodig voor de kaart", "Required for the map")
                    : row.Missing
                      ? t("Nog niet beschikbaar", "Unavailable")
                      : [
                          row.Languages?.join(" / ").toUpperCase(),
                          row.Profiles?.join(", "),
                        ]
                          .filter(Boolean)
                          .join(" · ")}
                </small>
              </span>
              <span>
                {row.Missing
                  ? "—"
                  : size(row.Size, row.Size >= 1e9 ? 1e9 : 1e6)}
              </span>
            </label>
          ))}
          {Object.keys(choice.Manual).length > 0 && (
            <button onClick={() => update({ Manual: {} })}>
              {t("Terug naar profielkeuze", "Use profile defaults")}
            </button>
          )}
          <section aria-live="polite">
            <h2>
              {selected.length} {t("geselecteerd", "selected")} ·{" "}
              {size(plan.Bytes, 1e6)}
            </h2>
            {free >= 0 && total > 0 ? (
              <>
                <svg
                  class="meter"
                  viewBox="0 0 1000 14"
                  preserveAspectRatio="none"
                  aria-hidden="true"
                >
                  <rect width="1000" height="14" fill="#dfe6ea" />
                  <rect
                    width={(1000 * (total - free)) / total}
                    height="14"
                    fill="#355a70"
                  />
                  <rect
                    x={(1000 * (total - free)) / total}
                    width={(1000 * Math.min(free, plan.Bytes)) / total}
                    height="14"
                    fill="#bb7227"
                  />
                </svg>
                <div class="legend">
                  <span>
                    {size(total - free)} {t("bezet", "used")}
                  </span>
                  <span>
                    {size(plan.Bytes)} {t("toevoegen", "to add")}
                  </span>
                  <span>
                    {size(Math.max(0, remaining))}{" "}
                    {t("daarna vrij", "free afterwards")}
                  </span>
                </div>
              </>
            ) : (
              <p>{t("Vrije ruimte onbekend", "Free space unknown")}</p>
            )}
            {free >= 0 && remaining < 0 && (
              <p role="alert">
                {size(-remaining)}{" "}
                {t("te weinig vrije ruimte", "short on disk")}
              </p>
            )}
          </section>
          <footer>
            {t(
              "Voorvertoning. Er worden nog geen bestanden opgeslagen.",
              "Preview. No files are saved yet.",
            )}
          </footer>
        </div>
      </div>
    </div>
  );
}
