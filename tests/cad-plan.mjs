import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { compilePlan } from "../web/cad-plan.ts";

const geometry = {
  boxes: [
    [-6, -8, -9, 22, 16, 18],
    [22, -4, -4, 8, 8, 8],
    [16, -5, -5, 6, 10, 10],
  ],
  holes: [
    ["X", 0, 6, 6, 2],
    ["Y", 9, 0, -6, 3],
    ["Z", -3, -3, 0, 2],
  ],
};
const plan = compilePlan(JSON.stringify(geometry));
const { commands } = plan;
assert.equal(commands.length, 6);
assert.equal(commands[0].params.operation, "new");
assert.notEqual(
  commands[0].params.body_name,
  compilePlan(JSON.stringify(geometry)).commands[0].params.body_name,
);
assert.deepEqual(commands[1].params.corner, [16, -5, -5]);
for (const c of commands.slice(1))
  assert.deepEqual(c.params.targets, [commands[0].params.body_name]);
for (const [i, c] of commands.slice(3).entries()) {
  assert.equal(c.params.operation, "cut");
  assert.equal(c.params.axis[i], 1);
  assert.equal(c.params.base[i], [-7, -9, -10][i]);
  assert.equal(c.params.height, [38, 18, 20][i]);
}
for (const bad of [
  { boxes: [] },
  { commands: [] },
  { boxes: [[0, 0, 0, 1, 1, 0]] },
  {
    boxes: [
      [1, 1, 1, 1, 1, 1],
      [2, 2, 1, 1, 1, 1],
    ],
  },
  {
    holes: [
      ["Z", 0, 0, 0, 4],
      ["Z", 0, 0, 99, 4],
    ],
  },
  { holes: [["Z", 0, 0, 0, -1]] },
  { holes: [["Y", 11, 2, 12, 1]] },
  { holes: [["Y", "1 + 1", 1, 1, 2]] },
  { holes: [["XY", 1, 1, 1, 1]] },
])
  assert.throws(() => compilePlan(JSON.stringify({ ...geometry, ...bad })));
if (process.env.SOLIDCRAFT_CLI) {
  const guard = {
    command: "solid.box",
    params: {
      operation: "new",
      length: 40,
      width: 20,
      height: 30,
      corner: [-8, -10, -15],
      body_name: "Guard",
    },
  };
  const results = JSON.parse(
    execFileSync(process.env.SOLIDCRAFT_CLI, ["run", "-", "--results"], {
      input: JSON.stringify([guard, ...commands]),
      encoding: "utf8",
    }),
  );
  assert.equal(results.length, commands.length + 1);
  for (const r of results.slice(2)) {
    assert.deepEqual(r.changed_bodies, [commands[0].params.body_name]);
    assert.deepEqual(r.created_bodies, []);
    assert.deepEqual(r.removed_bodies, []);
  }
}
const panel = {
  faces: ["YZ", "XY", "XZ"],
  width: 80,
  depth: 65,
  thickness: 4,
  count: 3,
  pattern: "diagonal",
  diameter: 0,
  pitch: 0,
};
for (const pitch of [0, 14]) {
  const { commands, summary } = compilePlan(
    JSON.stringify({ ...panel, pitch }),
  );
  assert.equal(commands.length, 12);
  const [p, q] = commands.slice(3).map((c) => c.params.base);
  const dist = Math.hypot(...q.map((v, i) => v - p[i]));
  assert(
    Math.abs(
      dist - (pitch || Number(summary.match(/hartafstand ([\d.]+)/)[1])),
    ) < 1e-6,
  );
  if (process.env.SOLIDCRAFT_CLI)
    execFileSync(process.env.SOLIDCRAFT_CLI, ["run", "-", "--results"], {
      input: JSON.stringify(commands),
    });
}
for (const bad of [
  { pitch: 210 },
  { diameter: 90 },
  { faces: ["XX"] },
  { faces: ["XZ", "XZ"] },
  { count: 2.5 },
])
  assert.throws(() => compilePlan(JSON.stringify({ ...panel, ...bad })));
