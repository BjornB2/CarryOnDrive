type Item = { Name: string; Requires?: string; Format?: string };
export function dependencies<T extends Item>(items: T[]) {
  const docs = new Map(items.filter((b) => b.Format).map((b) => [b.Name, b]));
  return (root: T) => {
    const seen = new Set([root.Name]),
      required: T[] = [],
      missing: string[] = [];
    function visit(b: T) {
      for (const name of (b.Requires?.split(",") ?? []).map(name => name.trim()).filter(Boolean)) {
        if (seen.has(name)) continue;
        seen.add(name);
        const dep = docs.get(name);
        if (!dep) {
          missing.push(name);
          continue;
        }
        visit(dep);
        required.push(dep);
      }
    }
    visit(root);
    return { required, missing };
  };
}
