import {displayNames, intlLocales} from "./intl.ts";
import {translatePair as uiPair, uiText} from "./i18n.ts";
import { LibraryLink } from "./library-link";
import { useId, useState } from "preact/hooks";
import type { Book } from "./wiki";
import shapes from "./countries.json";
import countryCodes from "./map-country-codes.json";
import "./maps.css";
type Picker = {
  removeButton: (book: Book) => import("preact").ComponentChildren;
  books: Book[];
  installed: Set<string>;
  queued: Set<string>;
  pending: { ID: string; Received: number }[];
  budget: number;
  disabled: boolean;
  locale: string;
  submit: (ids: string[]) => void;
};
export function MapPicker({
  books,
  installed,
  queued,
  pending,
  budget,
  disabled,
  removeButton,
  locale,
  submit,
}: Picker) {
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  const [choice, select] = useState<Record<string, string>>({});
  const [q, search] = useState("");
  const partialPattern = useId();
  const fmt = (n: number) =>
    n.toLocaleString(intlLocales(locale), { maximumFractionDigits: 2 });
  const size = (n: number) =>
    n >= 1e9 ? fmt(n / 1e9) + " GB" : n >= 1e6 ? fmt(n / 1e6) + " MB" : n >= 1e3 ? fmt(n / 1e3) + " kB" : fmt(n) + " B";
  const allMaps = [
    ...new Map(
      books
        .filter((b) => b.Format === "PMTILES")
        .sort((a, b) => a.Date.localeCompare(b.Date))
        .map((b) => [b.LegacyMap ? "legacy:" + b.ID : "current:" + b.Name, b]),
    ).values(),
  ].sort((a,b) => ["compact", "standard", "full", "world"].indexOf(a.Purpose || "") - ["compact", "standard", "full", "world"].indexOf(b.Purpose || ""));
  const maps = allMaps.filter(b => !b.LegacyMap);
  const [wet, showWater] = useState(false);
  const water = [
    ...new Map(
      books
        .filter((b) => b.Category === "maps" && b.Format === "GZ")
        .sort((a, b) => a.Date.localeCompare(b.Date))
        .map((b) => [b.Name, b]),
    ).values(),
  ];
  const currentWorldMap = maps.find(b => b.Name === "map-world6") || maps.find(b => b.Purpose === "world");
  const worldMap = currentWorldMap && (installed.has(currentWorldMap.ID) || queued.has(currentWorldMap.ID)) ? currentWorldMap
    : allMaps.find(b => b.LegacyMap && b.Purpose === "world" && installed.has(b.ID))
      || allMaps.find(b => b.LegacyMap && b.Purpose === "world" && queued.has(b.ID)) || currentWorldMap;
  const areas = [...new Set(maps.filter(b => b.Purpose !== "world" && b.Country !== "WLD").map((b) => b.Country!))].sort((a,b) => (maps.find(m => m.Country === a)?.Title || a).localeCompare(maps.find(m => m.Country === b)?.Title || b, locale));
  const blocked = (b: Book) => installed.has(b.ID) || queued.has(b.ID);
  const chosen = maps.filter((b) => choice[b.Country!] === b.ID && !blocked(b) && !allMaps.some(old => old.LegacyMap && old.Country === b.Country && old.Purpose === b.Purpose && blocked(old)));
  chosen.push(...water.filter((b) => choice[b.Name] === b.ID && !blocked(b)));
  const regions = [...new Set(water.map((b) => b.Country!))];
  const countryName = (country: string) => {
    const code = (countryCodes as Record<string,string>)[country.split("-")[0]];
    return maps.find(b => b.Country === country)?.Title || (code ? displayNames(locale,{type:"region"}).of(code) : country) || country;
  };
  const missingBases = regions.filter(
    (country) =>
      chosen.some((b) => b.Format === "GZ" && b.Country === country) &&
      !maps.some(
        (b) => (b.Purpose === "world" || b.Country?.split("-")[0] === country.split("-")[0]) && (blocked(b) || chosen.includes(b)),
      ),
  );
  const remaining = (b: Book) =>
    Math.max(0, b.Size - (pending.find((p) => p.ID === b.ID)?.Received || 0));
  const total = chosen.reduce((n, b) => n + remaining(b), 0);
  function toggle(b: Book) {
    if (!blocked(b))
      select({
        ...choice,
        [b.Country!]: choice[b.Country!] === b.ID ? "" : b.ID,
      });
  }
  const names: Record<string, string> = {
    compact: t("Compact", "Compact"),
    standard: t("Standaard", "Standard"),
    full: t("Uitgebreid", "Full"),
    world: t("Overzicht", "Overview"),
  };
  const detail = (book: Book) => ({compact:12, standard:14, full:15, world:6}[book.Purpose || ""] || 0);
  const detailKey = (zoom:number) => zoom >= 15 ? "full" : zoom >= 14 ? "standard" : "compact";
  const detailColors = {compact:"#bddbc2", standard:"#70aa82", full:"#2f7056"};
  const worldRegionName = displayNames(locale,{type:"region"}).of("001");
  const worldTitle = worldRegionName && worldRegionName !== "001" ? worldRegionName + " · " + names.world : worldMap?.Title || names.world;
  const filtered = areas.filter((c) =>
    maps.some(
      (b) =>
        b.Country === c &&
        b.Title.toLowerCase().includes(q.trim().toLowerCase()),
    ),
  );
  return (
    <div class="map-picker">
      <h2>{t("Kaarten toevoegen", "Add maps")}</h2>
      <div class="water-tabs">
        {[false, true].map((w) => (
          <button aria-pressed={wet === w} onClick={() => showWater(w)}>
            {w
              ? t("Waterlagen", "Water layers")
              : t("Landkaarten", "Land maps")}
          </button>
        ))}
      </div>
      {wet ? (
        <section>
          <p>
            {t(
              "Kies per land de lagen die je offline wilt bewaren. Alleen voor oriëntatie. Geen navigatiekaart.",
              "Choose the layers to keep offline for each country. For orientation only. Not a navigation chart.",
            )}
          </p>
          <input class="water-search" type="search" aria-label={t("Waterlagen", "Water layers")} placeholder={t("Zoek een kaart", "Search maps")} value={q} onInput={e => search(e.currentTarget.value)}/>
          <div class="water-region-list">
          {regions.filter(country => !q.trim() || countryName(country).toLowerCase().includes(q.trim().toLowerCase()) || water.some(b => b.Country === country && b.Title.toLowerCase().includes(q.trim().toLowerCase()))).map((country) => (
            <div key={country}>
              <h3>{countryName(country)}</h3>
              {water
                .filter((b) => b.Country === country)
                .map((b) => (
                  <div class="catalog-entry" key={b.ID}>
                    <label class="water-row">
                      <input
                        type="checkbox"
                        disabled={blocked(b)}
                        checked={blocked(b) || choice[b.Name] === b.ID}
                        onChange={(e) =>
                          select({
                            ...choice,
                            [b.Name]: e.currentTarget.checked ? b.ID : "",
                          })
                        }
                      />
                      <span>
                        <b>{b.Title}</b>
                        <br />
                        <small>
                          {[b.Publisher, b.Date, b.License]
                            .filter(Boolean)
                            .join(" · ")}
                        </small>
                      </span>
                      <span class="water-status">
                        {installed.has(b.ID)
                          ? size(b.Size)
                          : queued.has(b.ID)
                            ? t("In wachtrij", "Queued")
                            : size(b.Size)}
                      </span>
                    </label>
                    {installed.has(b.ID) && (
                      <LibraryLink book={b} locale={locale} />
                    )}
                    {removeButton(b)}
                  </div>
                ))}
            </div>
          ))}
          </div>
          <small>
            {t(
              "De groottes tonen de opslagruimte na verwerking. De download bij de aanbieder kan groter zijn.",
              "Sizes show disk space after processing. Downloads from the provider may be larger.",
            )}
          </small>
        </section>
      ) : (
        <>
          <p>
            {t(
              "Kies per land of regio een kaart. Grote landen bestaan soms uit meerdere delen; selecteer elk gewenst deel. Je kunt ook de wereldkaart toevoegen.",
              "Choose a map for each country or region. Large countries may have several parts; select each part you want. You can also add the world map.",
            )}
          </p>
          <div class="map-options">
            <div class="map-country-overview">
              <svg viewBox="0 -35 700 780" role="group" aria-label={t("Kaartgebied", "Map area")}>
                <defs>
                  {(["compact", "standard", "full"] as const).map(level => <pattern key={level} id={partialPattern + "-" + level} width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
                    <rect width="8" height="8" fill="#f0f5ef" />
                    <rect width="4" height="8" fill={detailColors[level]} />
                  </pattern>)}
                </defs>
                {Object.entries(shapes).map(([id, path]) => {
                  const countryMaps = maps.filter(m => !m.ManualOnly && (m.Country === id || m.Country?.startsWith(id + "-")));
                  const manualInstalled = allMaps.some(m => m.ManualOnly && (m.Country === id || m.Country?.startsWith(id + "-")) && installed.has(m.ID));
                  const countryAreas = [...new Set(countryMaps.map(m => m.Country!))];
                  const parts = countryAreas.map(area => countryMaps.find(m => m.Country === area && m.Purpose === "standard") || countryMaps.find(m => m.Country === area)!);
                  const installedAreas = countryAreas.filter(area => allMaps.some(m => m.Country === area && installed.has(m.ID)));
                  const queuedAreas = countryAreas.filter(area => allMaps.some(m => m.Country === area && queued.has(m.ID)));
                  const availableParts = parts.filter(m => !installedAreas.includes(m.Country!) && !queuedAreas.includes(m.Country!));
                  const hasSelection = maps.some(m => (m.Country === id || m.Country?.startsWith(id + "-")) && chosen.includes(m));
                  const allInstalled = countryAreas.length > 0 && installedAreas.length === countryAreas.length;
                  const partlyInstalled = (installedAreas.length > 0 || manualInstalled) && !allInstalled;
                  const areaDetails = installedAreas.map(area => Math.max(...allMaps.filter(m => m.Country === area && installed.has(m.ID)).map(detail)));
                  const installedDetail = allInstalled ? Math.min(...areaDetails) : Math.max(0, ...allMaps.filter(m => (m.Country === id || m.Country?.startsWith(id + "-")) && installed.has(m.ID)).map(detail));
                  const installedLevel = detailKey(installedDetail);
                  const selected = countryAreas.length > 0 && countryAreas.every(area => installedAreas.includes(area) || queuedAreas.includes(area) || chosen.some(m => m.Country === area));
                  const b = parts[0];
                  const chooseParts = () => {
                    if (!availableParts.length) return;
                    search("");
                    select(old => ({...old, ...Object.fromEntries(availableParts.map(m => [m.Country!, selected ? "" : old[m.Country!] || m.ID]))}));
                  };
                  const country = (countryCodes as Record<string,string>)[id];
                  const label = country && country !== "-99" ? displayNames(locale, {type:"region"}).of(country) : b?.Title;
                  const status = installedAreas.length ? t("In bibliotheek", "In library") + (partlyInstalled ? ` · ${installedAreas.length}/${countryAreas.length}` : "") : manualInstalled ? t("In bibliotheek", "In library") : queuedAreas.length ? t("In wachtrij", "Queued") : hasSelection ? t("Geselecteerd", "Selected") : "";
                  const accessibleLabel = [label, status, installedDetail ? names[installedLevel] : ""].filter(Boolean).join(" · ");
                  return (
                    <path
                      key={id}
                      d={path}
                      class={[b ? "available" : "", hasSelection ? "selected" : "", allInstalled ? "installed" : partlyInstalled ? "installed-partial" : "", queuedAreas.length ? "queued" : ""].filter(Boolean).join(" ")}
                      style={allInstalled ? {fill:detailColors[installedLevel]} : partlyInstalled ? {fill:`url(#${partialPattern}-${installedLevel})`} : undefined}
                      data-map-detail={installedDetail ? installedLevel : undefined}
                      data-country={id}
                      role={b ? "button" : undefined}
                      {...(b ? {tabindex:0} : {})}
                      aria-label={b ? accessibleLabel : undefined}
                      aria-pressed={b ? selected ? true : installedAreas.length || manualInstalled || queuedAreas.length || hasSelection ? "mixed" : false : undefined}
                      aria-disabled={b && !availableParts.length ? true : undefined}
                      onClick={chooseParts}
                      onKeyDown={e => { if(b && (e.key === "Enter" || e.key === " ")) { e.preventDefault(); chooseParts(); } }}
                    ><title>{accessibleLabel}</title></path>
                  );
                })}

              </svg>
              <div class="map-state-key">
                <b>{t("In bibliotheek", "In library")}:</b>
                <span class="map-key-compact">{names.compact}</span>
                <span class="map-key-standard">{names.standard}</span>
                <span class="map-key-full">{names.full}</span>
                <span class="map-key-selected">{t("Geselecteerd", "Selected")}</span>
                <span class="map-key-queued">{t("In wachtrij", "Queued")}</span>
              </div>
              <small>{uiText("Natural Earth · Protomaps · © OpenStreetMap")}</small>
              <p>
                {t(
                  "Compact tot zoom 12, Standaard tot 14 en Uitgebreid tot 15, waar beschikbaar. Wereldbasis tot zoom 6. Geen routes of huisnummerindex.",
                  "Compact to zoom 12, Standard to 14 and Full to 15, where available. World overview to zoom 6. No routing or house number index.",
                )}
              </p>
            </div>
            <div class="map-choice-panel">
              {worldMap && <div class="map-world-choice">
                <button type="button" class={"map-world-button" + (installed.has(worldMap.ID) ? " is-installed" : queued.has(worldMap.ID) ? " is-queued" : "")} data-map={worldMap.Name}
                  disabled={blocked(worldMap)} aria-pressed={blocked(worldMap) || choice[worldMap.Country!] === worldMap.ID}
                  title={[worldMap.Title, worldMap.Publisher, worldMap.Date, worldMap.Description].filter(Boolean).join(" · ")}
                  onClick={() => toggle(worldMap)}>
                  <span>{installed.has(worldMap.ID) && <span aria-hidden="true">✓ </span>}{worldTitle} · {t("Zoom", "Zoom")} 6</span>
                  <small>{installed.has(worldMap.ID) ? t("In bibliotheek", "In library") : queued.has(worldMap.ID) ? t("In wachtrij", "Queued") : size(remaining(worldMap))}</small>
                </button>
                {installed.has(worldMap.ID) && <div class="map-edition-actions"><LibraryLink book={worldMap} locale={locale}/>{removeButton(worldMap)}</div>}
              </div>}
              <input
                type="search"
                aria-label={t("Kaartgebied", "Map area")}
                placeholder={t("Zoek een kaart", "Search maps")}
                value={q}
                onInput={(e) => search(e.currentTarget.value)}
              />
              <div class="map-choice-list" role="region" aria-label={t("Kaarten", "Maps")} tabIndex={0}>
              {!filtered.length && (
                <p>{t("Geen gebieden gevonden.", "No matching areas.")}</p>
              )}
              {filtered.map((c) => {
                const rows = maps.filter((b) => b.Country === c).map(b => blocked(b) ? b : allMaps.find(old => old.LegacyMap && old.Country === c && old.Purpose === b.Purpose && installed.has(old.ID)) || allMaps.find(old => old.LegacyMap && old.Country === c && old.Purpose === b.Purpose && queued.has(old.ID)) || b);
                const regionalInstalled = allMaps.filter(b => b.LegacyMap && b.Country?.startsWith(c + "-") && installed.has(b.ID));
                return (
                  <div class="map-region" key={c}>
                    <b class="map-area-title">{rows[0].Title}{rows[0].ManualOnly && <small class="map-area-note">{t("Handmatig", "Manual")}</small>}</b>
                    <div class="map-editions">
                      {rows.map((b) => (
                        <div key={b.ID} class="map-edition">
                          <button
                            type="button"
                            class={"map-edition-choice" + (installed.has(b.ID) ? " is-installed" : queued.has(b.ID) ? " is-queued" : "")}
                            data-map={b.Name}
                            disabled={blocked(b)}
                            aria-pressed={installed.has(b.ID) || queued.has(b.ID) || choice[c] === b.ID}
                            title={[b.Title, names[b.Purpose!], size(b.Size), b.Publisher, b.Date, b.Description, installed.has(b.ID) ? t("In bibliotheek", "In library") : queued.has(b.ID) ? t("In wachtrij", "Queued") : ""].filter(Boolean).join(" · ")}
                            onClick={() => toggle(b)}
                          >
                            <span class="map-edition-name">{installed.has(b.ID) && <span aria-hidden="true">✓ </span>}{names[b.Purpose!]}</span>
                            <small>
                              {installed.has(b.ID)
                                ? t("In bibliotheek", "In library")
                                : queued.has(b.ID)
                                  ? t("In wachtrij", "Queued")
                                  : size(b.Size)}
                            </small>
                          </button>
                          {installed.has(b.ID) && <div class="map-edition-actions">
                            <LibraryLink book={b} locale={locale}><span aria-hidden="true">↗</span><span class="map-action-label">{t("Kaart openen", "Open map")}</span></LibraryLink>
                            {removeButton(b)}
                          </div>}
                        </div>
                      ))}
                    </div>
                    {regionalInstalled.length > 0 && <details class="map-legacy-regions"><summary>{t("In bibliotheek", "In library")} · {regionalInstalled.length}</summary>{regionalInstalled.map(old => <div key={old.ID}><small>{old.Title} · {names[old.Purpose!]}</small><div class="map-edition-actions"><LibraryLink book={old} locale={locale}/>{removeButton(old)}</div></div>)}</details>}
                  </div>
                );
              })}
              </div>
            </div>
          </div>
        </>
      )}
      <div class="map-submit">
        <div aria-live="polite">
          {missingBases.length > 0 && (
            <p>
              {t("Kies ook een landkaart voor", "Also choose a base map for")}{" "}
              {missingBases.map(countryName).join(", ")}
            </p>
          )}
          {chosen.length > 0 && (
            <small>
              {chosen.map((b) => b.Title).join(" · ")}
              <br />
            </small>
          )}
          {chosen.some((b) => b.Format === "GZ")
            ? t("Benodigde ruimte", "Space needed")
            : t("Te downloaden", "To download")}{" "}
          · <b>{size(total)}</b>
          <br />
          {total + 2097152 > budget && total > 0
            ? t("Te weinig vrije ruimte", "Not enough space")
            : fmt((budget - total) / 1e9) +
              " GB " +
              t("daarna vrij", "free afterwards")}
        </div>
        <button
          class="switch"
          disabled={
            missingBases.length > 0 ||
            disabled ||
            !chosen.length ||
            total + 2097152 > budget
          }
          onClick={() => submit(chosen.map((b) => b.ID))}
        >
          {t("Downloaden", "Download")} ({chosen.length})
        </button>
      </div>
    </div>
  );
}
