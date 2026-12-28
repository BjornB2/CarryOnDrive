import {intlLocales} from "./intl.ts";
import {translatePair as uiPair} from "./i18n.ts";
import { useEffect, useState, useRef } from "preact/hooks";
import type { Map as GLMap, MapMouseEvent, GeoJSONSource } from "maplibre-gl";
type GL = typeof import("maplibre-gl");
import "./journeys.css";

type XY = [number, number];
type Item = { Kind: "point" | "route" | "track"; Name: string; Points: XY[] };
type Data = { Revision: string; Items: Item[] };
type Tool = Item["Kind"] | "measure" | "";
function distance(gl: GL, points: XY[], locale: string) {
  let m = 0;
  for (let i = 1; i < points.length; i++)
    m += gl.LngLat.convert(points[i - 1]).distanceTo(
      gl.LngLat.convert(points[i]),
    );
  const fmt = (n: number) =>
    n.toLocaleString(intlLocales(locale), { maximumFractionDigits: 2 });
  return (
    (m < 1000 ? fmt(Math.round(m)) + " m" : fmt(m / 1000) + " km") +
    " · " +
    fmt(m / 1852) +
    " NM"
  );
}
async function request(session: string, Save?: Data) {
  const r = await fetch("/api/journeys", {
    method: "POST",
    headers: { "X-Session": session, "Content-Type": "application/json" },
    body: JSON.stringify({ Save }),
  });
  if (!r.ok) throw Error();
  const data: Data = await r.json();
  data.Items ??= [];
  return data;
}
export function JourneyTools({
  onDrawing,
  gl,
  map,
  locale,
  session,
}: {
  onDrawing: (value: boolean) => void;
  gl: GL;
  map: GLMap;
  locale: string;
  session: string;
}) {
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  const [data, set] = useState<Data>(),
    [points, draw] = useState<XY[]>([]),
    [tool, choose] = useState<Tool>(""),
    [name, title] = useState(""),
    [edit, select] = useState(-1),
    [msg, note] = useState(""),
    [busy, wait] = useState(false),
    [shown, show] = useState(true);
  const items = data?.Items ?? [];
  useEffect(() => {
    onDrawing(!!tool || busy);
    return () => onDrawing(false);
  }, [tool, busy]);
  const file = useRef<HTMLInputElement>(null);
  const names = {
    point: t("Waypoint", "Waypoint"),
    measure: t("Meten", "Measure"),
    route: t("Route tekenen", "Draw route"),
    track: t("Track", "Track"),
  };
  useEffect(() => {
    request(session)
      .then(set)
      .catch(() =>
        note(
          t(
            "Eigen kaartgegevens niet beschikbaar.",
            "Saved map data unavailable.",
          ),
        ),
      );
  }, [session]);
  useEffect(() => {
    map.addSource("journeys", {
      type: "geojson",
      data: { type: "FeatureCollection", features: [] },
    });
    map.addLayer({
      id: "journey-lines",
      source: "journeys",
      type: "line",
      filter: ["==", "$type", "LineString"],
      paint: {
        "line-width": 4,
        "line-color": ["case", ["get", "draft"], "#b94b19", "#5736ae"],
      },
    });
    map.addLayer({
      id: "journey-points",
      source: "journeys",
      type: "circle",
      filter: ["==", "$type", "Point"],
      paint: {
        "circle-radius": 6,
        "circle-stroke-width": 2,
        "circle-stroke-color": "#fff",
        "circle-color": ["case", ["get", "draft"], "#b94b19", "#5736ae"],
      },
    });
    map.addLayer({
      id: "journey-labels",
      source: "journeys",
      type: "symbol",
      filter: ["has", "name"],
      layout: {
        "text-field": ["get", "name"],
        "text-font": ["sans-serif"],
        "text-size": 13,
        "text-offset": [0, 1.35],
      },
      paint: {
        "text-color": "#3e2276",
        "text-halo-color": "#fff",
        "text-halo-width": 2,
      },
    });
    return () => {
      if (map.getContainer()?.isConnected && map.getStyle()?.sources.journeys) {
        for (const id of ["journey-labels", "journey-points", "journey-lines"])
          map.removeLayer(id);
        map.removeSource("journeys");
      }
    };
  }, [map]);
  useEffect(() => {
    const features: GeoJSON.Feature[] = [];
    function add(coords: XY[], draft: boolean, label: string) {
      if (coords.length > 1)
        features.push({
          type: "Feature",
          properties: { draft },
          geometry: { type: "LineString", coordinates: coords },
        });
      coords.forEach((c, i) => {
        if (!i || i === coords.length - 1 || (draft && coords.length <= 500))
          features.push({
            type: "Feature",
            properties: { draft, ...(!i && label ? { name: label } : {}) },
            geometry: { type: "Point", coordinates: c },
          });
      });
    }
    if (shown)
      items.forEach((x, i) => {
        if (i !== edit) add(x.Points, false, x.Name);
      });
    add(points, true, name);
    map
      .getSource<GeoJSONSource>("journeys")
      ?.setData({ type: "FeatureCollection", features });
  }, [map, data, shown, edit, points, name]);
  useEffect(() => {
    if (!tool || busy) return;
    const canvas = map.getCanvas();
    canvas.style.cursor = "crosshair";
    canvas.dataset.drawing = "true";
    const click = (e: MapMouseEvent) => {
      const c = e.lngLat.wrap();
      const xy: XY = [c.lng, c.lat];
      draw((old) => (tool === "point" ? [xy] : [...old, xy]));
    };
    map.on("click", click);
    return () => {
      map.off("click", click);
      canvas.style.cursor = "";
      delete canvas.dataset.drawing;
    };
  }, [map, tool, busy]);
  function clear() {
    draw([]);
    choose("");
    select(-1);
    title("");
  }
  async function save(next: Item[]) {
    if (!data || busy) return;
    wait(true);
    try {
      set(await request(session, { Revision: data.Revision, Items: next }));
      clear();
      show(true);
      note(t("Opgeslagen op de schijf.", "Saved on drive."));
      return true;
    } catch {
      note(
        t(
          "Opslaan mislukt. Controleer schrijftoegang, ruimte en wijzigingen in andere tabbladen.",
          "Could not save. Check write access, space and edits in other tabs.",
        ),
      );
    } finally {
      wait(false);
    }
  }
  function locate(item: Item) {
    const bounds = new gl.LngLatBounds();
    for (const pt of item.Points) bounds.extend(pt);
    map.fitBounds(bounds, { maxZoom: 16, padding: 48, duration: 0 });
  }
  return (
    <div class="journeys">
      <div class="journey-actions">
        {(["measure", "point", "route"] as const).map((k) => (
          <button
            disabled={busy || (!!tool && tool !== k)}
            aria-pressed={tool === k}
            onClick={() => {
              note("");
              if (!tool) choose(k);
            }}
          >
            {names[k]}
          </button>
        ))}
        <button
          disabled={!data || !!tool || busy}
          onClick={() => file.current?.click()}
        >
          {t("GPX importeren", "Import GPX")}
        </button>
        <input
          hidden
          ref={file}
          type="file"
          accept=".gpx"
          onChange={async (e) => {
            const input = e.currentTarget,
              f = input.files?.[0];
            input.value = "";
            if (!f) return;
            try {
              if (f.size > 8 << 20) throw Error();
              const added = fromGPX(await f.text());
              if (
                confirm(
                  t(
                    "Alleen namen en coördinaten overnemen? Hoogte, tijd en andere metadata vervallen. Aantal",
                    "Import names and coordinates only? Elevation, time and other metadata are omitted. Count",
                  ) +
                    " · " +
                    added.length +
                    "?",
                )
              ) {
                if (await save([...items, ...added])) locate(added[0]);
              }
            } catch {
              note(
                t(
                  "Ongeldig of te groot GPX-bestand (max. 8 MB).",
                  "Invalid or oversized GPX file (max. 8 MB).",
                ),
              );
            }
          }}
        />
        {items.length > 0 && (
          <button onClick={() => exportGPX(items)}>
            {t("GPX exporteren", "Export GPX")}
          </button>
        )}
      </div>
      {tool && (
        <div class="journey-edit">
          <span>
            {tool === "point"
              ? t(
                  "Klik op de kaart om het punt te plaatsen of te verplaatsen.",
                  "Click the map to place or move the point.",
                )
              : t(
                  "Klik op de kaart voor elk volgend punt. Rechte lijnen, geen routeadvies.",
                  "Click for each next point. Straight lines, no directions.",
                )}
          </span>
          <b aria-live="polite">
            {points.length > 1
              ? distance(gl, points, locale)
              : points.length
                ? points[0].map((x) => x.toFixed(5)).join(", ")
                : ""}
          </b>
          {tool !== "point" && (
            <button
              disabled={!points.length || busy}
              onClick={() => draw(points.slice(0, -1))}
            >
              {t("Laatste punt terug", "Undo last point")}
            </button>
          )}
          {tool === "measure" ? (
            <button
              disabled={points.length < 2}
              onClick={() => choose("route")}
            >
              {t("Maak route", "Make route")}
            </button>
          ) : (
            <>
              <input
                aria-label={t("Naam", "Name")}
                placeholder={t("Naam", "Name")}
                maxLength={100}
                value={name}
                onInput={(e) => title(e.currentTarget.value)}
              />
              <button
                class="switch"
                disabled={
                  !data ||
                  busy ||
                  !name.trim() ||
                  points.length < (tool === "point" ? 1 : 2)
                }
                onClick={() => {
                  const next = items.slice();
                  next[edit < 0 ? items.length : edit] = {
                    Name: name.trim(),
                    Kind: tool,
                    Points: points,
                  };
                  save(next);
                }}
              >
                {t("Opslaan", "Save")}
              </button>
            </>
          )}
          <button disabled={busy} onClick={clear}>
            {t("Annuleren", "Cancel")}
          </button>
        </div>
      )}
      {msg && <small role="status">{msg}</small>}
      {!!items.length && (
        <details>
          <summary>
            {t("Mijn punten en routes", "My points and routes")} ({items.length}
            )
          </summary>
          <label>
            <input
              type="checkbox"
              checked={shown}
              onChange={() => show(!shown)}
            />{" "}
            {t("Toon op kaart", "Show on map")}
          </label>
          {items.map((item, i) => (
            <div class="journey-actions">
              <button onClick={() => locate(item)}>{item.Name}</button>
              <small>
                {item.Kind === "point"
                  ? item.Points[0].map((x) => x.toFixed(5)).join(", ")
                  : distance(gl, item.Points, locale)}
              </small>
              <button
                disabled={busy || !!tool}
                onClick={() => {
                  locate(item);
                  choose(item.Kind);
                  select(i);
                  title(item.Name);
                  draw(item.Points);
                  note("");
                }}
              >
                {t("Bewerken", "Edit")}
              </button>
              <button
                disabled={busy || !!tool}
                onClick={() => {
                  if (
                    confirm(
                      item.Name +
                        " · " +
                        t("Definitief verwijderen?", "Delete permanently?"),
                    )
                  )
                    save(items.filter((_, j) => j !== i));
                }}
              >
                {t("Verwijderen", "Delete")}
              </button>
            </div>
          ))}
        </details>
      )}
    </div>
  );
}

