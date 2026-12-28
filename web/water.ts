import type { Map as GLMap, Popup } from "maplibre-gl";
import type { Book } from "./wiki";
export type WaterHit = {
  name: string;
  kind: string;
  pos: [number, number];
  layer: string;
  key: string;
};
// All geometries of one downloaded package share a single layer switch.
export function waterLayerKey(id: string): string {
  return id.replace(/--water-(points|lines|fill|outline)$/, "");
}
export function waterFirstPosition(
  g: GeoJSON.Geometry,
): [number, number] | undefined {
  let p: GeoJSON.Position | undefined;
  switch (g.type) {
    case "Point":
      p = g.coordinates;
      break;
    case "MultiPoint":
    case "LineString":
      p = g.coordinates[0];
      break;
    case "MultiLineString":
    case "Polygon":
      p = g.coordinates[0]?.[0];
      break;
    case "MultiPolygon":
      p = g.coordinates[0]?.[0]?.[0];
      break;
    default:
      return;
  }
  if (
    !p ||
    p.length < 2 ||
    !Number.isFinite(p[0]) ||
    !Number.isFinite(p[1]) ||
    Math.abs(p[0]) > 180 ||
    Math.abs(p[1]) > 90
  )
    return;
  return [p[0], p[1]];
}
export function waterSourceURL(value: unknown): string | undefined {
  if (typeof value !== "string") return;
  try {
    const url = new URL(value);
    if (url.protocol === "https:" && !url.username && !url.password)
      return url.href;
  } catch {}
}
function waterColor(
  properties: GeoJSON.GeoJsonProperties,
  purpose: string | undefined,
  geometry: string,
): { color: string; outline: string } {
  const p = properties || {},
    kind = String(p.kind || p.type || "").toLowerCase();
  const harbour =
    ["harbour", "harbor", "marina", "port"].includes(kind) ||
    ["hrbbsn", "main-ports", "marinas", "osm-marinas"].includes(purpose || "");
  const bridge =
    ["bridge", "bridges"].includes(kind) ||
    ["brgare", "bridges"].includes(purpose || "") ||
    Boolean(purpose?.endsWith("-bridges"));
  const lock =
    ["lock", "locks"].includes(kind) ||
    ["lokare", "locks"].includes(purpose || "") ||
    Boolean(purpose?.endsWith("-locks"));
  const c = String(p.obj_kleur || p.color || "")
    .trim()
    .toLowerCase();
  const colors: Record<string, string> = {
    groen: "#13805a",
    green: "#13805a",
    rood: "#cf3737",
    red: "#cf3737",
    geel: "#ffd543",
    yellow: "#ffd543",
    wit: "#fff",
    white: "#fff",
  };
  return {
    color: harbour
      ? "#007d88"
      : bridge
        ? "#774595"
        : lock
          ? "#165aa1"
          : colors[c] || (geometry.includes("Point") ? "#acbac5" : "#23679c"),
    outline: harbour ? "#fff" : "#18394b",
  };
}
export async function addWater(
  m: GLMap,
  PopupClass: typeof Popup,
  b: Book,
  session: string,
  signal: AbortSignal,
) {
  const response = await fetch("/api/map-range", {
    method: "POST",
    headers: { "X-Session": session, "Content-Type": "application/json" },
    body: JSON.stringify({ ID: b.ID, offset: 0, length: b.Size }),
    signal,
  });
  if (!response.ok || !response.body) throw Error("Missing layer");
  const data: GeoJSON.FeatureCollection = await new Response(
    response.body.pipeThrough(new DecompressionStream("gzip")),
  ).json();
  if (signal.aborted) return [];
  if (data.type !== "FeatureCollection" || !Array.isArray(data.features))
    throw Error("Invalid water layer");
  const layer = b.Name,
    cemt = b.Purpose === "all-vnds",
    hits: WaterHit[] = [],
    types = new Set<string>();
  for (const f of data.features) {
    if (!f.geometry) throw Error("Invalid water geometry");
    const pos = waterFirstPosition(f.geometry);
    if (!pos) throw Error("Invalid water geometry");
    const p = f.properties || {},
      name = String(
        cemt && p.code
          ? "CEMT " + String(p.code).replace(/^_/, "")
          : p.benaming || p.benam_cod || p.name || b.Title,
      );
    const info = [
      name,
      cemt ? p.description : p.vaarwater,
      p.source_type,
      p.obj_kleur,
    ]
      .filter(Boolean)
      .join(" · ");
    hits.push({ name, kind: b.Title, pos, layer, key: info.toLowerCase() });
    const style = waterColor(p, b.Purpose, f.geometry.type);
    f.properties = {
      info,
      waterColor: style.color,
      waterOutline: style.outline,
      source: p.source || b.Publisher || "",
      license: p.license || b.License || "",
      sourceURL: waterSourceURL(p.source_url) || "",
    };
    types.add(f.geometry.type.replace(/^Multi/, ""));
  }
  m.addSource(layer, { type: "geojson", data });
  const ids: string[] = [];
  const add = (spec: Parameters<GLMap["addLayer"]>[0]) => {
    m.addLayer(spec);
    ids.push(spec.id);
  };
  const common = { source: layer, layout: { visibility: "none" as const } };
  // Draw areas and lines first, so point objects remain easy to click.
  if (types.has("Polygon")) {
    add({
      ...common,
      id: layer + "--water-fill",
      type: "fill",
      filter: ["==", ["geometry-type"], "Polygon"],
      minzoom: 6,
      paint: { "fill-color": ["get", "waterColor"], "fill-opacity": 0.22 },
    });
    add({
      ...common,
      id: layer + "--water-outline",
      type: "line",
      filter: ["==", ["geometry-type"], "Polygon"],
      minzoom: 6,
      paint: { "line-color": ["get", "waterColor"], "line-width": 2 },
    });
  }
  if (types.has("LineString"))
    add({
      ...common,
      id: layer + "--water-lines",
      type: "line",
      filter: ["==", ["geometry-type"], "LineString"],
      minzoom: 6,
      paint: {
        "line-color": ["get", "waterColor"],
        "line-width": 3,
        ...(cemt ? { "line-dasharray": [3, 2] } : {}),
      },
    });
  if (types.has("Point"))
    add({
      ...common,
      id: layer + "--water-points",
      type: "circle",
      filter: ["==", ["geometry-type"], "Point"],
      minzoom: 9,
      paint: {
        "circle-radius": ["interpolate", ["linear"], ["zoom"], 9, 2, 14, 6],
        "circle-stroke-width": b.Purpose === "vast" ? 2 : 1,
        "circle-stroke-color": ["get", "waterOutline"],
        "circle-color": ["get", "waterColor"],
      },
    });
  let popup: Popup | undefined;
  for (const id of ids)
    m.on("click", id, (e) => {
      if (m.getCanvas().dataset.drawing) return;
      const feature = e.features?.[0];
      if (!feature) return;
      if (
        !id.endsWith("--water-points") &&
        m
          .queryRenderedFeatures(e.point)
          .some(
            (x) =>
              x.layer.type === "circle" &&
              waterLayerKey(x.layer.id) !== x.layer.id,
          )
      )
        return;
      popup?.remove();
      const content = document.createElement("div");
      content.style.overflowWrap = "anywhere";
      const description = document.createElement("span");
      description.textContent = [
        b.Title,
        feature.properties.info,
        feature.properties.source || b.Publisher,
        b.Date,
        feature.properties.license || b.License,
      ]
        .filter(Boolean)
        .join(" · ");
      content.append(description);
      const sourceURL = waterSourceURL(feature.properties.sourceURL);
      if (sourceURL) {
        const link = document.createElement("a");
        link.href = sourceURL;
        link.target = "_blank";
        link.rel = "noopener noreferrer";
        link.textContent = sourceURL;
        content.append(document.createElement("br"), link);
      }
      popup = new PopupClass()
        .setLngLat(e.lngLat)
        .setDOMContent(content)
        .addTo(m);
    });
  signal.addEventListener("abort", () => popup?.remove(), { once: true });
  return hits;
}
