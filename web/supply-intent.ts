import {intlLocales} from "./intl.ts";
type Translate = (nl: string, en: string) => string;
type Line = {
  ID: string;
  Name: string;
  Stock: number;
  Date: string;
  Target: number;
  Missing: number;
  Expired: boolean;
  Expiring: boolean;
};
export type SupplyReport = { Revision: string; Days: number; Items: Line[] };
type Intent =
  | { kind: "list" | "missing" | "expiry" | "help" }
  | { kind: "item"; name: string }
  | { kind: "set"; name: string; stock: number; unit: string };

// Only a complete command typed by the user can request a change.
export function supplyIntent(question: string): Intent | undefined {
  if (question.length > 420 || /[\r\n]/.test(question)) return;
  const q = question
    .trim()
    .toLowerCase()
    .replace(/\s+/gu, " ")
    .replace(/[?!.]+$/, "")
    .replace(/^(?:kun je|kan je|can you|could you|please) /, "");
  const set = q.match(
    /^(?:(?:zet|wijzig) (?:de |mijn )?voorraad (?:van )?(.+?) (?:op|naar)|zet (.+?) in (?:de |mijn )?voorraad op|set (?:my )?(?:stock|inventory|supplies) (?:of )?(.+?) to|set (?:my )?(.+?) (?:stock|inventory) to) (\d{1,6}(?:[.,]\d{1,2})?)(?: ?(l|liters?|litres?|stuks?|pcs|pakken|rollen|dagporties|rolls|packs|daily rations))?$/,
  );
  if (set)
    return {
      kind: "set",
      name: set[1] || set[2] || set[3] || set[4],
      stock: Number(set[5].replace(",", ".")),
      unit: set[6] || "",
    };
  if (
    /^(?:toon|bekijk|geef|laat zien) (?:de |mijn )?voorraad(?:planner)?$|^wat (?:heb ik (?:nog )?(?:op|in mijn) voorraad|zit er in mijn voorraad)$|^(?:show|list|check)(?: me)? (?:my |the )?(?:supplies|stock|inventory|supply plan)$|^what do i have in stock$/.test(
      q,
    )
  )
    return { kind: "list" };
  if (
    /^(?:wat (?:mis ik|ontbreekt er?|ontbreekt|kom ik tekort|moet ik (?:nog )?(?:kopen|aanvullen)) (?:in|aan|voor) (?:mijn |de )?voorraad|toon (?:mijn |de )?boodschappenlijst|what(?:'s| is) missing (?:from|in) my (?:supplies|stock|inventory)|show my shopping list)$/.test(
      q,
    )
  )
    return { kind: "missing" };
  if (
    /^(?:wat (?:verloopt|is verlopen|vervalt)(?: er)?(?: binnenkort)? in (?:mijn |de )?voorraad|what (?:expires|is expiring|has expired)(?: soon)? in my (?:supplies|stock|inventory))$/.test(
      q,
    )
  )
    return { kind: "expiry" };
  const item = q.match(
    /^(?:hoeveel (?:liter )?(.+?) heb ik (?:nog )?(?:op|in mijn) voorraad|how (?:much|many) (.+?) do i have in stock)$/,
  );
  if (item) return { kind: "item", name: item[1] || item[2] };
  if (
    /^(?:(?:zet|wijzig|verander|verwijder|verhoog|verlaag|set|change|update|delete|add|voeg) .*(?:voorraad|stock|inventory|supplies)\b|(?:voorraadplanner|supply planner)$)/.test(
      q,
    )
  )
    return { kind: "help" };
}

export function supplyUnit(id: string, t: Translate) {
  return id === "water"
    ? "L"
    : id === "food" || id === "pet"
      ? t("dagporties", "daily rations")
      : id === "paper"
        ? t("rollen", "rolls")
        : ["wipes", "tissues", "babyfood", "medicine"].includes(id)
          ? t("pakken", "packs")
          : t("st.", "pcs");
}
export function supplyNames(t: Translate) {
  const names: Record<string, string> = {
    water: t("Water", "Water"),
    food: t("Houdbaar eten", "Shelf-stable food"),
    pet: t("Dierenvoer", "Pet food"),
    radio: t("Radio op batterijen", "Battery radio"),
    lamp: t("Zaklamp en batterijen", "Torch and batteries"),
    power: t("Opgeladen powerbank", "Charged power bank"),
    first: t("EHBO-set", "First aid kit"),
    warm: t("Warme dekens", "Warm blankets"),
    opener: t("Blikopener", "Can opener"),
    paper: t("Toiletpapier", "Toilet paper"),
    soap: t("Zeep", "Soap"),
    gel: t("Desinfecterende handgel", "Hand sanitiser"),
    wipes: t("Vochtige doekjes", "Wet wipes"),
    tissues: t("Zakdoeken", "Tissues"),
    brush: t("Tandenborstels", "Toothbrushes"),
    paste: t("Tandpasta", "Toothpaste"),
    tampons: t("Tampons", "Tampons"),
    pads: t("Maandverband", "Period pads"),
    diapers: t("Luiers", "Nappies"),
    babyfood: t("Babyvoeding", "Baby food"),
    medicine: t("Persoonlijke medicatie", "Personal medication"),
    batteries: t("Reservebatterijen", "Spare batteries"),
    matches: t("Lucifers of aansteker", "Matches or lighter"),
    whistle: t("Fluitje", "Whistle"),
    contacts: t("Papieren lijst met noodnummers", "Printed emergency contacts"),
    keys: t("Reservesleutels", "Spare keys"),
    hygiene: t("Hygiënepakket", "Hygiene kit"),
  };

  return names;
}

export function describeSupply(
  intent: Intent,
  report: SupplyReport,
  t: Translate,
  numberLocale?: string,
) {
  const nl = (n: string, e: string) => n,
    en = (n: string, e: string) => e;
  const names = supplyNames(t),
    dutch = supplyNames(nl),
    english = supplyNames(en);
  const help = t(
    "Gebruik bijvoorbeeld ‘Toon mijn voorraad’ of ‘Zet mijn voorraad water op 12 liter’.",
    "Try ‘Show my supplies’ or ‘Set my water stock to 12 litres’.",
  );
  if (!report.Revision)
    return {
      text: t(
        "Sla eerst je voorraad op via Hulpmiddelen → Voorraadplanner.",
        "Save your supplies first in Tools → Supply planner.",
      ),
    };
  let rows = report.Items || [];
  const label = (i: Line) =>
    (names[i.ID] || i.Name).replace(/[\r\n\u202a-\u202e\u2066-\u2069]/g, " ");
  const qty = (i: Line, n: number) =>
    n.toLocaleString(intlLocales(numberLocale ?? t("nl-NL", "en-US"))) + " " + supplyUnit(i.ID, t);
  if (intent.kind === "help") return { text: help };
  if (intent.kind === "item" || intent.kind === "set") {
    rows = rows.filter((i) =>
      [dutch[i.ID], english[i.ID], i.Name].some(
        (s) => s && s.toLowerCase() === intent.name,
      ),
    );
    if (rows.length !== 1)
      return {
        text: t(
          "Ik kan dit artikel niet eenduidig vinden. Gebruik de exacte naam uit je voorraadplanner.",
          "I couldn't identify a unique item. Use its exact name from the supply planner.",
        ),
      };
    if (intent.kind === "set") {
      const i = rows[0],
        unit = supplyUnit(i.ID, nl);
      if (
        (intent.unit &&
          !(
            {
              L: ["l", "liter", "liters", "litre", "litres"],
              "st.": ["stuks", "stuk", "pcs"],
              pakken: ["pakken", "packs"],
              rollen: ["rollen", "rolls"],
              dagporties: ["dagporties", "daily rations"],
            } as Record<string, string[]>
          )[unit].includes(intent.unit)) ||
        (!["L", "dagporties"].includes(unit) && !Number.isInteger(intent.stock))
      )
        return {
          text:
            t(
              "Controleer het aantal en de eenheid. ",
              "Check the quantity and unit. ",
            ) + help,
        };
      if (i.Stock === intent.stock)
        return {
          text:
            t("De voorraad staat al op ", "Stock is already set to ") +
            qty(i, i.Stock) +
            ".",
        };
      return {
        text: label(i) + ": " + qty(i, i.Stock) + " → " + qty(i, intent.stock),
        change: { ID: i.ID, Stock: intent.stock, Revision: report.Revision },
      };
    }
  }
  if (intent.kind === "missing") rows = rows.filter((i) => i.Missing > 0);
  if (intent.kind === "expiry")
    rows = rows.filter((i) => i.Expired || i.Expiring);
  if (!rows.length)
    return {
      text:
        intent.kind === "expiry"
          ? t(
              "Geen artikelen verlopen of binnen 30 dagen over datum.",
              "No items expired or expiring within 30 days.",
            )
          : t(
              "Geen tekorten in de opgeslagen voorraad.",
              "No shortages in the saved plan.",
            ),
    };
  return {
    text:
      t("Opgeslagen voorraad voor ", "Saved supplies for ") +
      report.Days +
      t(" dag(en)", " day(s)") +
      "\n\n" +
      rows
        .map(
          (i) =>
            "- " +
            label(i) +
            " · " +
            qty(i, i.Stock) +
            t(" van ", " of ") +
            qty(i, i.Target) +
            (i.Expired
              ? t(" · verlopen ", " · expired ") + i.Date
              : i.Expiring
                ? t(" · verloopt ", " · expires ") + i.Date
                : "") +
            (i.Missing > 0
              ? t(" · tekort ", " · short ") + qty(i, i.Missing)
              : ""),
        )
        .join("\n"),
  };
}
