import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale, uiText} from "./i18n.ts";
import { supplyNames, supplyUnit } from "./supply-intent";
import { useEffect, useState } from "preact/hooks";
import {
  calculateRecommendedQuantity,
  getDaysUntilExpiration,
} from "./tracker";
import "./supply.css";
// @ts-ignore Vite raw asset bundled offline
import license from "./tracker.LICENSE?raw";
type Item = {
  ID: string;
  Name: string;
  Stock: number;
  Goal: number;
  Date: string;
};
const guidelines = {
  NL: { name: "Nederland · Denk vooruit", days: 3, water: 3 },
  BE: { name: "België · Crisiscentrum", days: 3, water: 3 },
  DE: { name: "Deutschland · BBK", days: 10, water: 2 },
  NO: { name: "Norge · DSB", days: 7, water: 20 / 7 },
};
type Plan = {
  Country?: keyof typeof guidelines;
  Revision: string;
  Adults: number;
  Children: number;
  Pets: number;
  Days: number;
  Items: Item[];
};
const item = (ID: string, Name = ""): Item => ({
  ID,
  Name,
  Stock: 0,
  Goal: 1,
  Date: "",
});
const byPiece = (i: Item) => !["water", "food", "pet"].includes(i.ID);
const groups = [
  ["water", "food", "opener", "pet"],
  ["paper", "soap", "gel", "wipes", "tissues", "brush", "paste", "hygiene"],
  ["tampons", "pads", "diapers", "babyfood", "medicine"],
  [
    "first",
    "warm",
    "radio",
    "lamp",
    "batteries",
    "power",
    "matches",
    "whistle",
    "contacts",
    "keys",
  ],
];
const optional = new Set([
  "tampons",
  "pads",
  "diapers",
  "babyfood",
  "medicine",
]);
const defaults = () =>
  groups
    .flat()
    .filter((id) => id !== "hygiene")
    .map((id) => ({ ...item(id), Goal: optional.has(id) ? 0 : 1 }));
