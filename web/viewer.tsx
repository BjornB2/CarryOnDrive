import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, uiText, loadLocale, normalizeLocale} from "./i18n.ts";
import { JourneyTools } from "./journeys";
import { addWater, waterLayerKey, type WaterHit } from "./water";
import { useEffect, useRef, useState } from "preact/hooks";
import type { Book } from "./wiki";
import { PMTiles, tileIdToZxy } from "pmtiles";
import { VectorTile } from "@mapbox/vector-tile";
import { PbfReader } from "pbf";
import type { Map as GLMap, Marker, LayerSpecification } from "maplibre-gl";
import "maplibre-gl/dist/maplibre-gl.css";

type Hit = { town?: string; name: string; kind: string; pos: [number, number] };
const layers: LayerSpecification[] = [
  { id: "paper", type: "background", paint: { "background-color": "#f6f2e8" } },
  {
    id: "green",
    type: "fill",
    source: "local",
    "source-layer": "landuse",
    filter: [
      "in",
      "kind",
      "forest",
      "wood",
      "park",
      "nature_reserve",
      "grass",
      "garden",
    ],
    paint: { "fill-color": "#cedfc4" },
  },
  {
    id: "water",
    type: "fill",
    source: "local",
    "source-layer": "water",
    paint: { "fill-color": "#a8d7e8" },
  },
  {
    id: "houses",
    type: "fill",
    source: "local",
    "source-layer": "buildings",
    paint: { "fill-color": "#d9d3ca" },
  },
  {
    id: "roads",
    type: "line",
    source: "local",
    "source-layer": "roads",
    paint: {
      "line-color": [
        "match",
        ["get", "kind"],
        "highway",
        "#e6a668",
        "major_road",
        "#efce87",
        "#fff",
      ],
      "line-width": ["interpolate", ["linear"], ["zoom"], 6, 0.5, 13, 2, 17, 9],
    },
  },
  {
    id: "borders",
    type: "line",
    source: "local",
    "source-layer": "boundaries",
    paint: { "line-color": "#846981", "line-dasharray": [3, 2] },
  },
  ...(["roads", "places"] as const).map((key): LayerSpecification => ({
    id: key + "-text",
    type: "symbol",
    source: "local",
    "source-layer": key,
    minzoom: key === "roads" ? 13 : 0,
    layout: {
      "symbol-placement": key === "roads" ? "line" : "point",
      "text-field": ["get", "name"],
      "text-font": ["sans-serif"],
      "text-size": key === "roads" ? 12 : 15,
      "text-padding": 5,
    },
    paint: {
      "text-color": "#253e50",
      "text-halo-color": "#fff",
      "text-halo-width": 1.5,
    },
  })),
];
const centers: Record<string, [number, number, number]> = {
  REG: [5.69, 50.85, 13],
  NLD: [5.3, 52.12, 6],
  BEL: [4.45, 50.85, 7],
  DEU: [10.4, 51, 5],
  WLD: [5, 40, 2],
};
export function IndexStatus({
  book: b,
  locale,
}: {
  book: Book;
  locale: string;
}) {
  if (!b.StreetIndex) return null;
  return (
    <div class="street-status" role="status">
      {b.StreetIndex === "loading" ? (
        <>
          <progress
            aria-label={uiPair(locale, "Straatnamen indexeren", "Indexing streets")}
          />
          {b.Title} · {uiPair(locale, "Straatnamen indexeren…", "Indexing streets…")}{" "}
          {b.IndexedTiles && b.IndexedTiles > 1
            ? b.IndexedTiles.toLocaleString(intlLocales(locale)) +
              (uiPair(locale, " tegels verwerkt", " tiles processed"))
            : ""}
        </>
      ) : b.StreetIndex === "ready" ? (
        uiPair(locale, "Straatindex gereed", "Street index ready")
      ) : (
        b.Title +
        (uiPair(locale, " · Straatindex niet beschikbaar. Controleer schrijfrechten en vrije ruimte.", " · Street index unavailable. Check write access and disk space."))
      )}
    </div>
  );
}
export function MapViewer({
  water, item, request,
  books,
  session,
  locale,
}: {
  request?: import("./map-target").MapTarget;
  water: Book[]; item?:import("./library-link").Destination;
  books: Book[];
  session: string;
  locale: string;
}) {
  const [drawing, drawingNow] = useState(false);
  const [all, allAreas] = useState(!!request?.query);
  const requestedWaterCountry = water.find(w => w.ID === item?.ID)?.Country?.split("-")[0];
  const [id, choose] = useState(item?.Format === "GZ" ? books.find(b => b.Country?.split("-")[0] === requestedWaterCountry)?.ID || books.find(b => b.Country === "WLD")?.ID || "" : item?.ID || "");
  const b = books.find((m) => m.ID === id) || books[0];
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  const [mode, setMode] = useState(request?.water || item?.Format === "GZ" ? "water" : "land");
  const marine = mode !== "land";
  const [waterHits, indexWater] = useState<WaterHit[]>([]);
  const [hidden, hide] = useState<string[]>([]);
  const [missing, missingWater] = useState<string[]>([]);
  const [coverage, coverageMessage] = useState("");
  const [zoom, setZoom] = useState(0);
  const [ready, setReady] = useState(false);
  const engine = useRef<typeof import("maplibre-gl") | null>(null);
  const active = useRef<GLMap | null>(null);
  const archiveKey = [...books, ...water].map((x) => x.ID).join("|");
  const node = useRef<HTMLDivElement>(null);
  const focus = useRef<((h: Hit) => void) | undefined>(undefined);
  const initialPosition = useRef(request?.pos);
  useEffect(() => {
    const pos = initialPosition.current;
    if (!ready || !pos || !focus.current) return;
    initialPosition.current = undefined;
    focus.current({ name: [pos[1], pos[0]].join(", "), kind: "WGS84", pos });
  }, [ready]);
  const [towns, setTowns] = useState<Hit[]>([]),
    [near, setNear] = useState<Hit[]>([]),
    [q, query] = useState(request?.query || ""),
    [error, fail] = useState(false),
    [loading, busy] = useState(true);
  const regions = books.filter((x) => x.StreetIndex === "ready");
  const searchIDs = JSON.stringify(
    (all ? regions : regions.filter((x) => x.ID === b?.ID)).map((x) => x.ID),
  );
  const worker = useRef<Worker | null>(null);
  const [found, results] = useState<{
    query: string;
    hits: Hit[];
    error?: boolean;
  }>({ query: "", hits: [] });
  const [gps, locationMessage] = useState("");
  useEffect(() => {
    results({ query: "", hits: [] });
    locationMessage("");
    if (searchIDs === "[]") return;
    const w = new Worker(new URL("./streets.js", import.meta.url), {
      type: "module",
    });
    worker.current = w;
    w.onmessage = (e) => results(e.data);
    return () => {
      w.terminate();
      worker.current = null;
    };
  }, [b?.ID, searchIDs]);
  useEffect(() => {
    if (q.trim().length < 2 || !worker.current) return;
    const timer = setTimeout(
      () =>
        worker.current?.postMessage({
          query: q,
          session,
          ids: JSON.parse(searchIDs),
        }),
      180,
    );
    return () => clearTimeout(timer);
  }, [q, b?.ID, searchIDs, session]);
  useEffect(() => {
    if (!b || !node.current) return;
    const el = node.current,
      abort = new AbortController(),
      signal = abort.signal;
    let map: GLMap | undefined,
      marker: Marker | undefined,
      cleanup = () => {},
      generation = 0;
    const openArchive = (book: Book) =>
      new PMTiles({
        getKey: () => book.ID,
        getBytes: async (offset, length, s) => {
          const res = await fetch("/api/map-range", {
            method: "POST",
            headers: {
              "X-Session": session,
              "Content-Type": "application/json",
            },
            body: JSON.stringify({ ID: book.ID, offset, length }),
            signal: s ? AbortSignal.any([signal, s]) : signal,
          });
          if (!res.ok) throw Error("Map unavailable");
          return { data: await res.arrayBuffer() };
        },
      });
    const archive = openArchive(b);
    const onError = () => {
      if (!signal.aborted) fail(true);
    };
    setTowns([]);
    setNear([]);
    fail(false);
    busy(true);
    delete el.dataset.ready;
    async function index(
      z: number,
      x: number,
      y: number,
      local: boolean,
      hits: Map<string, Hit>,
    ) {
      const data = await archive.getZxy(z, x, y, signal);
      if (!data) return;
      const tile = new VectorTile(new PbfReader(new Uint8Array(data.data)));
      for (const key of local ? ["roads", "pois", "places"] : ["places"]) {
        const l = tile.layers[key];
        for (let i = 0; i < (l?.length || 0); i++) {
          const f = l.feature(i),
            p = f.properties;
          const kind = String(p.kind || "");
          const name = String(
            p.name || (key === "pois" ? kind : ""),
          ).replaceAll("_", " ");
          if (!name) continue;
          const k = key + name + (key === "roads" ? "" : x + "," + y + i);
          if (hits.has(k)) continue;
          const g = f.toGeoJSON(x, y, z).geometry;
          const c =
            g.type === "LineString"
              ? g.coordinates
              : g.type === "MultiLineString"
                ? g.coordinates[0]
                : null;
          const point =
            g.type === "Point" ? g.coordinates : c?.[Math.floor(c.length / 2)];
          if (point) hits.set(k, { name, kind, pos: [point[0], point[1]] });
        }
      }
    }
    async function start() {
      const [gl, , h] = await Promise.all([
        import("maplibre-gl").then((m) => m.default),
        // MapLibre keeps its control labels after construction. Load the local
        // dictionary first so an initial language switch does not leave English controls.
        loadLocale(normalizeLocale(locale)).catch(() => {}),
        archive.getHeader(),
      ]);
      if (signal.aborted) return;
      const peers = await Promise.all(
        books
          .filter((item) => item.ID !== b.ID)
          .map(async (item) => {
            const file = openArchive(item);
            try {
              return { file, header: await file.getHeader(), item };
            } catch {
              return null;
            }
          }),
      );
      if (signal.aborted) return;
      const available = [
        { file: archive, header: h, item: b },
        ...peers.filter((p) => p !== null),
      ];
      const world = available.find((p) => p.item.Purpose === "world");
      const levels = [...new Set(available.map((p) => p.header.maxZoom))].sort(
        (a, b) => a - b,
      );
      const highest = levels[levels.length - 1];
      // One vector source per native zoom limit. MapLibre overzooms each
      // independently, so a compact country remains visible next to a full one.
      const sources: Record<
        string,
        import("maplibre-gl").VectorSourceSpecification
      > = {};
      const combined: LayerSpecification[] = [layers[0]];
      for (const level of levels) {
        const source = "detail" + level;
        const base = level === levels[0];
        const minzoom = base ? 0 : (world?.header.maxZoom ?? -1) + 1;
        sources[source] = {
          type: "vector",
          tiles: ["codmap://" + b.Name + "/" + level + "/{z}/{x}/{y}"],
          minzoom,
          maxzoom: level,
        };
        if (!base)
          combined.push({
            id: source + "-land",
            source,
            type: "fill",
            "source-layer": "earth",
            paint: { "fill-color": "#f6f2e8" },
          });
        for (const style of layers.slice(1)) {
          const copy = {
            ...style,
            id: source + "-" + style.id,
            source,
          } as LayerSpecification;
          if (copy.type === "symbol" && level < highest)
            copy.maxzoom = level + 1;
          combined.push(copy);
        }
      }
      gl.addProtocol("codmap", async (req, a) => {
        if (!req.url.startsWith("codmap://" + b.Name + "/"))
          return { data: new ArrayBuffer(0) };
        const [level, z, x, y] = req.url.split("/").slice(-4).map(Number);
        for (const { file, header } of available) {
          if (header.maxZoom !== level) continue;
          const data = await file.getZxy(z, x, y, a.signal);
          if (data) return { data: data.data };
        }
        return { data: new ArrayBuffer(0) };
      });
      // Retired workers may still ask for tiles while the next archive opens.
      cleanup = () =>
        gl.addProtocol("codmap", async () => ({ data: new ArrayBuffer(0) }));
      const extent = Math.max(Math.abs(h.maxLon - h.minLon), Math.abs(h.maxLat - h.minLat) * 1.5, 0.1);
      const archiveCenter: [number, number, number] = [h.centerLon, h.centerLat, Math.max(2, Math.min(12, Math.log2(360 / extent) - 0.5))];
      const [lon, lat, zoom] = centers[b.Country || "WLD"] || archiveCenter;
      const m = (map = new gl.Map({
        container: el,
        locale: {
          "GeolocateControl.FindMyLocation": t("Mijn locatie", "Find my location"),
          "GeolocateControl.LocationNotAvailable": t("Locatie niet beschikbaar", "Location not available"),
          "NavigationControl.ZoomIn": t("Inzoomen", "Zoom in"),
          "NavigationControl.ZoomOut": t("Uitzoomen", "Zoom out"),
          "NavigationControl.ResetBearing": t("Kaart naar het noorden draaien", "Reset bearing to north"),
          "FullscreenControl.Enter": t("Volledig scherm", "Enter fullscreen"),
          "FullscreenControl.Exit": t("Volledig scherm sluiten", "Exit fullscreen"),
          "AttributionControl.ToggleAttribution": t("Bronvermelding tonen", "Toggle attribution"),
        },
        center: [lon, lat],
        zoom,
        maxZoom: highest + 3,
        attributionControl: false,
        style: {
          version: 8,
          sources,
          layers: combined,
        },
      }));
      engine.current = gl;
      active.current = m;
      const updateZoom = () => setZoom(Math.floor(m.getZoom()));
      m.on("zoom", updateZoom);
      m.once("load", () => {
        el.dataset.archive = b.ID;
        updateZoom();
        setReady(true);
        for (const item of water) {
          addWater(m, gl.Popup, item, session, signal)
            .then((rows) => {
              if (!signal.aborted) {
                indexWater((old) => old.concat(rows));
              }
            })
            .catch(() => {
              if (!signal.aborted)
                missingWater((old) => old.concat(item.Title));
            });
        }
      });
      m.addControl(new gl.ScaleControl({ unit: "metric", maxWidth: 100 }));
      let check = 0;
      const coverageAtCenter = async () => {
        const token = ++check;
        const { lng, lat } = m.getCenter().wrap();
        for (const { file, header } of available) {
          const z = Math.min(header.maxZoom, Math.floor(m.getZoom()));
          if (z < 7) continue;
          const n = 2 ** z;
          const x = Math.floor(((lng + 180) / 360) * n),
            y = Math.floor(
              ((1 - Math.asinh(Math.tan((lat * Math.PI) / 180)) / Math.PI) *
                n) /
                2,
            );
          if (x < 0 || y < 0 || x >= n || y >= n) continue;
          const tile = await file.getZxy(z, x, y, signal);
          if (signal.aborted || token !== check) return;
          if (tile) {
            coverageMessage("");
            return;
          }
        }
        if (!signal.aborted && token === check)
          coverageMessage(
            m.getZoom() < 7
              ? ""
              : world
                ? t(
                    "Hier is alleen de wereldkaart beschikbaar.",
                    "Only the world overview is available here.",
                  )
                : t(
                    "Geen detailkaart op deze locatie.",
                    "No detailed map at this location.",
                  ),
          );
      };
      m.on("moveend", () => coverageAtCenter().catch(onError));
      coverageAtCenter().catch(onError);
      m.addControl(new gl.NavigationControl({ showCompass: false }));
      const locate = new gl.GeolocateControl({
        positionOptions: { enableHighAccuracy: true, timeout: 12000 },
        trackUserLocation: false,
        showAccuracyCircle: true,
        fitBoundsOptions: { maxZoom: Math.min(16, highest + 1) },
      });
      m.addControl(locate);
      locate.on("error", () =>
        locationMessage(
          t(
            "Locatie niet beschikbaar. Controleer de locatietoegang van je browser en apparaat.",
            "Location unavailable. Check browser and device permissions.",
          ),
        ),
      );
      locate.on("geolocate", (e) => {
        const { longitude: x, latitude: y } = e.coords;
        locationMessage(
          !available.some(
            ({ header: g }) =>
              x >= g.minLon && x <= g.maxLon && y >= g.minLat && y <= g.maxLat,
          )
            ? t(
                "Je locatie ligt buiten deze kaart.",
                "You are outside this map.",
              )
            : t(
                "Locatie bepaald. Nauwkeurigheid circa ",
                "Location found. Accuracy about ",
              ) +
                Math.round(e.coords.accuracy) +
                " m",
        );
      });
      m.on("movestart", () => {
        delete el.dataset.ready;
      });
      m.on("idle", () => {
        el.dataset.ready = "true";
        el.dataset.zoom = String(m.getZoom());
      });
      m.on("error", (e) => {
        console.warn(e.error);
        onError();
      });
      focus.current = (hit) => {
        marker?.remove();
        marker = new gl.Marker({ color: "#355b72" })
          .setLngLat(hit.pos)
          .addTo(m);
        m.jumpTo({ center: hit.pos, zoom: Math.min(16, highest + 1) });
      };
      async function nearby() {
        if (h.maxZoom < 12) return;
        const n = ++generation,
          z = h.maxZoom,
          size = 2 ** z,
          c = m.getCenter(),
          x = Math.floor(((180 + c.lng) / 360) * size),
          y = Math.floor(
            ((1 - Math.asinh(Math.tan((c.lat * Math.PI) / 180)) / Math.PI) *
              size) /
              2,
          );
        const hits = new Map<string, Hit>();
        setNear([]);
        for (let i = x - 2; i <= x + 2; i++) {
          if (n !== generation || signal.aborted) return;
          await Promise.all(
            [-2, -1, 0, 1, 2].map((j) => index(z, i, y + j, true, hits)),
          );
        }
        if (n === generation && !signal.aborted) setNear([...hits.values()]);
      }
      m.on("moveend", () => nearby().catch(onError));
      nearby().catch(onError);
      const hits = new Map<string, Hit>(),
        z = Math.min(9, h.maxZoom);
      async function walk(off: number, len: number) {
        const rows = await archive.cache.getDirectory(
          archive.source,
          off,
          len,
          h,
          signal,
        );
        for (const r of rows) {
          if (signal.aborted) return;
          const [level, x, y] = tileIdToZxy(r.tileId);
          if (level > z) break;
          if (!r.runLength)
            await walk(h.leafDirectoryOffset + r.offset, r.length);
          else if (level === z) await index(z, x, y, false, hits);
        }
      }
      await walk(h.rootDirectoryOffset, h.rootDirectoryLength);
      if (!signal.aborted) {
        setTowns([...hits.values()]);
        busy(false);
      }
    }
    indexWater([]);
    missingWater([]);
    setReady(false);
    start().catch(onError);
    return () => {
      abort.abort();
      focus.current = undefined;
      active.current = null;
      map?.remove();
      cleanup();
    };
  }, [b?.ID, session, archiveKey]);
  useEffect(() => {
    const m = active.current;
    if (!ready || !m) return;
    for (const x of m.getStyle().layers) {
      const waterKey = waterLayerKey(x.id);
      const wet = water.some((item) => item.Name === waterKey);
      const key = wet ? waterKey : x.id.replace(/^detail[0-9]+-/, "");
      if (
        !wet &&
        ![
          "roads",
          "roads-text",
          "places-text",
          "houses",
          "green",
          "borders",
        ].includes(key)
      )
        continue;
      const show = (wet ? marine : mode !== "water") && !hidden.includes(key);
      if ((m.getLayoutProperty(x.id, "visibility") !== "none") !== show)
        m.setLayoutProperty(x.id, "visibility", show ? "visible" : "none");
    }
  }, [mode, hidden, ready, waterHits]);
  if (!b)
    return (
      <p>
        {t(
          "Voeg eerst een kaart toe via Content beheren → Losse content → Kaarten.",
          "Add a map under Manage content → Individual items → Maps.",
        )}
      </p>
    );
  const norm = (s: string) =>
    s
      .toLowerCase()
      .normalize("NFD")
      .replace(/[\u0300-\u036f]/g, "");
  const terms: Record<string, string> = {
    street: "straat",
    pharmacy: "apotheek",
    clinic: "kliniek",
    doctors: "huisarts",
    dentist: "tandarts",
    veterinary: "dierenarts",
    fire_station: "brandweer",
    police: "politie",
    fuel: "tankstation",
    marina: "jachthaven",
    camp_site: "camping",
    shelter: "schuilplaats",
    townhall: "gemeentehuis",
    hospital: "ziekenhuis",
    supermarket: "supermarkt",
    parking: "parkeerplaats",
    school: "school",
    drinking_water: "drinkwater",
    library: "bibliotheek",
    locality: "plaats",
    minor_road: "straat",
    major_road: "hoofdweg",
    station: "station",
    bakery: "bakker",
    place_of_worship: "gebedshuis",
  };
  const label = (k: string) =>
    terms[k] ? t(terms[k], k.replaceAll("_", " ")) : k.replaceAll("_", " ");
  const needle = norm(q.trim());
  const localHits = needle
    ? [...towns, ...near]
        .filter((h) =>
          norm(h.name + " " + h.kind + " " + label(h.kind)).includes(needle),
        )
        .sort(
          (a, b) =>
            Number(norm(b.name) === needle) - Number(norm(a.name) === needle),
        )
        .slice(0, 10)
    : [];
  const pending =
    searchIDs !== "[]" && q.trim().length >= 2 && found.query !== q;
  const streets = found.query === q ? found.hits : [];
  const xy = q
    .trim()
    .match(/^([-+]?\d+(?:\.\d+)?)\s*[,;]\s*([-+]?\d+(?:\.\d+)?)$/);
  const coords: Hit[] =
    xy && Math.abs(+xy[1]) <= 90 && Math.abs(+xy[2]) <= 180
      ? [{ name: q, kind: "WGS84", pos: [+xy[2], +xy[1]] }]
      : [];
  const hits: Hit[] = [
    ...coords,
    ...(marine && needle
      ? waterHits
          .filter((h) => !hidden.includes(h.layer) && h.key.includes(needle))
          .sort(
            (a, b) =>
              Number(norm(b.name) === needle) - Number(norm(a.name) === needle),
          )
          .slice(0, 4)
      : []),
    ...localHits.filter(
      (h) => norm(h.name) === needle && !streets.some((s) => s.name === h.name),
    ),
    ...streets,
    ...localHits.filter((h) => norm(h.name) !== needle),
  ].slice(0, 12);
  const layerSwitch = (key: string, name: string, min = 0, isWater = false) => {
    const enabled = !hidden.includes(key);
    const loaded =
      ready && (!isWater || waterHits.some((h) => h.layer === key));
    return (
      <label class="layer-choice">
        <input
          type="checkbox"
          checked={enabled}
          disabled={!loaded}
          onChange={(e) => {
            const visible = e.currentTarget.checked;
            const m = active.current;
            if (!m) return;
            if (!visible && isWater)
              m.getContainer()
                .querySelector<HTMLButtonElement>(
                  ".maplibregl-popup-close-button",
                )
                ?.click();
            hide((old) =>
              visible ? old.filter((x) => x !== key) : [...old, key],
            );
          }}
        />
        {name}
        {min > 0 && (
          <small
            class={enabled && zoom < min ? "waiting" : ""}
            title={
              t("Zichtbaar vanaf zoomniveau ", "Visible from zoom level ") + min
            }
          >{" "}{uiText("Zoom")}{" "}{min}+
          </small>
        )}
      </label>
    );
  };
  return (
    <section class="atlas">
      <nav class="atlas-modes" aria-label={t("Kaartweergave", "Map view")}>
        {["land", "water", "both"].map((key, i) => (
          <button
            aria-pressed={mode === key}
            onClick={() => {
              setMode(key);
              if (key === "land")
                active.current
                  ?.getContainer()
                  .querySelector<HTMLButtonElement>(
                    ".maplibregl-popup-close-button",
                  )
                  ?.click();
            }}
          >
            {
              [
                t("Landkaart", "Land map"),
                t("Waterkaart", "Water map"),
                t("Gecombineerd", "Combined"),
              ][i]
            }
          </button>
        ))}
      </nav>
      <p class="atlas-description">
        {t("Kaartdekking", "Map coverage")} ·{" "}
        {books.map((x) => x.Title).join(" · ")}
        <br />
        {t(
          "De kaarten sluiten automatisch op elkaar aan. Kies hieronder je zoekgebied.",
          "Maps join automatically. Choose your search area below.",
        )}
      </p>
      <div class="atlas-tools">
        <select
          disabled={drawing}
          aria-label={t("Kaart", "Map")}
          value={b.ID}
          onChange={(e) => { query(""); choose(e.currentTarget.value); }}
        >
          {books.map((m) => (
            <option value={m.ID}>{m.Title}</option>
          ))}
        </select>
        <div>
          <input
            type="search"
            value={q}
            placeholder={
              b.Country === "WLD"
                ? t("Zoek een plaats", "Search for a place")
                : marine && water.length
                  ? t("Straat, plaats, markering", "Street, town, mark")
                  : t("Straatnaam, plaats", "Street, town")
            }
            aria-label={t("Zoek op de kaart", "Search the map")}
            onInput={(e) => query(e.currentTarget.value)}
          />
          {needle && (
            <div class="atlas-results">
              {hits.map((h) => (
                <button
                  onClick={() => {
                    focus.current?.(h);
                    query("");
                  }}
                >
                  {h.name}
                  {h.town ? t(" · bij ", " · near ") + h.town : ""} ·{" "}
                  {label(h.kind)}
                </button>
              ))}
              {!hits.length && (
                <p>
                  {loading || pending || b.StreetIndex === "loading"
                    ? t("Zoeken…", "Searching…")
                    : t("Geen resultaten", "No matches")}
                </p>
              )}
            </div>
          )}
        </div>
      </div>
      {regions.length > 1 && (
        <label class="atlas-all">
          <input
            type="checkbox"
            checked={all}
            onChange={(e) => allAreas(e.currentTarget.checked)}
          />
          {t("Zoek in alle geïndexeerde kaarten", "Search all indexed maps")} (
          {regions.length})
        </label>
      )}
      <IndexStatus book={b} locale={locale} />
      {gps && <p role="status">{gps}</p>}
      {found.error && (
        <p role="alert">
          {t(
            "Straatindex kon niet worden gelezen.",
            "Unable to read street index.",
          )}
        </p>
      )}
      <small>
        {b.Country === "WLD"
          ? t("Grote plaatsen wereldwijd", "Major cities worldwide")
          : t(
              "Zoek op straatnaam, eventueel met plaats. Zoek ook op voorzieningen zoals apotheek.",
              "Search by street and optionally town. You can also search for amenities such as pharmacies.",
            )}
      </small>
      {b.Purpose === "compact" && (
        <small>
          {" "}
          {t(
            "Compact bevat alleen de belangrijkste straten.",
            "Compact includes major streets only.",
          )}
        </small>
      )}
      {error && (
        <p role="alert">
          {t(
            "Kon de kaart niet volledig laden. Controleer het bestand en WebGL.",
            "Unable to load the full map. Check the file and WebGL.",
          )}
        </p>
      )}
      <div
        class="atlas-layers"
        role="group"
        aria-label={t("Kaartlagen", "Map layers")}
      >
        <div class="layer-head">
          <b>{t("Kaartlagen", "Map layers")}</b>
          <small aria-live="polite">{uiText("Zoom")}{" "}{zoom}</small>
        </div>
        {mode !== "water" && (
          <div class="layer-line">
            <b>{t("Land", "Land")}</b>
            {layerSwitch("roads", t("Wegen", "Roads"))}
            {layerSwitch("roads-text", t("Straatnamen", "Street names"), 13)}
            {layerSwitch("places-text", t("Plaatsnamen", "Place names"))}
            {layerSwitch("houses", t("Gebouwen", "Buildings"))}
            {layerSwitch("green", t("Groen", "Green areas"))}
            {layerSwitch("borders", t("Grenzen", "Borders"))}
          </div>
        )}
        {marine && !water.length && (
          <p>
            {t(
              "Voeg waterlagen toe via Content beheren → Losse content → Kaarten → Waterlagen.",
              "Add water layers via Manage content → Individual items → Maps → Water layers.",
            )}
          </p>
        )}
        {marine && water.length > 0 && (
          <>
            <div class="layer-line">
              <b>{t("Water", "Water")}</b>
              {water.map((item) =>
                layerSwitch(
                  item.Name,
                  item.Title,
                  item.Purpose === "all-vnds" ? 6 : 9,
                  true,
                ),
              )}
            </div>
            <div class="layer-credit">
              <b>
                {t(
                  "Alleen voor oriëntatie · Geen navigatiekaart",
                  "Orientation only · Not a navigation chart",
                )}
              </b>
              <details>
                <summary>{t("Legenda en bron", "Legend and source")}</summary>
                {t(
                  "Betonning, brugstanden, diepten en stremmingen kunnen wijzigen. Geen actuele doorvaarthoogten of diepten. Havens zijn turkoois met een witte rand, bruggen paars en sluizen donkerblauw. Grijs omvat ook meerkleurige en onbekende markeringen. De blauwe streeplijn toont vaarwegklassen.",
                  "Buoys, bridge status, depths and restrictions can change. No live clearances or soundings. Harbours are teal with a white outline, bridges purple and locks dark blue. Grey includes mixed and unknown marks. Dashed blue lines show waterway classes.",
                )}
                {water.map((x) => (
                  <div>
                    {x.Country} · {x.Title} · {x.Publisher} · {x.Date}
                  </div>
                ))}
              </details>
            </div>
            {missing.length > 0 && (
              <p role="alert">
                {t("Laden mislukt", "Loading failed")} · {missing.join(", ")}
              </p>
            )}
          </>
        )}
      </div>
      {ready && active.current && (
        <JourneyTools
          onDrawing={drawingNow}
          gl={engine.current!}
          key={archiveKey + b.ID}
          map={active.current}
          session={session}
          locale={locale}
        />
      )}
      {coverage && <p role="status">{coverage}</p>}
      <div key="atlas-canvas" class="atlas-map" ref={node} />
      <small>
        {t(
          "Zoek coördinaten als breedtegraad, lengtegraad (WGS84).",
          "Search coordinates as latitude, longitude (WGS84).",
        )}{" "}
        · ©{" "}
        <a
          href="https://www.openstreetmap.org/copyright"
          target="_blank"
          rel="noopener noreferrer"
        >{" "}{uiText("OpenStreetMap contributors")}{" "}</a>{" "}{" "}{uiText("· ODbL · Protomaps ·")}{" "}{b.Date}
      </small>
    </section>
  );
}
