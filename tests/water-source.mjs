import assert from "node:assert/strict";
import { gzipSync } from "node:zlib";
import { readFileSync } from "node:fs";
import { launchBrowser } from "./browser.mjs";
import { createServer } from "vite";
import {
  addWater,
  waterFirstPosition,
  waterLayerKey,
  waterSourceURL,
} from "../web/water.ts";
const geometries = [
  { type: "Point", coordinates: [4.5, 51.2] },
  {
    type: "MultiPoint",
    coordinates: [
      [4.501, 51.201],
      [4.502, 51.202],
    ],
  },
  {
    type: "LineString",
    coordinates: [
      [4.495, 51.195],
      [4.505, 51.205],
    ],
  },
  {
    type: "MultiLineString",
    coordinates: [
      [
        [4.49, 51.205],
        [4.51, 51.205],
      ],
      [
        [4.495, 51.206],
        [4.505, 51.206],
      ],
    ],
  },
  {
    type: "Polygon",
    coordinates: [
      [
        [4.504, 51.194],
        [4.509, 51.194],
        [4.509, 51.199],
        [4.504, 51.199],
        [4.504, 51.194],
      ],
    ],
  },
  {
    type: "MultiPolygon",
    coordinates: [
      [
        [
          [4.491, 51.194],
          [4.494, 51.194],
          [4.494, 51.198],
          [4.491, 51.198],
          [4.491, 51.194],
        ],
      ],
      [
        [
          [4.491, 51.201],
          [4.494, 51.201],
          [4.494, 51.203],
          [4.491, 51.203],
          [4.491, 51.201],
        ],
      ],
    ],
  },
];
const kinds = [
  "bridge",
  "lock",
  "fairway",
  "navigation-aid",
  "harbor",
  "bridge",
];
const fixture = {
  type: "FeatureCollection",
  features: geometries.map((geometry, i) => ({
    type: "Feature",
    id: String(i),
    geometry,
    properties: {
      benaming:
        i === 0 ? '<img src=x onerror="window.injected=1">' : `Water ${i}`,
      vaarwater: "Test water",
      kind: kinds[i],
      source: "Authority <safe>",
      source_type: "Source object type",
      source_url:
        i === 1
          ? "javascript:window.injected=1"
          : "https://authority.invalid/product",
      license: "Example licence",
    },
  })),
};
const book = {
  ID: "fixture",
  Name: "water-fixture",
  Title: "Mixed water shapes",
  Publisher: "Foreign authority",
  Date: "2026-12-27",
  Purpose: "mixed",
  Size: 100,
};
for (const [i, g] of geometries.entries())
  assert.deepEqual(
    waterFirstPosition(g),
    i < 3
      ? g.type === "Point"
        ? g.coordinates
        : g.coordinates[0]
      : g.type === "MultiPolygon"
        ? g.coordinates[0][0][0]
        : g.coordinates[0][0],
  );
assert.equal(
  waterFirstPosition({ type: "Point", coordinates: [NaN, 51] }),
  undefined,
);
assert.equal(
  waterFirstPosition({ type: "GeometryCollection", geometries: [] }),
  undefined,
);
for (const suffix of ["points", "lines", "fill", "outline"])
  assert.equal(
    waterLayerKey("water-fixture--water-" + suffix),
    "water-fixture",
  );
assert.equal(waterLayerKey("roads-text"), "roads-text");
const callbacks = new Map(),
  layers = [],
  sources = [];
let popupText = "",
  removed = false;
const originalDocument = globalThis.document;
globalThis.document = {
  createElement: (tag) => ({
    tag,
    style: {},
    textContent: "",
    children: [],
    append(...nodes) {
      this.children.push(...nodes);
    },
  }),
};
let popupLinks = [];
for (const bad of [
  "javascript:alert(1)",
  "data:text/html,test",
  "http://example.org",
  "https://user:pass@example.org",
])
  assert.equal(waterSourceURL(bad), undefined);
