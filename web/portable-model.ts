type ModelPreference = {
  Automatic: boolean;
  Model: string;
  Active: string;
  Files: {Name: string}[];
  HostModelOverride?: boolean;
};
// Display the local effective choice without rewriting a travelling preference.
export function localModelChoice(cfg: ModelPreference): string {
  if (cfg.Automatic) return 'auto';
  if (!cfg.Model) return '';
  // An explicit choice on this computer is never displayed as automatic,
  // even when its model/runtime is currently unavailable.
  if (cfg.HostModelOverride) return cfg.Model;
  if (cfg.Files.some(f => f.Name === cfg.Model)) return cfg.Model;
  return cfg.Active || 'auto';
}

// Saving unrelated controls must not pin the effective automatic model or a
// temporary legacy fallback. The server stores edits in this host's namespace.
export function modelPreferenceForSave(
  cfg: Pick<ModelPreference, "Automatic" | "Model">,
  choice: string,
  edited: boolean,
): Pick<ModelPreference, "Automatic" | "Model"> {
  return edited
    ? { Automatic: choice === "auto", Model: choice === "auto" ? "" : choice }
    : { Automatic: cfg.Automatic, Model: cfg.Model };
}
