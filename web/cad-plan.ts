// Treat model output as untrusted geometry, never as a SolidCraft script.
type Command = { command: string; params: Record<string, unknown> };
type Box = { lo: number[]; hi: number[]; dims: number[] };
const axes = [0, 1, 2];
const epsilon = 1e-6;

function numbers(row: unknown, length: number): number[] {
  if (
    !Array.isArray(row) ||
    row.length !== length ||
    !row.every((v) => Number.isFinite(v) && Math.abs(v) <= 100000)
  )
    throw Error("Ongeldige coördinaten of maten.");
  return row;
}

function readBox(value: unknown): Box {
  const values = numbers(value, 6);
  const lo = values.slice(0, 3),
    dims = values.slice(3);
  if (dims.some((n) => n < 0.01))
    throw Error("Elke maat moet minimaal 0,01 mm zijn.");
  return { lo, dims, hi: axes.map((i) => lo[i] + dims[i]) };
}

// Joining only at an edge or a corner cannot produce one manifold body.
function connected(a: Box, b: Box) {
  const overlap = axes.map(
    (i) => Math.min(a.hi[i], b.hi[i]) - Math.max(a.lo[i], b.lo[i]),
  );
  return (
    overlap.every((n) => n >= -epsilon) &&
    overlap.filter((n) => n > epsilon).length >= 2
  );
}

// A panel is oriented along its two named axes. Intersections occupy
// material near zero, so reserve that strip when positioning bores.
function panelPlan(p: Record<string, unknown>) {
  const { faces, pattern } = p;
  if (
    !Array.isArray(faces) ||
    !faces.length ||
    faces.length > 3 ||
    new Set(faces).size !== faces.length ||
    !faces.every((f) => ["XY", "XZ", "YZ"].includes(f)) ||
    typeof pattern !== "string" ||
    !["none", "horizontal", "vertical", "diagonal"].includes(pattern) ||
    Object.keys(p).some(
      (k) =>
        ![
          "faces",
          "width",
          "depth",
          "thickness",
          "count",
          "pattern",
          "diameter",
          "pitch",
          "notes",
        ].includes(k),
    )
  )
    throw Error("Ongeldige vlakken of boorpatroon.");
  const [w, d, t, n, requestedDia, requestedPitch] = numbers(
    [p.width, p.depth, p.thickness, p.count, p.diameter, p.pitch],
    6,
  );
  if (
    !Number.isInteger(n) ||
    n < 0 ||
    n * faces.length > 32 ||
    (n === 0) !== (pattern === "none") ||
    requestedDia < 0 ||
    requestedPitch < 0 ||
    t < 0.01 ||
    Math.min(w, d) <= t
  )
    throw Error("Controleer de plaatmaten, het aantal gaten en de dikte.");
  const diameter = requestedDia || +(Math.min(w, d) / 10).toFixed(4);
  const u =
    pattern === "vertical" ? 0 : pattern === "diagonal" ? Math.SQRT1_2 : 1;
  const v =
    pattern === "horizontal" ? 0 : pattern === "diagonal" ? Math.SQRT1_2 : 1;
  const cols = faces.map((f) => [..."XYZ"].map((c) => f.indexOf(c)));
  const spans = [w, d];
  const blocked = cols.map((col) =>
    [0, 1].map((k) =>
      cols.some((other) => other[col.indexOf(k)] === -1) ? t : 0,
    ),
  );
  const maxSpan = Math.min(
    ...blocked.flatMap((b) =>
      [u, v].map((s, k) => (s ? (spans[k] - b[k] - diameter) / s : Infinity)),
    ),
  );
  const pitch =
    n > 1 ? requestedPitch || +((maxSpan * 0.65) / (n - 1)).toFixed(4) : 0;
  if (
    n &&
    (maxSpan <= 0 ||
      (n > 1 && (pitch <= diameter || (n - 1) * pitch >= maxSpan)))
  )
    throw Error(
      "De gatdiameter of hartafstand past niet binnen de vrije plaatruimte.",
    );
  const boxes: number[][] = [],
    holes: (number | string)[][] = [];
  cols.forEach((col, j) => {
    boxes.push([0, 0, 0, ...col.map((k) => (k === -1 ? t : spans[k]))]);
    for (let h = 0; h < n; h++) {
      const delta = (h - (n - 1) / 2) * pitch;
      const center = col.map((k) =>
        k === -1
          ? 0
          : +((blocked[j][k] + spans[k]) / 2 + delta * [u, v][k]).toFixed(8),
      );
      for (const [a, k] of col.entries())
        if (
          k !== -1 &&
          (center[a] - diameter / 2 <= blocked[j][k] + epsilon ||
            center[a] + diameter / 2 >= spans[k] - epsilon)
        )
          throw Error("Een boring raakt de rand of een ander vlak.");
      holes.push(["XYZ"[col.indexOf(-1)], ...center, diameter]);
    }
  });
  const label = n
    ? "Ø" +
      diameter +
      " mm" +
      (!requestedDia ? " (voorstel)" : "") +
      (n > 1
        ? " · hartafstand " +
          pitch +
          " mm" +
          (!requestedPitch ? " (voorstel)" : "")
        : "")
    : "";
  return {
    boxes,
    holes,
    notes: [label, typeof p.notes === "string" ? p.notes : ""]
      .filter(Boolean)
      .join(" · "),
  };
}

