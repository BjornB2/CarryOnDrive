// Describe an explicit selection without starting downloads or changing preferences.
export function withAIRequirements<T extends { Name: string; Requires?: string }>(files: T[], selected: string[]): T[] {
  const byName = new Map(files.map(file => [file.Name, file]));
  const seen = new Set<string>();
  const result: T[] = [];
  function add(name: string) {
    if (seen.has(name)) return;
    seen.add(name);
    const file = byName.get(name);
    if (!file) return;
    for (const dependency of (file.Requires || "").split(",").map(value => value.trim()).filter(Boolean)) add(dependency);
    result.push(file);
  }
  for (const name of selected) add(name);
  return result;
}
