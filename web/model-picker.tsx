import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale, uiText} from "./i18n.ts";
import { modelLabel, advice, estimate, recommendedMemory, recommendedModel, memoryLabel } from "./model-advice";
import { useEffect, useState } from "preact/hooks";
import {withAIRequirements, type AISetupFile} from "./ai-setup";
type File = AISetupFile;
type Data = {
  System: string;
  Memory: number;
  Available: number;
  Supported: boolean;
  Packages: File[];
  SetupPackages?: File[];
};
export function useModels(session: string, enabled = true) {
  const [data, set] = useState<Data>();
  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    fetch("/api/ai", {
      method: "POST",
      headers: { "X-Session": session },
      signal: controller.signal,
    })
      .then((r) => (r.ok ? r.json() : Promise.reject()))
      .then(set)
      .catch(() => {});
    const refresh=()=>{fetch("/api/ai",{method:"POST",headers:{"X-Session":session},signal:controller.signal}).then(r=>r.ok?r.json():Promise.reject()).then(set).catch(()=>{})};
    window.addEventListener("ai-change",refresh);
    return () => {controller.abort();window.removeEventListener("ai-change",refresh)};
  }, [session, enabled]);
  return data;
}
export function projector(name: string) {
  return name.startsWith("ai-qwen-") && !name.endsWith("-mlx")
    ? name.replace("ai-qwen-", "ai-vision-").replace(/-q[0-9]+$/, "")
    : "";
}
function usesOllama(data: Data | undefined, name: string) {
  return data?.System === "darwin / arm64" && ["ai-qwen-35-2b-mlx", "ai-qwen-35-4b-mlx", "ai-qwen-35-9b-mlx"].includes(name);
}
export function filesFor(data: Data | undefined, selected: string[]) {
  if (!selected.length) return [];
  const packages = data?.Packages || [];
  if (data?.System !== "darwin / arm64") return withAIRequirements(packages, packages.filter(f =>
    f.Name.startsWith("ai-llama-") || f.Name === "ai-mlx-arm64" || f.Name === "ai-embed-qwen3" || selected.includes(f.Name) || selected.some(name => projector(name) === f.Name)
  ).map(file => file.Name));
  const legacy = selected.filter(name => !usesOllama(data, name));
  const files = packages.filter(f =>
    selected.includes(f.Name) || legacy.some(name => projector(name) === f.Name) ||
    (legacy.length > 0 && f.Name !== "ai-llama-mac-arm64" && (f.Name.startsWith("ai-llama-") || f.Name === "ai-embed-qwen3" ||
      (legacy.some(name => name.endsWith("-mlx")) && f.Name === "ai-mlx-arm64")))
  );
  return withAIRequirements(packages, [...files.map(file => file.Name),
    ...(selected.some(name => usesOllama(data, name)) ? (data?.SetupPackages || []).map(file => file.Name) : []),
  ]);
}
export function ModelPicker({
  data,
  selected,
  change,
  nl,
  disabled,
}: {
  data?: Data;
  selected: string[];
  change: (v: string[]) => void;
  nl: boolean;
  disabled: boolean;
}) {
  const t = (a: string, b: string) => (uiPair(nl, a, b));
  const fmt = new Intl.NumberFormat(intlLocales(formatLocale(nl)), {
    maximumFractionDigits: 2,
  });
  const size = (n: number) =>
    n >= 1e9 ? fmt.format(n / 1e9) + " GB" : fmt.format(n / 1e6) + " MB";
  const files = data?.Packages || [];
  const models = files
    .filter((f) => f.Name.startsWith("ai-qwen-"))
    .sort((a, b) => a.Size - b.Size);
  const recommended = recommendedModel(models, data, nl);
  const runtimes = filesFor(data, selected).filter(f => !f.Name.startsWith("ai-qwen-"));
  const bytes = (fs: File[]) =>
    fs.reduce((v, f) => v + (f.Ready || f.Queued ? 0 : f.Size), 0);
  const working = filesFor(data, selected).reduce((sum, file) => sum + (file.Ready || file.Queued ? 0 : file.UnpackedSize || 0), 0);
  return (
    <fieldset class="model-picker" disabled={disabled}>
      <legend>{t("Lokale AI", "Local AI")}</legend>
      <p>
        {t(
          "Kies wat je met AI wilt doen. Je kunt meerdere modellen meenemen voor verschillende computers. CarryOnDrive kiest bij gebruik automatisch een passend model.",
          "Choose what you want to do with AI. You can take several models for different computers. CarryOnDrive automatically picks one that fits when you use it.",
        )}
      </p>
      <p>
        {t(
          "Op een Mac met Apple-chip gebruiken MLX-modellen Ollama. De officiële modelbestanden en fotoanalyse worden automatisch meegenomen. Neem voor Windows, Linux of een Intel Mac ook een GGUF-model mee. Kies 2B voor weinig geheugen of 4B voor dagelijks gebruik. De geheugenindicatie geldt voor de huidige computer.",
          "On Apple Silicon Macs, MLX models use Ollama. Official model files and photo analysis are included automatically. Add a GGUF model for Windows, Linux or Intel Macs. Choose 2B for low memory or 4B for everyday use. Memory advice applies to this computer.",
        )}
      </p>
      <details>
        <summary>
          {t("Hoeveel ruimte heb ik nodig?", "How much space do I need?")}
        </summary>
        <p>
          {t(
            "De download neemt ruimte in op je schijf. RAM voor AI is het geschatte modelverbruik, zonder het besturingssysteem. Het aanbevolen totale RAM is een voorzichtige indicatie voor de hele computer, inclusief ruimte voor het besturingssysteem en andere apps. Contextlengte beïnvloedt het werkelijke verbruik; voldoende RAM garandeert geen snelheid. Op Apple Silicon worden de officiële Ollama-modelbestanden rechtstreeks vanaf de schijf gebruikt; gedeelde bestanden worden hergebruikt.",
            "The download uses space on your drive. RAM for AI estimates model usage and excludes the operating system. Recommended total RAM is conservative guidance for the whole computer, including headroom for the operating system and other apps. Context length affects actual usage; sufficient RAM does not guarantee speed. On Apple Silicon, official Ollama model files are used directly from the drive; shared files are reused.",
          )}
        </p>
      </details>
      {!models.length && (
        <p role="status">
          {t("Modellen niet beschikbaar", "Models unavailable")}
        </p>
      )}
      {data && (
        <p class="model-memory">
          {t("Deze computer", "This computer")} · {memoryLabel(data.Memory, nl)}{" "}{" "}{uiText("RAM ·")}{" "}{memoryLabel(data.Available, nl)}{" "}
          {data.System === "darwin / arm64" ? t("geschat AI-budget", "estimated AI budget") : t("geschat beschikbaar", "estimated available")}
        </p>
      )}
      {models.map((f) => {
        const [status, label] = advice(f, data!, nl);
        return (
          <label key={f.Name} class="model-choice">
            <input
              type="checkbox"
              checked={selected.includes(f.Name)}
              onChange={(e) =>
                change(
                  e.currentTarget.checked
                    ? [...selected, f.Name]
                    : selected.filter((n) => n !== f.Name),
                )
              }
            />
            <span>
              <strong>{modelLabel(f.Name, nl)}</strong>
              <span class="model-size">{" "}{uiText("Download")}{" "}
                {size(
                  f.Size +
                    (files.find((x) => x.Name === projector(f.Name) && !x.Ready)
                      ?.Size || 0),
                )}{" "}
                <span class="model-ram">
                  · {t("RAM voor AI", "RAM for AI")} ≈ {fmt.format(estimate(f))} GB
                  <br />
                  {t("Aanbevolen totaal RAM", "Recommended total RAM")}: {recommendedMemory(f)} GB {t("of meer", "or more")}
                </span>
              </span>
              {f.Name.endsWith("-mlx") && (
                <small class="model-platform">
                  {t("Voor Apple Silicon (M-processor) · werkt niet op Intel Mac, Windows of Linux", "For Apple Silicon (M processor) · does not run on Intel Mac, Windows or Linux")}
                </small>
              )}
              <small>
                {f.Title}{usesOllama(data, f.Name) && " · Ollama"}
                {!f.Name.endsWith("-mlx") && " · GGUF"}
                {filesFor(data,[f.Name]).some(x => !x.Ready && !x.Queued && x.Name!==f.Name) && t(" · Extra onderdelen worden meegenomen", " · Additional components included")}
                {filesFor(data,[f.Name]).some(x => !x.Ready && x.DownloadAvailable === false) && <span class="model-platform">{t("Beschikbaar na publicatie van de release", "Available after release publication")}</span>}
                {f.Ready
                  ? t(" · In bibliotheek", " · In library")
                  : f.Queued
                    ? t(" · In wachtrij", " · Queued")
                    : ""}
              </small>
            </span>
            <b class={"fit-" + status}>
              {recommended === f
                ? f.Name.endsWith("-mlx")
                  ? t("Aanbevolen voor deze Mac", "Recommended for this Mac")
                  : t(
                      "Aanbevolen voor deze computer",
                      "Recommended for this computer",
                    )
                : status === "ok"
                  ? t("Past goed", "Fits comfortably")
                  : label}
            </b>
          </label>
        );
      })}
      {runtimes.length > 0 && <details>
        <summary>
          {t("Benodigde software inbegrepen", "Required software included")} ·{" "}
          {size(bytes(runtimes))}
        </summary>
        {runtimes.map((f) => (
          <p key={f.Name}>
            {f.Title} · {size(f.Size)}
          </p>
        ))}
      </details>}
      <strong>
        {t("Extra download", "Additional download")} ·{" "}
        {size(bytes(filesFor(data, selected)))}
      </strong>
      {working > 0 && <small>{t("Tijdelijke werkruimte", "Temporary working space")} · {size(working)}</small>}
    </fieldset>
  );
}