const originalFetch = globalThis.fetch;
globalThis.fetch = async () => new Response(gzipSync(JSON.stringify(fixture)));
const map = {
  addSource: (id, source) => sources.push(source),
  addLayer: (l) => layers.push(l),
  on: (event, id, callback) => callbacks.set(id, callback),
  getCanvas: () => ({ dataset: {} }),
  queryRenderedFeatures: () => [],
};
class Popup {
  setLngLat() {
    return this;
  }
  setDOMContent(content) {
    popupText = content.children.map((n) => n.textContent).join(" ");
    popupLinks = content.children.filter((n) => n.tag === "a");
    return this;
  }
  addTo() {
    return this;
  }
  remove() {
    removed = true;
  }
}
const controller = new AbortController();
const hits = await addWater(map, Popup, book, "test", controller.signal);
globalThis.fetch = originalFetch;
assert.equal(hits.length, 6);
assert.deepEqual(
  sources[0].data.features.map((f) => f.geometry),
  geometries,
);
assert.deepEqual(
  layers.map((l) => l.type),
  ["fill", "line", "line", "circle"],
);
assert(layers.every((l) => waterLayerKey(l.id) === "water-fixture"));
assert(layers.every((l) => l.filter));
assert(!("line-dasharray" in layers.find((l) => l.id.endsWith("lines")).paint));
assert.deepEqual(
  sources[0].data.features.map((f) => f.properties.waterColor),
  ["#774595", "#165aa1", "#23679c", "#23679c", "#007d88", "#774595"],
);
callbacks.get("water-fixture--water-points")({
  features: [{ properties: sources[0].data.features[0].properties }],
  lngLat: { lng: 4.5, lat: 51.2 },
});
assert(popupText.includes("<img src=x"));
assert(popupText.includes("Authority <safe>"));
assert(popupText.includes("Source object type"));
assert.equal(popupLinks[0].href, "https://authority.invalid/product");
callbacks.get("water-fixture--water-points")({
  features: [{ properties: sources[0].data.features[1].properties }],
  lngLat: { lng: 4.5, lat: 51.2 },
});
assert.equal(popupLinks.length, 0);
assert(!popupText.includes("RWS"));
controller.abort();
assert(removed);
// Legacy NL marks retain their colours; CEMT names/dashes only apply to all-vnds.
for (const purpose of ["drijvend", "all-vnds", "routes"]) {
  const ls = [],
    ss = [];
  const m = {
    ...map,
    addLayer: (l) => ls.push(l),
    addSource: (id, s) => ss.push(s),
  };
  globalThis.fetch = async () =>
    new Response(
      gzipSync(
        JSON.stringify({
          type: "FeatureCollection",
          features: [
            {
              type: "Feature",
              geometry: purpose === "drijvend" ? geometries[1] : geometries[3],
              properties: {
                benaming: "Waterway",
                code: "_IV",
                description: "Class",
                obj_kleur: "Groen",
              },
            },
          ],
        }),
      ),
    );
  const h = await addWater(
    m,
    Popup,
    { ...book, Purpose: purpose },
    "test",
    new AbortController().signal,
  );
  assert.equal(h[0].name, purpose === "all-vnds" ? "CEMT IV" : "Waterway");
  assert.equal(Boolean(ls[0].paint["line-dasharray"]), purpose === "all-vnds");
  assert.equal(ss[0].data.features[0].properties.waterColor, "#13805a");
}
for (const [purpose, type, color] of [
  ["fin-bridges", "bridge", "#774595"],
  ["fin-locks", "lock", "#165aa1"],
  ["de-bridges", "", "#774595"],
  ["de-locks", "", "#165aa1"],
]) {
  const ss = [];
  globalThis.fetch = async () =>
    new Response(
      gzipSync(
        JSON.stringify({
          type: "FeatureCollection",
          features: [
            { type: "Feature", geometry: geometries[2], properties: { type } },
          ],
        }),
      ),
    );
  await addWater(
    { ...map, addSource: (id, s) => ss.push(s) },
    Popup,
    { ...book, Purpose: purpose },
    "test",
    new AbortController().signal,
  );
  assert.equal(ss[0].data.features[0].properties.waterColor, color);
}
globalThis.document = originalDocument;
globalThis.fetch = originalFetch;
assert.match(
  readFileSync("web/viewer.tsx", "utf8"),
  /waterLayerKey\(x\.id\)/,
  "Actual viewer must group sublayers with the shared helper",
);
const harness = `import maplibregl from 'maplibre-gl';import 'maplibre-gl/dist/maplibre-gl.css';import {addWater,waterLayerKey} from '/water.ts';const map=new maplibregl.Map({container:'map',style:{version:8,sources:{},layers:[{id:'background',type:'background',paint:{'background-color':'white'}}]},center:[4.5,51.2],zoom:13,attributionControl:false,renderWorldCopies:false});window.map=map;const abort=new AbortController();window.abortWater=()=>abort.abort();map.on('load',async()=>{try{window.hits=await addWater(map,maplibregl.Popup,${JSON.stringify(book)},'fixture',abort.signal);const update=()=>{for(const l of map.getStyle().layers)if(waterLayerKey(l.id)==='water-fixture')map.setLayoutProperty(l.id,'visibility',document.getElementById('visible').checked?'visible':'none')};document.getElementById('visible').onchange=update;update();await new Promise(r=>map.once('idle',r));window.ready=true}catch(e){window.failure=String(e)}});`;
const server = await createServer({
  configFile: false,
  root: process.cwd() + "/web",
  plugins: [
    {
      name: "water-fixture",
      resolveId: (id) =>
        id === "/water-harness.js" ? "\0water-harness" : null,
      load: (id) => (id === "\0water-harness" ? harness : null),
      configureServer(s) {
        s.middlewares.use("/water-test.html", (req, res) => {
          res.setHeader("content-type", "text/html");
          res.end(
            '<!doctype html><meta charset="utf-8"><label><input id="visible" type="checkbox" checked>Water layer</label><div id="map" style="width:700px;height:600px"></div><script type="module" src="/water-harness.js"></script>',
          );
        });
      },
    },
  ],
  server: { host: "127.0.0.1", port: 0 },
});
await server.listen();
const origin = server.resolvedUrls.local[0];
const browser = await launchBrowser();
const errors = [],
  outside = [];
