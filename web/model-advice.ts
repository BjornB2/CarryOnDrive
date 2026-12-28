import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale} from "./i18n.ts";
export type Hardware = {
  CPUThreads?: number;
  Active?: string;
  Packages?: {Name:string;Ready:boolean}[];
  Files?: {Name:string;Ready:boolean}[];
  Supported: boolean;
  System: string;
  Available: number;
  Memory: number;
};
type Model = { Name: string; Size: number };
export const estimate = (model: Model) =>
  Math.ceil((model.Size + 2 ** 30) / 5e8) / 2;
// Conservative total installed RAM guidance, including OS/app headroom.
// This is an estimate, not a measured minimum or a speed guarantee.
export function recommendedMemory(model: Model) {
  const target = estimate(model) * 1.35 + 3;
  return [4, 6, 8, 12, 16, 24, 32, 48, 64, 96, 128].find(gb => gb >= target) || Math.ceil(target / 16) * 16;
}
export function advice(model: Model, host: Hardware, nl: boolean) {
  const t = (a: string, b: string) => (uiPair(nl, a, b));
  if (model.Name.endsWith("-mlx") && host.System !== "darwin / arm64")
    return ["other", t("Alleen Apple Silicon", "Apple Silicon only")];
  // Supported depends on the presence of runtime files, including on first run.
  if (!/^(darwin \/ (arm64|amd64)|windows \/ amd64|linux \/ (arm64|amd64))$/.test(host.System))
    return ["other", t("Voor een andere computer", "For another computer")];
  if (!host.Memory || !host.Available) return ["other", t("RAM onbekend", "Unknown RAM")];
  const remaining =
    Math.min(host.Memory, host.Available) - estimate(model) * 1e9;
  if (remaining < 0)
    return ["low", t("Nu onvoldoende geheugen", "Insufficient memory now")];
  // Allow headroom for the OS, other apps and variable context size.
  if (remaining < Math.max(1e9, host.Memory * 0.15))
    return ["tight", t("Past waarschijnlijk", "Likely to fit")];
  return ["ok", t("Aanbevolen", "Recommended")];
}
// A hardware recommendation is stable across other apps opening or closing.
// Live available memory remains part of advice(), not this installed-RAM check.
export function recommendedModel<T extends Model>(models: T[], host: Hardware | undefined, _nl: boolean) {
  if (!host || !Number.isFinite(host.Memory) || host.Memory <= 0 ||
      !/^(darwin \/ (arm64|amd64)|windows \/ amd64|linux \/ (arm64|amd64))$/.test(host.System)) return undefined;
  const suitable = models.filter(m =>
    (!m.Name.endsWith("-mlx") || host.System === "darwin / arm64") &&
    recommendedMemory(m) * 1e9 <= host.Memory
  ).sort((a, b) => a.Size - b.Size);
  return [...suitable].reverse().find(m => m.Name.endsWith("-mlx")) || suitable[suitable.length - 1];
}
export function memoryLabel(bytes: number, nl: boolean) {
  return (
    new Intl.NumberFormat(intlLocales(formatLocale(nl)), {
      maximumFractionDigits: 1,
    }).format(bytes / 2 ** 30) + " GiB"
  );
}

export function modelLabel(name: string, nl: boolean) {
  const t = (a: string, b: string) => (uiPair(nl, a, b));
  const kind = name.replace("ai-qwen-35-", "").replace(/-mlx$/, "");
  const titles: Record<string, string> = {
    "08b": t("Korte vragen", "Short questions"),
    "2b": t("Eenvoudige uitleg", "Simple explanations"),
    "4b": t("Dagelijks gebruik", "Everyday use"),
    "9b": t("Uitleg en samenvattingen", "Explanations and summaries"),
    "9b-q6": t(
      "Uitleg en samenvattingen · meer detail",
      "Explanations and summaries · more detail",
    ),
    "9b-q8": t(
      "Uitleg en samenvattingen · hoogste precisie",
      "Explanations and summaries · highest precision",
    ),
    "27b-q3": t("Complexe vragen · compact", "Complex questions · compact"),
    "27b": t("Complexe vragen", "Complex questions"),
    "35b-a3b": t("Uitgebreide analyses", "In-depth analysis"),
  };
  return (
    (titles[kind] || name) +
    " · " +
    (name.endsWith("-mlx")
      ? t("Mac met Apple-chip", "Apple Silicon Mac")
      : t("Meerdere systemen", "Cross-platform"))
  );
}

// Conservative guidance, not a benchmark. RAM fit alone does not predict speed.
export function hardwareAdvice(host: Hardware, nl: boolean) {
 const t=(n:string,e:string)=>uiPair(nl, n, e);
 const gib=2**30;
 if(!/^(darwin \/ (arm64|amd64)|windows \/ amd64|linux \/ (arm64|amd64))$/.test(host.System)) return t("Lokale AI is voor dit platform nog niet beschikbaar. De bibliotheek werkt wel zonder AI.","Local AI is not available for this platform yet. The library still works without AI.");
 const installed=(host.Packages||host.Files||[]).filter(f=>f.Ready&&f.Name.startsWith("ai-qwen-"));
 if(host.System!=="darwin / arm64" && installed.length && installed.every(f=>f.Name.endsWith("-mlx"))) return t("Er staan alleen MLX-modellen op de schijf. Die werken alleen op een Mac met Apple-chip. Download voor deze computer een GGUF-model van 0,8B of 2B via Content beheren. Tot die tijd kun je de bibliotheek zonder AI gebruiken.","Only MLX models are installed. They require an Apple Silicon Mac. Download a 0.8B or 2B GGUF model for this computer in Content management. Until then, use the library without AI.");
 if(!host.Memory || !host.Available) return "";
 if(host.Memory<6*gib || host.Available<2*gib) return t("Lokale AI is nu niet aan te raden: er is weinig geheugen beschikbaar. Gebruik de bibliotheek zonder AI of maak eerst geheugen vrij.","Local AI is not recommended right now: little memory is available. Use the library without AI or free memory first.");
 const modestCPU=host.System!=="darwin / arm64" && !!host.CPUThreads && host.CPUThreads<=4;
 if(modestCPU || host.Memory<=8*gib || host.Available<6*gib) return t("Begin met 0,8B of 2B voor korte vragen. Op deze hardware kan 4B of groter erg traag zijn; complexe MCP-opdrachten zijn mogelijk niet praktisch. De bibliotheek werkt ook zonder AI.","Start with 0.8B or 2B for short questions. On this hardware, 4B or larger may be very slow; complex MCP tasks may be impractical. The library also works without AI.");
 return "";
}
