import { translatePair as uiPair } from "./i18n.ts";
import { intlLocales } from "./intl.ts";
import "./ai.css";
export {withAIRequirements} from "./ai-requirements";

export type AISetupFile = {
  ID: string;
  Name: string;
  Title: string;
  Size: number;
  UnpackedSize?: number;
  Ready: boolean;
  Queued: boolean;
  Requires?: string;
  DownloadAvailable?: boolean;
  SourceCodeURL?: string;
};

type SourceFile = Pick<AISetupFile, "SourceCodeURL" | "DownloadAvailable">;
export function aiSourceURL(file: SourceFile): string {
  try {
    const url = new URL(file.SourceCodeURL || "");
    return url.protocol === "https:" && !url.username && !url.password ? url.href : "";
  } catch { return ""; }
}
export function AISourceLink({file, locale}: {file: SourceFile; locale: string}) {
  const url = aiSourceURL(file);
  if (!url) return null;
  return file.DownloadAvailable === false
    ? <span>{uiPair(locale, "Beschikbaar na publicatie van de release", "Available after release publication")}</span>
    : <a href={url} target="_blank" rel="noopener noreferrer">{uiPair(locale, "Broncode", "Source code")}</a>;
}
export function AISourceDetails({files, locale}: {files: AISetupFile[]; locale: string}) {
  const sources = [...new Map(files.filter(file => aiSourceURL(file)).map(file => [file.SourceCodeURL, file])).values()];
  if (!sources.length) return null;
  return <details class="ai-source-details">
    <summary>{uiPair(locale, "Broninformatie", "Source details")}</summary>
    <ul>{sources.map(file => <li key={file.SourceCodeURL}>{file.Title} · <AISourceLink file={file} locale={locale}/></li>)}</ul>
  </details>;
}

export function AISetup({ files, locale, writable, offline, busy, error, download }: {
  files: AISetupFile[];
  locale: string;
  writable: boolean;
  offline: boolean;
  busy: boolean;
  error?: string;
  download: (ids: string[]) => void;
}) {
  const t = (nl: string, en: string) => uiPair(locale, nl, en);
  const unique = [...new Map(files.map(file => [file.Name, file])).values()];
  const missing = unique.filter(file => !file.Ready);
  if (!missing.length) return null;
  const pending = missing.filter(file => !file.Queued);
  const unavailable = pending.some(file => file.DownloadAvailable === false);
  const bytes = pending.reduce((sum, file) => sum + file.Size, 0);
  const working = pending.reduce((sum, file) => sum + (file.UnpackedSize || 0), 0);
  const size = (n: number) => new Intl.NumberFormat(intlLocales(locale), {maximumFractionDigits: 2}).format(n / (n >= 1e9 ? 1e9 : 1e6)) + (n >= 1e9 ? " GB" : " MB");
  return <section class="ai-setup" aria-label={t("Benodigde AI-onderdelen", "Required AI components")}>
    <h3>{t("Benodigde AI-onderdelen", "Required AI components")}</h3>
    <p>{t("Download de benodigde runtime en het zoekmodel voordat je indexeert.", "Download the required runtime and embedding model before indexing.")}</p>
    <ul>{unique.map(file => <li key={file.Name}>
      <span>{file.Title}<small>{size(file.Size)}</small></span>
      <strong>{file.Ready ? t("In bibliotheek", "In library") : file.Queued ? t("In wachtrij", "Queued") : t("vereist", "required")}</strong>
    </li>)}</ul>
    <AISourceDetails files={unique} locale={locale}/>
    {working > 0 && <p><small>{t("Tijdelijke werkruimte", "Temporary working space")} · {size(working)}</small></p>}
    {unavailable && <p role="status">{t("Beschikbaar na publicatie van de release", "Available after release publication")}</p>}
    <button type="button" disabled={!writable || busy || offline || unavailable || !pending.length} onClick={() => download(pending.map(file => file.ID))}>
      {offline ? t("Internet nodig voor download", "Internet required to download") : !pending.length ? t("In wachtrij", "Queued") : t("Downloaden", "Download") + " · " + size(bytes)}
    </button>
    {error && <p role="alert">{error}</p>}
  </section>;
}