try {
  const page = await browser.newPage({ viewport: { width: 900, height: 750 } });
  page.on("pageerror", (e) => errors.push(String(e)));
  await page.route("**/*", async (route) => {
    const url = route.request().url();
    if (
      !url.startsWith(origin) &&
      !url.startsWith("blob:") &&
      !url.startsWith("data:")
    ) {
      outside.push(url);
      return route.abort();
    }
    if (url.endsWith("/api/map-range"))
      return route.fulfill({
        status: 200,
        contentType: "application/octet-stream",
        body: gzipSync(JSON.stringify(fixture)),
      });
    return route.continue();
  });
  await page.goto(origin + "water-test.html");
  await page.waitForFunction(() => window.ready || window.failure);
  assert.equal(await page.evaluate(() => window.failure), undefined);
  const state = await page.evaluate(() => ({
    geometry: map
      .getSource("water-fixture")
      .serialize()
      .data.features.map((f) => f.geometry),
    layers: map
      .getStyle()
      .layers.filter((l) => l.source === "water-fixture")
      .map((l) => ({
        id: l.id,
        type: l.type,
        visible: map.getLayoutProperty(l.id, "visibility"),
      })),
    hits: window.hits,
    rendered: [
      ...new Set(
        map
          .queryRenderedFeatures()
          .filter((f) => f.source === "water-fixture")
          .map((f) => f.layer.type),
      ),
    ],
  }));
  assert.deepEqual(state.geometry, geometries);
  assert.equal(state.hits.length, 6);
  assert.equal(state.layers.length, 4);
  assert(state.layers.every((l) => l.visible === "visible"));
  assert.deepEqual(state.rendered.sort(), ["circle", "fill", "line"]);
  await page.locator("#visible").uncheck();
  await page.waitForFunction(() =>
    map
      .getStyle()
      .layers.filter((l) => l.source === "water-fixture")
      .every((l) => map.getLayoutProperty(l.id, "visibility") === "none"),
  );
  await page.locator("#visible").check();
  await page.waitForFunction(() =>
    map
      .getStyle()
      .layers.filter((l) => l.source === "water-fixture")
      .every((l) => map.getLayoutProperty(l.id, "visibility") === "visible"),
  );
  await page.evaluate(
    () =>
      new Promise((r) => {
        map.once("idle", r);
        map.triggerRepaint();
      }),
  );
  const point = await page.evaluate(() => {
    const p = map.project([4.5, 51.2]);
    return {
      x: p.x,
      y: p.y,
      features: map.queryRenderedFeatures(p).map((f) => f.layer.id),
    };
  });
  assert(
    point.features.includes("water-fixture--water-points"),
    JSON.stringify(point),
  );
  const bounds = await page.locator("#map").boundingBox();
  await page.mouse.click(bounds.x + point.x, bounds.y + point.y);
  await page.locator(".maplibregl-popup-content").waitFor();
  assert(
    (await page.locator(".maplibregl-popup-content").innerText()).includes(
      "<img src=x",
    ),
  );
  assert.equal(await page.locator(".maplibregl-popup-content img").count(), 0);
  assert.equal(
    await page.locator(".maplibregl-popup-content a").getAttribute("href"),
    "https://authority.invalid/product",
  );
  assert.equal(
    await page.locator(".maplibregl-popup-content a").getAttribute("rel"),
    "noopener noreferrer",
  );
  assert.equal(
    await page.evaluate(
      () =>
        map.getSource("water-fixture").serialize().data.features[1].properties
          .sourceURL,
    ),
    "",
  );
  assert.equal(await page.evaluate(() => window.injected), undefined);
  await page.evaluate(() => window.abortWater());
  assert.equal(await page.locator(".maplibregl-popup").count(), 0);
  assert.deepEqual(errors, []);
  assert.deepEqual(outside, []);
  console.log(
    "PASS real browser MapLibre: six preserved geometry types, first-vertex search anchors, mixed fill/line/point layers, shared visibility toggle, semantic colours, legacy/CEMT scope, safe popup/abort, no external requests",
  );
} finally {
  await browser.close();
  await server.close();
}