const fresh = (): Plan => ({
  Revision: "",
  Adults: 1,
  Children: 0,
  Pets: 0,
  Days: 3,
  Items: defaults(),
});
function expand(plan: Plan): Plan {
  const items = new Map(plan.Items.map((i) => [i.ID, i]));
  for (const row of defaults()) if (!items.has(row.ID)) items.set(row.ID, row);
  const order = groups.flat();
  return {
    ...plan,
    Items: [...items.values()].sort(
      (a, b) =>
        (a.Name ? Infinity : order.indexOf(a.ID)) -
        (b.Name ? Infinity : order.indexOf(b.ID)),
    ),
  };
}
// Keep unsaved work only for this open page, including navigation between sections.
let draft: Plan | undefined;
export const hasSupplyDraft = () => !!draft;
export function Supply({
  nl,
  session,
  writable,
}: {
  nl: boolean;
  session: string;
  writable: boolean;
}) {
  const t = (a: string, b: string) => (uiPair(nl, a, b));
  const [p, set] = useState<Plan>(draft ?? fresh());
  const [dirty, mark] = useState(!!draft);
  const [busy, wait] = useState(writable && !draft);
  const [error, fail] = useState(false);
  const [list, show] = useState(false);
  const [name, rename] = useState("");
  const [, tick] = useState(Date.now());
  useEffect(() => {
    const timer = setInterval(() => tick(Date.now()), 60000);
    return () => clearInterval(timer);
  }, []);
  function change(next: Plan) {
    draft = next;
    set(next);
    mark(true);
    fail(false);
  }
  async function request(Action: string) {
    wait(true);
    try {
      const res = await fetch("/api/supply", {
        method: "POST",
        headers: { "X-Session": session },
        body: JSON.stringify({
          Action,
          Plan: Action === "save" ? p : { Revision: p.Revision },
        }),
      });
      if (!res.ok) throw Error();
      const result: Plan = await res.json();
      set(result.Revision ? expand(result) : fresh());
      if (Action === "load" || draft === p || !draft) draft = undefined;
      mark(false);
      if (Action === "delete") {
        show(false);
        rename("");
      }
      fail(false);
    } catch {
      fail(true);
    } finally {
      wait(false);
    }
  }
  useEffect(() => {
    if (writable && !draft) void request("load");
  }, []);
  const names = supplyNames(t);
  const headings = [
    t("Water en voeding", "Water and food"),
    t("Hygiëne", "Hygiene"),
    t("Persoonlijke verzorging", "Personal care"),
    t("Eerste hulp en uitrusting", "First aid and equipment"),
    t("Eigen artikelen", "Custom items"),
  ];
  const guide = guidelines[p.Country || "NL"];
  const household = {
    adults: p.Adults,
    children: p.Children,
    pets: p.Pets,
    supplyDurationDays: p.Days,
  };
  const rows = p.Items.filter((i) => i.ID !== "pet" || p.Pets > 0).map((i) => {
    const water = i.ID === "water",
      food = i.ID === "food",
      pet = i.ID === "pet",
      warm = i.ID === "warm" || i.ID === "brush";
    const goal = water
      ? Math.ceil((p.Adults + p.Children) * p.Days * guide.water)
      : calculateRecommendedQuantity(
          {
            baseQuantity: i.Goal,
            scaleWithPeople: water || food || warm,
            scaleWithPets: pet,
            scaleWithDays: water || food || pet,
          },
          household,
        );
    const left = getDaysUntilExpiration(i.Date);
    const expired = left !== undefined && left < 0;
    const missing = Math.max(
      0,
      Math.round((goal - (expired ? 0 : i.Stock)) * 100) / 100,
    );
    return {
      i,
      group: i.Name
        ? groups.length
        : groups.findIndex((ids) => ids.includes(i.ID)),
      title: names[i.ID] || i.Name,
      unit: supplyUnit(i.ID, t),
      goal,
      missing,
      expired,
      soon: left !== undefined && left <= 30,
      automatic: water || food || pet || warm,
    };
  });
  const valid =
    [p.Adults, p.Children, p.Pets, p.Days].every(
      (n) => Number.isInteger(n) && n >= 0 && n <= 99,
    ) &&
    p.Adults + p.Children > 0 &&
    p.Days > 0 &&
    p.Items.every(
      (i) =>
        Number.isInteger(i.Goal) &&
        i.Goal >= 0 &&
        i.Goal <= 999999 &&
        (!byPiece(i) || Number.isInteger(i.Stock)) &&
        i.Stock >= 0 &&
        i.Stock <= 999999 &&
        Math.abs(i.Stock * 100 - Math.round(i.Stock * 100)) < 1e-7,
    );
  const needed = rows.filter((r) => r.missing > 0);
  const fmt = (n: number) => n.toLocaleString(intlLocales(formatLocale(nl)));
  const labels = {
    Adults: t("Volwassenen", "Adults"),
    Children: t("Kinderen", "Children"),
    Pets: t("Huisdieren", "Pets"),
    Days: t("Dagen", "Days"),
  };
  function update(i: Item, v: Partial<Item>) {
    change({ ...p, Items: p.Items.map((x) => (x === i ? { ...i, ...v } : x)) });
  }
  function download() {
    const data = needed
      .map((r) => "[ ] " + r.title + " — " + fmt(r.missing) + " " + r.unit)
      .join("\r\n");
    const a = document.createElement("a");
    a.href = URL.createObjectURL(
      new Blob([data], { type: "text/plain;charset=utf-8" }),
    );
    a.download = uiPair(nl, "boodschappen.txt", "shopping.txt");
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 2000);
  }
  return (
    <section class="supplies" id="supplies" tabIndex={-1}>
      <div class="sup-head">
        <h2>{t("Noodvoorraadplanner", "Emergency supply planner")}</h2>
        {writable && (
          <button
            class="switch"
            disabled={!dirty || busy || !valid}
            onClick={() => request("save")}
          >
            {t("Plan opslaan", "Save plan")}
          </button>
        )}
      </div>
      <div class="sup-state">
        <p role="status">
          {busy
            ? t("Even geduld…", "Please wait…")
            : error
              ? t(
                  "Plan niet gelezen of opgeslagen. Controleer de schijf en open de planner opnieuw.",
                  "Could not load or save. Check the drive and reopen the planner.",
                )
              : !writable
                ? t(
                    "Alleen tijdelijk in dit venster.",
                    "Temporary in this window only.",
                  )
                : dirty
                  ? t(
                      "Niet opgeslagen. Opslaan maakt een leesbaar bestand op deze schijf.",
                      "Unsaved. Saving creates a readable file on this drive.",
                    )
                  : p.Revision
                    ? t("Opgeslagen op deze schijf.", "Saved on this drive.")
                    : t(
                        "Je plan blijft in dit venster totdat je het zelf opslaat.",
                        "Your plan stays in this window until you choose to save it.",
                      )}
        </p>
        {(dirty || error) && (
          <button
            disabled={busy}
            onClick={() => {
              if (
                dirty &&
                !confirm(
                  t(
                    "Niet-opgeslagen wijzigingen wissen?",
                    "Discard unsaved changes?",
                  ),
                )
              )
                return;
              if (writable) void request("load");
              else {
                draft = undefined;
                set(fresh());
                mark(false);
              }
            }}
          >
            {t("Invoer herstellen", "Reset changes")}
          </button>
        )}
      </div>
      <fieldset disabled={busy}>
        <label>
          {t(
            "Landrichtlijn voor water en duur",
            "Water and duration guideline",
          )}
          <select
            value={p.Country || "NL"}
            onChange={(e) => {
              const Country = e.currentTarget.value as keyof typeof guidelines;
              change({ ...p, Country, Days: guidelines[Country].days });
            }}
          >
            {Object.entries(guidelines).map(([code, g]) => (
              <option value={code}>
                {g.name} · {g.days} {t("dagen", "days")}
              </option>
            ))}
          </select>
        </label>
        <div class="sup-house">
          {(["Adults", "Children", "Pets", "Days"] as const).map((k) => (
            <label key={k}>
              {labels[k]}
              <input
                type="number"
                min={k === "Days" ? 1 : 0}
                max="99"
                value={Number.isNaN(p[k]) ? "" : p[k]}
                onInput={(e) =>
                  change({ ...p, [k]: e.currentTarget.valueAsNumber })
                }
              />
            </label>
          ))}
        </div>
        <p>
          {p.Country === "NO"
            ? t(
                "20 liter per persoon per week, naar boven afgerond op hele liters.",
                "20 litres per person per week, rounded up to whole litres.",
              )
            : p.Country === "BE"
              ? t(
                  "3 tot 10 liter per persoon per dag inclusief koken en wassen. De berekening gebruikt de ondergrens.",
                  "3–10 litres per person per day including cooking and washing. The calculation uses the lower bound.",
                )
              : guide.water +
                t(
                  " liter per persoon per dag.",
                  " litres per person per day.",
                )}{" "}
          {t(
            "Je kunt het aantal dagen aanpassen. Eén dagportie is voor één persoon of dier.",
            "You can adjust the duration. One daily ration feeds one person or pet.",
          )}
        </p>
        {!valid && (
          <p role="alert">
            {t(
              "Vul alle aantallen in. Kies minimaal één persoon en 1–99 dagen. Vul hele aantallen in bij stuks. Liters en dagporties mogen twee decimalen hebben.",
              "Enter all quantities. Choose at least one person and 1–99 days. Use whole numbers for pieces. Litres and rations allow two decimal places.",
            )}
          </p>
        )}
        <div class="sup-tabs">
          <button aria-pressed={!list} onClick={() => show(false)}>
            {t("Voorraad", "Stock")}
          </button>
          <button
            aria-pressed={list}
            disabled={!valid}
            onClick={() => show(true)}
          >
            {t("Boodschappen", "Shopping list")}{" "}
            {valid && "(" + needed.length + ")"}
          </button>
        </div>
        {list && valid ? (
          <div>
            {needed.length ? (
              <>
                <div class="sup-print">
                  <h3>
                    {t("Boodschappenlijst", "Shopping list")} · {p.Days}{" "}
                    {t("dagen", "days")}
                  </h3>
                  <ul>
                    {needed.map((r) => (
                      <li key={r.i.ID}>
                        <b>{r.title}</b>
                        <span>
                          {fmt(r.missing)} {r.unit}
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
                <button onClick={() => window.print()}>
                  {t("Afdrukken", "Print")}
                </button>{" "}
                <button onClick={download}>
                  {t("Lijst opslaan (.txt)", "Save list (.txt)")}
                </button>
              </>
            ) : (
              <p>
                {t(
                  "Geen tekorten in deze lijst.",
                  "No shortages on this list.",
                )}
              </p>
            )}
          </div>
        ) : (
          <>
            <p>
              {t(
                "Pas de aantallen voor je uitrusting zelf aan. Een verstreken datum telt als tekort.",
                "Adjust equipment targets as needed. Stock past its date is excluded.",
              )}
            </p>
            {rows.map(
              (
                {
                  i,
                  title,
                  unit,
                  goal,
                  missing,
                  automatic,
                  expired,
                  soon,
                  group,
                },
                index,
              ) => (
                <div key={i.ID}>
                  {rows[index - 1]?.group !== group && (
                    <>
                      <h3 class="sup-group">{headings[group]}</h3>
                      {group === 2 && (
                        <p>
                          {t(
                            "Stel zelf in wat je nodig hebt. Laat het doel op nul om een artikel over te slaan.",
                            "Set the amounts you need. Leave a target at zero to skip an item.",
                          )}
                        </p>
                      )}
                    </>
                  )}
                  <div key={i.ID} class="sup-line">
                    <div>
                      <b>{title}</b>
                      <span class="sup-origin">
                        {i.ID === "water"
                          ? guide.name
                          : i.ID === "food"
                            ? t("Per persoon per dag", "Per person per day")
                            : i.ID === "pet"
                              ? t("Per dier per dag", "Per pet per day")
                              : i.ID === "warm" || i.ID === "brush"
                                ? t("Eén per persoon", "One per person")
                                : t("Eigen doel", "Your target")}
                      </span>
                      <small class={missing ? "short" : ""}>
                        {!valid
                          ? "—"
                          : goal === 0
                            ? t("Niet geselecteerd", "Not selected")
                            : missing
                              ? t("Nog ", "Need ") + fmt(missing) + " " + unit
                              : t("Voldoende", "Enough")}
                      </small>
                      {i.Name && (
                        <button
                          class="sup-remove"
                          onClick={() => {
                            if (
                              confirm(t("Regel verwijderen?", "Remove item?"))
                            )
                              change({
                                ...p,
                                Items: p.Items.filter((x) => x !== i),
                              });
                          }}
                        >
                          {t("Verwijderen", "Remove")}
                        </button>
                      )}
                    </div>
                    <label>
                      {t("Nodig", "Target")}
                      {automatic ? (
                        <strong>
                          {Number.isFinite(goal) ? fmt(goal) : "—"} {unit}
                        </strong>
                      ) : (
                        <input
                          aria-label={title + t(" nodig", " target")}
                          type="number"
                          min="0"
                          max="999999"
                          value={Number.isNaN(i.Goal) ? "" : i.Goal}
                          onInput={(e) =>
                            update(i, { Goal: e.currentTarget.valueAsNumber })
                          }
                        />
                      )}
                    </label>
                    <label>
                      {t("In huis", "In stock")} · {unit}
                      <input
                        aria-label={title + t(" in huis", " in stock")}
                        type="number"
                        step={byPiece(i) ? 1 : 0.01}
                        aria-invalid={byPiece(i) && !Number.isInteger(i.Stock)}
                        min="0"
                        max="999999"
                        value={Number.isNaN(i.Stock) ? "" : i.Stock}
                        onInput={(e) =>
                          update(i, { Stock: e.currentTarget.valueAsNumber })
                        }
                      />
                      {byPiece(i) && !Number.isInteger(i.Stock) && (
                        <small class="short">
                          {t(
                            "Vul een heel aantal in.",
                            "Enter a whole number.",
                          )}
                        </small>
                      )}
                    </label>
                    {(i.Date ||
                      i.Name ||
                      [
                        "water",
                        "food",
                        "pet",
                        "gel",
                        "wipes",
                        "paste",
                        "first",
                        "babyfood",
                        "medicine",
                        "batteries",
                        "tampons",
                        "pads",
                      ].includes(i.ID)) && (
                      <label>
                        {t("Houdbaar tot", "Expiry date")}
                        <input
                          type="date"
                          aria-label={
                            title + t(" houdbaar tot", " expiry date")
                          }
                          value={i.Date}
                          onInput={(e) =>
                            update(i, { Date: e.currentTarget.value })
                          }
                        />
                        {soon && (
                          <small class="short">
                            {expired
                              ? t("Datum verstreken", "Past date")
                              : t("Binnen 30 dagen", "Within 30 days")}
                          </small>
                        )}
                      </label>
                    )}
                  </div>
                </div>
              ),
            )}
            <form
              class="sup-add"
              onSubmit={(e) => {
                e.preventDefault();
                if (!name.trim() || p.Items.length >= 90) return;
                change({
                  ...p,
                  Items: [...p.Items, item(crypto.randomUUID(), name.trim())],
                });
                rename("");
              }}
            >
              <input
                aria-label={t("Eigen artikel", "Custom item")}
                maxLength={60}
                value={name}
                onInput={(e) => rename(e.currentTarget.value)}
                placeholder={t(
                  "Eigen artikel, bv. babyvoeding",
                  "Custom item, e.g. baby food",
                )}
              />
              <button disabled={!name.trim() || p.Items.length >= 90}>
                {t("Toevoegen", "Add")}
              </button>
            </form>
          </>
        )}
        <p>
          {t(
            "Basislijst. Denk ook aan persoonlijke benodigdheden en extra drinkwater voor dieren. Een opgeslagen plan is een leesbaar bestand op de schijf.",
            "Starter list. Consider personal needs and extra drinking water for pets. Saved plans are readable files on the drive.",
          )}
        </p>
        {p.Revision && writable && (
          <button
            class="wk-remove"
            onClick={() => {
              if (
                confirm(
                  t(
                    "Opgeslagen plan en huidige invoer definitief wissen?",
                    "Permanently delete the saved plan and current entries?",
                  ),
                )
              )
                void request("delete");
            }}
          >
            {t("Plan verwijderen", "Delete plan")}
          </button>
        )}
      </fieldset>
      <details>
        <summary>{t("Bronnen en licentie", "Sources and licence")}</summary>
        <p>
          <a
            href="https://crisiscentrum.be/nl/wat-kan-jij-doen/maak-een-noodpakket/een-noodpakket-bij-je-thuis"
            target="_blank"
            rel="noreferrer"
          >{" "}{uiText("Nationaal Crisiscentrum · Een noodpakket bij je thuis ↗")}{" "}</a>
        </p>
        <p>{" "}{uiText("Denk vooruit ·")}{" "}
          <a
            href="https://www.denkvooruit.nl/bereid-je-voor/stel-je-noodpakket-samen"
            target="_blank"
            rel="noreferrer"
          >{" "}{uiText("Stel je noodpakket samen ↗")}{" "}</a>
        </p>
        <p>
          <a
            href="https://www.bbk.bund.de/DE/Service/LeichteSprache/LS-Ratgeber/So-koennen-vorbereiten/Essen-und-Trinken/essen-trinken-bevorraten_node.html"
            target="_blank"
            rel="noreferrer"
          >{" "}{uiText("BBK · Essen und Trinken ↗")}{" "}</a>{" "}
          ·{" "}
          <a
            href="https://www.dsb.no/en/Safe-everyday-life/Self-preparedness/How-to-store-drinking-water/"
            target="_blank"
            rel="noreferrer"
          >{" "}{uiText("DSB · Drinking water ↗")}{" "}</a>
        </p>
        <p>{uiText("Emergency Supply Tracker · 1fc0c98")}</p>
        <pre>{license}</pre>
      </details>
    </section>
  );
}
