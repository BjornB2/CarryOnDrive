const categories = {
  pharmacy: "apotheek",
  hospital: "ziekenhuis",
  clinic: "kliniek",
  drinking_water: "drinkwater",
  fire_station: "brandweer",
  police: "politie",
  fuel: "tankstation",
  supermarket: "supermarkt",
  library: "bibliotheek",
  marina: "jachthaven",
  camp_site: "camping",
  shelter: "schuilplaats",
  bakery: "bakker",
  dentist: "tandarts",
  veterinary: "dierenarts",
  townhall: "gemeentehuis",
  doctors: "huisarts",
};
const aliases = (k) =>
  k === "street" ? "" : "\t" + k + " " + (categories[k] || "");
// Load only when somebody actually searches. Keep large country indexes off the UI thread.
let index, latest;
const norm = (s) =>
  s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "");
self.onmessage = async ({ data }) => {
  latest = data;
  const { session, ids, query } = data;
  try {
    index ??= Promise.all(
      ids.map((id) =>
        fetch("/api/streets", {
          method: "POST",
          headers: { "X-Session": session },
          body: JSON.stringify(id),
        }).then(async (r) => {
          if (r.status !== 200) throw Error();
          const rows = (await r.text()).split("\n");
          return {
            rows,
            keys: rows.map((s) =>
              norm(
                s.slice(0, s.indexOf("\t", s.indexOf("\t") + 1)) +
                  aliases(s.slice(s.lastIndexOf("\t") + 1)),
              ),
            ),
          };
        }),
      ),
    );
    const sets = await index;
    if (data !== latest) return;
    const parts = norm(query)
      .split(/[\s,]+/)
      .filter(Boolean);
    if (!parts.length) return;
    const matches = new Map();
    let worst = 2;
    const wanted = parts.join(" ");
    for (const { keys, rows } of sets)
      for (let i = 0; i < keys.length; i++) {
        const key = keys[i];
        if (
          !key.includes(parts[0]) ||
          matches.has(key) ||
          !parts.every((p) => key.includes(p))
        )
          continue;

        const [name, town, x, y, kind] = rows[i].split("\t");
        const street = key.split("\t")[0];
        const rank =
          street === wanted ? 0 : street.startsWith(parts[0]) ? 1 : 2;
        if (matches.size >= 500) {
          if (rank >= worst) continue;
          const drop = [...matches].find(([k, m]) => m.rank > rank);
          if (!drop) {
            worst = rank;
            continue;
          }
          matches.delete(drop[0]);
        }
        matches.set(key, {
          name,
          town,
          kind: kind || "street",
          pos: [Number(x), Number(y)],
          rank,
        });
      }
    self.postMessage({
      query,
      hits: [...matches.values()]
        .sort((a, b) => a.rank - b.rank || a.name.length - b.name.length)
        .slice(0, 10),
    });
  } catch {
    index = null;
    self.postMessage({ query, error: true, hits: [] });
  }
};
