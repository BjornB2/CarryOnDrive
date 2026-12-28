import {displayNames} from "./intl.ts";
import {translatePair as uiPair} from "./i18n.ts";
import { useEffect, useState } from "preact/hooks";
import type { Preferences } from "./settings";
export type Series = {
  Name: string;
  Category: string;
  Title: string;
  Language: string;
  Installed: boolean;
};
export type Overview = {
  ID: string;
  Installed: number;
  Updates: number;
  Available: number;
  Series: Record<string, Series>;
  Coverage: Record<string, string[]>;
  InvalidCoverage: boolean;
};
export type Geography = { prefs: Preferences; regions: Record<string, string> };
export function useOverview(session: string, revision: string | null) {
  const [data, set] = useState<Overview>();
  const [failed, fail] = useState(false);
  useEffect(() => {
    if (revision === null) return;
    let alive = true;
    fetch("/api/library", { method: "POST", headers: { "X-Session": session } })
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((value) => {
        if (alive) {
          set(value);
          fail(false);
        }
      })
      .catch(() => {
        if (alive) fail(true);
      });
    return () => {
      alive = false;
    };
  }, [session, revision]);
  return { data, failed };
}
export function Suggestions({
  prefs,
  regions,
  data,
  open,
}: { data: Overview; open: (s: Series) => void } & Geography) {
  const locale = prefs.Language;
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  const names = displayNames(locale, { type: "region" });
  const languages = displayNames(locale, { type: "language" });
  const countries = prefs.Countries;
  const rows = new Map<string, { s: Series; scope: string }>();
  function add(scope: string, label: string) {
    for (const id of data.Coverage[scope] ?? []) {
      const s = data.Series[id];
      if (s && !rows.has(id)) rows.set(id, { s, scope: label });
    }
  }
  const missing = countries.filter(
    (c) => !data.Coverage[c]?.some((id) => data.Series[id]),
  );
  for (const c of countries) add(c, names.of(c) || c);
  for (const region of new Set(countries.map((c) => regions[c]))) {
    if (region && data.Coverage[region])
      add(region, names.of(region) || region);
  }
  const global = t("Internationaal", "International");
  const wiki = Object.values(data.Series).filter(
    (s) => s.Category === "wikipedia" && s.Name.endsWith("_all"),
  );
  const preferred = prefs.Preferred.flatMap((code) =>
    wiki.filter((s) => s.Language === code),
  );
  for (const s of (preferred.length
    ? preferred
    : wiki.filter((s) => s.Language === "eng")
  ).slice(0, 3)) {
    if (!rows.has(s.Name)) rows.set(s.Name, { s, scope: global });
  }
  if (
    !data.Available ||
    (!rows.size && !missing.length && !data.InvalidCoverage)
  )
    return null;
  return (
    <div class="suggestions">
      <h2>{t("Aanbevolen titels", "Suggested titles")}</h2>
      {data.InvalidCoverage && (
        <p role="alert">
          {t(
            "Het extra landenbestand is ongeldig.",
            "The additional country file is invalid.",
          )}
        </p>
      )}
      {missing.length > 0 && (
        <p>
          {t("Nog geen lokale selectie voor ", "No local selection yet for ")}
          {missing.map((c) => names.of(c)).join(", ")}.
        </p>
      )}
      {[...rows.values()].map(({ s, scope }) => (
        <button key={s.Name} data-series={s.Name} onClick={() => open(s)}>
          <span>
            <b>
              {s.Category === "maps"
                ? t("Kaart van ", "Map of ") + scope
                : s.Category === "wikipedia"
                  ? "Wikipedia"
                  : s.Title}
            </b>
            <small>
              {s.Category === "maps" ? "Kiwix Maps" : scope} ·{" "}
              {s.Language.split(",")
                .map((c) => {
                  try {
                    return languages.of(c.trim());
                  } catch {
                    return c;
                  }
                })
                .join(", ")}
              {s.Installed && t(" · In bibliotheek", " · In library")}
            </small>
          </span>
          <span aria-hidden="true">→</span>
        </button>
      ))}
    </div>
  );
}