function fromGPX(xml: string) {
  if (/<!DOCTYPE/i.test(xml)) throw Error();
  const doc = new DOMParser().parseFromString(xml, "application/xml");
  if (
    doc.querySelector("parsererror") ||
    doc.documentElement.localName !== "gpx"
  )
    throw Error();
  const out: Item[] = [];
  const children = (el: Element, key: string) =>
    Array.from(el.children).filter((x) => x.localName === key);
  const point = (el: Element): XY => {
    const n = (k: string, max: number) => {
      const value = el.getAttribute(k)?.trim();
      if (
        !value ||
        !/^[-+]?(?:\d+(?:\.\d*)?|\.\d+)$/.test(value) ||
        Math.abs(Number(value)) > max
      )
        throw Error();
      return Number(value);
    };
    return [n("lon", 180), n("lat", 90)];
  };
  for (const x of Array.from(doc.documentElement.children)) {
    const name =
      children(x, "name")[0]?.textContent?.trim() || "GPX " + (out.length + 1);
    if (x.localName === "wpt")
      out.push({ Kind: "point", Name: name, Points: [point(x)] });
    if (x.localName === "rte")
      out.push({
        Kind: "route",
        Name: name,
        Points: children(x, "rtept").map(point),
      });
    if (x.localName === "trk")
      children(x, "trkseg").forEach((seg, i) =>
        out.push({
          Kind: "track",
          Name: i ? name + " · " + (i + 1) : name,
          Points: children(seg, "trkpt").map(point),
        }),
      );
  }
  if (
    !out.length ||
    out.length > 2000 ||
    out.some((x) => x.Points.length < (x.Kind === "point" ? 1 : 2)) ||
    out.reduce((s, x) => s + x.Points.length, 0) > 100000
  )
    throw Error();
  return out;
}
function exportGPX(items: Item[]) {
  const ns = "http://www.topografix.com/GPX/1/1",
    doc = document.implementation.createDocument(ns, "gpx"),
    root = doc.documentElement;
  root.setAttribute("version", "1.1");
  root.setAttribute("creator", "CarryOnDrive");
  const add = (parent: Element, key: string) =>
    parent.appendChild(doc.createElementNS(ns, key));
  function point(parent: Element, key: string, [lon, lat]: XY) {
    const el = add(parent, key);
    el.setAttribute("lon", lon.toFixed(9));
    el.setAttribute("lat", lat.toFixed(9));
    return el;
  }
  for (const kind of ["point", "route", "track"])
    for (const x of items.filter((x) => x.Kind === kind)) {
      const node =
        kind === "point"
          ? point(root, "wpt", x.Points[0])
          : add(root, kind === "route" ? "rte" : "trk");
      add(node, "name").textContent = x.Name;
      if (kind === "point") continue;
      const parent = kind === "route" ? node : add(node, "trkseg");
      for (const xy of x.Points)
        point(parent, kind === "route" ? "rtept" : "trkpt", xy);
    }
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([new XMLSerializer().serializeToString(doc)], {
      type: "application/gpx+xml",
    }),
  );
  a.download = "CarryOnDrive.gpx";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 30000);
}