export function compilePlan(raw: string): {
  commands: Command[];
  summary: string;
} {
  const text = raw.trim().replace(/^```(?:json)?\s*([\s\S]*?)\s*```$/i, "$1");
  let plan;
  try {
    plan = JSON.parse(text);
  } catch {
    throw Error("Ongeldig JSON-ontwerp.");
  }
  if (plan?.faces !== undefined) plan = panelPlan(plan);
  if (
    !Array.isArray(plan?.boxes) ||
    !plan.boxes.length ||
    plan.boxes.length > 16 ||
    !Array.isArray(plan.holes) ||
    plan.holes.length > 32 ||
    (plan.notes !== undefined && typeof plan.notes !== "string") ||
    Object.keys(plan).some((k) => !["boxes", "holes", "notes"].includes(k))
  )
    throw Error("Verwacht 1–16 blokken en maximaal 32 boringen.");

  const remaining: Box[] = plan.boxes.map(readBox);
  const boxes = remaining.splice(0, 1);
  while (remaining.length) {
    const next = remaining.findIndex((b) =>
      boxes.some((part) => connected(part, b)),
    );
    if (next < 0) throw Error("De blokken vormen geen aaneengesloten object.");
    boxes.push(...remaining.splice(next, 1));
  }
  const lo = axes.map((i) => Math.min(...boxes.map((b) => b.lo[i])));
  const hi = axes.map((i) => Math.max(...boxes.map((b) => b.hi[i])));
  const body = "CAD_" + crypto.randomUUID().replaceAll("-", "");
  const commands: Command[] = [];
  const summary = [
    "Buitenmaten X × Y × Z (mm): " +
      axes.map((i) => +(hi[i] - lo[i]).toFixed(6)).join(" × "),
  ];
  for (const { lo: corner, dims } of boxes) {
    const [length, width, height] = dims;
    commands.push({
      command: "solid.box",
      params: {
        corner,
        length,
        width,
        height,
        ...(commands.length
          ? { operation: "join", targets: [body] }
          : { operation: "new", body_name: body }),
      },
    });
    summary.push(
      "Blok " + dims.join(" × ") + " op (" + corner.join(", ") + ")",
    );
  }
  const holes: { dir: number; pos: number[]; diameter: number }[] = [];
  for (const row of plan.holes) {
    if (
      !Array.isArray(row) ||
      typeof row[0] !== "string" ||
      !/^[XYZ]$/i.test(row[0])
    )
      throw Error("Geef per boring de as X, Y of Z.");
    const dir = "XYZ".indexOf(row[0].toUpperCase());
    const values = numbers(row.slice(1), 4);
    const pos = values.slice(0, 3),
      diameter = values[3];
    const plane = axes.filter((i) => i !== dir);
    if (
      diameter < 0.01 ||
      !boxes.some((b) =>
        plane.every(
          (i) =>
            pos[i] - diameter / 2 > b.lo[i] + epsilon &&
            pos[i] + diameter / 2 < b.hi[i] - epsilon,
        ),
      )
    )
      throw Error(
        "Boring " +
          (holes.length + 1) +
          " valt buiten het materiaal of raakt de rand.",
      );
    if (
      holes.some(
        (h) =>
          h.dir === dir &&
          Math.hypot(...plane.map((i) => pos[i] - h.pos[i])) <=
            (diameter + h.diameter) / 2 + epsilon,
      )
    )
      throw Error("Parallelle boringen overlappen of raken elkaar.");
    holes.push({ dir, pos, diameter });
    const base = pos.slice();
    base[dir] = lo[dir] - 1;
    commands.push({
      command: "solid.cylinder",
      params: {
        operation: "cut",
        targets: [body],
        base,
        axis: axes.map((i) => +(i === dir)),
        diameter,
        height: hi[dir] - lo[dir] + 2,
      },
    });
    summary.push(
      "Doorlopend Ø" +
        diameter +
        " langs " +
        "XYZ"[dir] +
        " op " +
        plane.map((i) => "XYZ"[i] + "=" + pos[i]).join(", "),
    );
  }
  if (plan.notes)
    summary.push(
      "Modelnotitie: " +
        plan.notes
          .replace(/[\x00-\x1f\u202a-\u202e\u2066-\u2069]/g, " ")
          .slice(0, 400),
    );
  return { commands, summary: summary.join("\n") };
}
