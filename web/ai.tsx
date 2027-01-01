import { localModelChoice, modelPreferenceForSave } from "./portable-model";
import {AISourceDetails, withAIRequirements, type AISetupFile} from "./ai-setup";
import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale, uiText} from "./i18n.ts";
import { HardwareAdvice } from "./hardware-advice";
import { MCPNotice } from "./mcp-notice";

import { mapIntent } from "./map-intent";
import { supplyIntent, describeSupply, type SupplyReport } from "./supply-intent";
import { hasSupplyDraft } from "./supply";
import { readerIntent, exactReaderHit, uniqueReaderHits, type ReaderKind, type ReaderHit } from "./reader-tools";
import { systemIntent } from "./system-intent";
import { indexFirstSources, compoundSearch, nativePassage, budgetCandidates, relaxedSearch, rerankedSelection, boundedVisit, sourcePresentation, medicalAnswer } from "./retrieval-plan";
import { passageCandidates } from "./passage-candidates";
import { queryAIIndex } from "./ai-index";
import {articleEntry,entryText,classification,bestPassage,englishCoverage,type Entry} from "./ai-evidence";
import { packageIntent, packageMatches } from "./package-intent";
import { LibraryLink, visitLibrary } from "./library-link";
import { calculate, splitBill, checkedExpression } from "./calculator";
import { projector } from "./model-picker";
import { creationPrompt } from "./visual";
import { capability, photoData, SourceImages } from "./visual";
import { Answer, answerContent } from "./answer";
import { modelLabel, advice, estimate, memoryLabel } from "./model-advice";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import type { Book } from "./wiki";
import { DocumentIndex, readPDF } from "./document-search";
import "./ai.css";
type T = (nl: string, en: string) => string;
function sourceLinkLabel(title: string, t: T) {
  const [collection, ...parts] = title.split(" · ");
  const article = parts.join(" · ").trim();
  return article
    ? t("Informatie over ", "Information about ") + article + t(" in ", " in ") + collection
    : t("Informatie in ", "Information in ") + title;
}

type FileInfo = AISetupFile;
type Info = {
  CPUThreads?: number;
  HardwareWarningDismissed: boolean;
  Loaded?: string;
  Ollama?: boolean;
  Reranker?: boolean;
  Vision?: boolean;
  Vulkan: boolean;
  Supported: boolean;
  HardwareSupported?: boolean;
  RuntimeReady?: boolean;
  SetupRequired?: boolean;
  SetupPackages?: FileInfo[];
  System: string;
  Memory: number;
  Available: number;
  Writable: boolean;
  Automatic: boolean;
  Active: string;
  Model: string;
  ModelPreferenceScope?: string;
  HostModelOverride?: boolean;
  Personal: boolean;
  DisableSystemFacts?: boolean;
  DisableReaderTools?: boolean;
  SupplyTools?: boolean;
  SystemPrompt?: string;
  DefaultSystemPrompt?: string;
  Calculator?: "" | "ask" | "off";
  Files: FileInfo[];
  Packages: FileInfo[];
};
async function call<T>(
  session: string,
  action: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const res = await fetch("/api/" + action, {
    method: "POST",
    headers: { "X-Session": session },
    body: JSON.stringify(body),
    signal,
  });
  if (!res.ok) throw Error((await res.text()).trim());
  return res.json();
}
export function AISettings({
  session,
  locale,
  offline,
}: {
  session: string;
  locale: string;
  offline: boolean;
}) {
  const t: T = (n, e) => (uiPair(locale, n, e));
  const [s, set] = useState<Info>(),
    [error, fail] = useState(false),
    [busy, wait] = useState(false);
  const [promptText, editPrompt] = useState("");
  const [supplyEnabled, setSupplyEnabled] = useState(false);
  const [readerEnabled, setReaderEnabled] = useState(true);
  const [factsEnabled, setFactsEnabled] = useState(true);
  const [calculator, setCalculator] = useState("");
  const [vulkan, gpu] = useState(false);
  const [model, pick] = useState(""),
    [personal, allow] = useState(false);
  const [modelEdited, editModel] = useState(false);
  const [note, status] = useState("");
  async function read(first = false) {
    try {
      const v = await call<Info>(session, "ai");
      set(v);
      if (first) {
        pick(localModelChoice(v));
        editModel(false);
        allow(v.Personal);
        setFactsEnabled(!v.DisableSystemFacts);
        setReaderEnabled(!v.DisableReaderTools);
        editPrompt(v.SystemPrompt || v.DefaultSystemPrompt || "");
        setSupplyEnabled(!!v.SupplyTools);
        setCalculator(v.Calculator || "");
        gpu(v.Vulkan);
      }
    } catch {
      fail(true);
    }
  }
  useEffect(() => {
    void read(true);
  }, [session]);
  const queued = s?.Packages.some((f) => f.Queued);
  useEffect(() => {
    if (!queued || busy) return;
    const timer = setInterval(() => read(), 3000);
    return () => clearInterval(timer);
  }, [queued, busy]);
  const fmt = (n: number) =>
    new Intl.NumberFormat(intlLocales(locale), { maximumFractionDigits: 2 }).format(
      n / (n >= 1e9 ? 1e9 : 1e6),
    ) + (n >= 1e9 ? " GB" : " MB");
  if (!s)
    return error ? (
      <p role="alert">
        {t("AI-instellingen niet geladen.", "Could not load AI settings.")}
      </p>
    ) : null;
  const [base] = s.Files;
  const models = s.Files
    .filter((f) => (f.Name.startsWith("ai-qwen-")||f.Name.startsWith("ai-library-model-")))
    .sort((a, b) => a.Size - b.Size);
  const engine = model.endsWith("-mlx")
    ? s.Files.find((f) => f.Name === "ai-mlx-arm64")!
    : s.Files.find(
        (f) =>
          f.Name ===
          (vulkan ? "ai-llama-win-vulkan-x64" : "ai-llama-win-cpu-x64"),
      ) || base;
  const choice = models.find((f) => f.Name === model);
  const ollama = Boolean(s.System === "darwin / arm64" && model.endsWith("-mlx"));
  const legacyNeed = !choice
    ? []
    : ollama
      ? s.Packages.filter(f => f.Name === model && !f.Ready)
    : s.Packages.filter(
          (f) =>
            !f.Ready &&
            (f.Name === model ||
              f.Name === projector(model) ||
              f.Name === engine?.Name),
        );
  const need = choice ? withAIRequirements(s.Packages, [
    ...legacyNeed.map(file => file.Name), choice.Name,
    ...(ollama ? (s.SetupPackages || []).map(file => file.Name) : []),
  ]).filter(file => !file.Ready) : [];
  const pendingNeed = need.filter(file => !file.Queued);
  const unavailable = pendingNeed.some(file => file.DownloadAvailable === false);
  async function save() {
    if (need.length && (offline || unavailable)) return;
    wait(true);
    fail(false);
    status("");
    try {
      if (need.length) {
        const missing = need.filter((f) => !f.Queued);
        if (missing.length)
          await call(
            session,
            "wiki/batch",
            missing.map((f) => f.ID),
          );
        await read();
        status(
          t(
            "Na het downloaden kun je AI inschakelen.",
            "Enable AI once the download finishes.",
          ),
        );
      } else {
        const result = await call<Info>(session, "ai-settings", {
          ...modelPreferenceForSave(s!, model, modelEdited),
          ModelEdited: modelEdited,
          Personal: personal,
          Calculator: calculator,
          DisableSystemFacts: !factsEnabled,
          DisableReaderTools: !readerEnabled,
          SupplyTools: supplyEnabled,
          SystemPrompt: promptText.trim() === s?.DefaultSystemPrompt?.trim() ? "" : promptText.trim(),
          Vulkan: vulkan,
        });
        set(result);
        pick(localModelChoice(result));
        editModel(false);
        editPrompt(result.SystemPrompt || result.DefaultSystemPrompt || "");
        window.dispatchEvent(new Event("ai-change"));
        status(
          t(
            "Opgeslagen. Klik op het logo voor de voorpagina.",
            "Saved. Click the logo for the home page.",
          ),
        );
      }
    } catch {
      fail(true);
    } finally {
      wait(false);
    }
  }
  return (
    <>
    <section class="ai-settings">
      <h2>{t("Lokale AI", "Local AI")}</h2>
      <p>
        {t(
          "Vragen en antwoorden blijven op deze computer.",
          "Questions and answers stay on this computer.",
        )}
      </p>
      <HardwareAdvice cfg={s} t={t} session={session} save={async()=>{
        const saved=await call<boolean>(session,"ai/hardware-warning",undefined,AbortSignal.timeout(7000));
        if(saved===true)set(current=>current?{...current,HardwareWarningDismissed:true}:current);
        return saved;
      }}/>
      {!(s.HardwareSupported ?? s.Supported) ? (
        <p>
          {t(
            "Voor deze computer is nog geen runtime beschikbaar.",
            "No runtime is available for this computer yet.",
          )}{" "}
          · {s.System}
        </p>
      ) : (
        <>
          <p>
            {s.System === "darwin / arm64" ? "Apple Silicon" : s.System} ·{" "}
            {memoryLabel(s.Memory, locale === "nl")}{" "}{uiText("RAM ·")}{" "}
            {s.System === "darwin / arm64" ? t("geschat AI-budget", "estimated AI budget") : t("naar schatting beschikbaar", "estimated available")}{" "}
            {memoryLabel(s.Available, locale === "nl")}
          </p>
          {s.System === "windows / amd64" && (
            <label class="ai-consent">
              <input
                type="checkbox"
                checked={vulkan}
                disabled={!s.Writable || busy}
                onChange={(e) => {
                  gpu(e.currentTarget.checked);
                  status("");
                }}
              />{" "}{" "}{uiText("Vulkan · GPU")}{" "}</label>
          )}
          <label>
            {t("Taalmodel", "Language model")}
            <select
              disabled={!s.Writable || busy}
              value={model}
              onChange={(e) => {
                pick(e.currentTarget.value);
                editModel(true);
                status("");
              }}
            >
              <option value="auto">{t("Automatisch", "Automatic")}</option>
              <option value="">{t("Uit", "Off")}</option>
              {model && model !== "auto" && !choice && (
                <option disabled value={model}>
                  {model} · {t("Ander systeem", "Other system")}
                </option>
              )}
              {models.map((m) => (
                <option value={m.Name}>
                  {m.Name.startsWith("ai-library-model-") ? m.Title : modelLabel(m.Name, locale === "nl")} · {fmt(m.Size)} ·{" "}
                  {advice(m, s, locale === "nl")[1]}
                </option>
              ))}
            </select>
          </label>
          {choice && <p>{choice.Title}</p>}
          {s.ModelPreferenceScope === "host" && <p>{t("Model- en backendkeuzes gelden alleen voor deze computer. Een nieuwe Windows- of Linuxcomputer kiest automatisch; een meegenomen keuze Uit blijft uit.", "Model and backend choices apply only to this computer. A new Windows or Linux computer selects automatically; a carried Off preference stays off.")}</p>}
          {s.System === "windows / amd64" && <p>{t("Automatisch gebruikt RAM en aanwezige modellen. GPU-geheugen is onbekend; Vulkan vereist een geschikte GPU en runtime.", "Automatic uses RAM and installed models. GPU memory is unknown; Vulkan requires a compatible GPU and runtime.")}</p>}
          {!s.Automatic && s.Model && !s.Files.some(f=>f.Name===s.Model) && s.Active && (
            <p>{t("Op deze computer gebruikt de AI tijdelijk ", "On this computer the AI temporarily uses ")}{s.Files.find(f=>f.Name===s.Active)?.Title}.</p>
          )}
          {model === "auto" && (
            <p>
              {t(
                "CarryOnDrive kiest op deze computer een geïnstalleerd model dat in het beschikbare geheugen past. Anders gebruik je gewoon zoeken.",
                "CarryOnDrive selects an installed model that fits this computer’s available memory. Otherwise you get regular search.",
              )}{" "}
              {s.Automatic && s.Files.find((f) => f.Name === s.Active)?.Title}
            </p>
          )}
          {model && (
            <div class="ai-tool-permissions">
              <label class="ai-consent">
                <input type="checkbox" role="switch" checked={factsEnabled} disabled={!s.Writable || busy}
                  onChange={e => { setFactsEnabled(e.currentTarget.checked); status(""); }} />
                {t("Lokale systeemgegevens opvragen", "Read local system information")}
              </label>
              <small>{t("Datum en tijd, ruimte op CarryOn, besturingssysteem, processorarchitectuur en werkgeheugen.", "Date and time, CarryOn storage, operating system, CPU architecture and RAM.")}</small>
              <label class="ai-consent">
                <input type="checkbox" role="switch" checked={readerEnabled} disabled={!s.Writable || busy}
                  onChange={e => { setReaderEnabled(e.currentTarget.checked); status(""); }} />
                {t("Bibliotheekopdrachten in de chat", "Library commands in chat")}
              </label>
              <small>{t("Zoek, open of lees een bron op verzoek. Eigen bestanden vereisen aparte toestemming.", "Find, open or read a source on request. Personal files require separate permission.")}</small>

              <label class="ai-consent">
                <input type="checkbox" role="switch" checked={supplyEnabled} disabled={!s.Writable || busy}
                  onChange={e => { setSupplyEnabled(e.currentTarget.checked); status(""); }} />
                {t("Voorraadplanner in de chat", "Supply planner in chat")}
              </label>
              <small>{t("Vraag ‘Wat mis ik in mijn voorraad?’ of ‘Zet mijn voorraad water op 12 liter’. Je bevestigt elke wijziging. Gebruik een tijdelijk gesprek om je voorraad buiten de chatgeschiedenis te houden.", "Ask ‘What is missing from my supplies?’ or ‘Set my water stock to 12 litres’. Confirm each change. Use a temporary chat to keep supplies out of chat history.")}</small>
              <label class="ai-consent">
                <input type="checkbox" role="switch" checked={calculator!=="off"} disabled={!s.Writable || busy}
                  onChange={e=>{setCalculator(e.currentTarget.checked ? "" : "off");status("");}}/>
                {t("Rekenmachine voor AI","AI calculator")}
              </label>
              {calculator!=="off" && <label class="calc-mode">
                {t("Toestemming","Permission")}
                <select value={calculator} disabled={!s.Writable || busy}
                  onChange={e => { setCalculator(e.currentTarget.value); status(""); }}>
                  <option value="">{t("Lokaal toestaan", "Allow locally")}</option>
                  <option value="ask">{t("Elke keer vragen", "Ask every time")}</option>

                </select>
              </label>}
              <small>{t("Geldt voor berekeningen die de AI voorstelt. De AI kan geen bestanden wijzigen of delen.", "Applies to calculations proposed by AI. AI cannot change or share files.")}</small>
            </div>
          )}
          {model && (
            <label class="ai-consent">
              <input
                type="checkbox"
                checked={personal}
                disabled={!s.Writable || busy}
                onChange={(e) => {
                  allow(e.currentTarget.checked);
                  status("");
                }}
              />{" "}
              {t(
                "Ook mijn eigen PDF-, EPUB- en tekstbestanden gebruiken",
                "Include my own PDF, EPUB and text files",
              )}
            </label>
          )}
          {model && (              <details class="ai-prompt">
                <summary>{t("Systeemprompt", "System prompt")}</summary>
                <p>{t("Geef de AI vaste instructies voor gewone antwoorden. Medische antwoorden en interne opdrachten houden hun vaste instructies. De regels voor bronnen en toestemming blijven gelden. Klik na het aanpassen op Opslaan.", "Set instructions for regular answers. Medical responses and internal commands keep their own instructions. Source and permission rules still apply. Save after editing.")}</p>
                <textarea aria-label={t("Systeemprompt", "System prompt")} rows={7} disabled={!s.Writable || busy}
                  value={promptText} onInput={e => { editPrompt(Array.from(e.currentTarget.value).slice(0,4000).join("")); status(""); }} />
                <div><small>{Array.from(promptText).length} / 4000</small>
                  <button type="button" disabled={!s.Writable || busy} onClick={() => {editPrompt(s.DefaultSystemPrompt || "");status("");}}>
                    {t("Standaardtekst herstellen", "Restore default")}
                  </button>
                </div>
              </details>)}
          {choice && (
            <>
              {need.length > 0 && <div class="ai-required-files">
                <strong>{t("Benodigde AI-onderdelen", "Required AI components")}</strong>
                <ul>{need.map(file => <li key={file.Name}>{file.Title} · {fmt(file.Size)} · {file.Queued ? t("In wachtrij", "Queued") : t("vereist", "required")}</li>)}</ul>
                <AISourceDetails files={need} locale={locale}/>
                {pendingNeed.some(file => file.UnpackedSize) && <small>{t("Tijdelijke werkruimte", "Temporary working space")} · {fmt(pendingNeed.reduce((sum, file) => sum + (file.UnpackedSize || 0), 0))}</small>}
                {unavailable && <p role="status">{t("Beschikbaar na publicatie van de release", "Available after release publication")}</p>}
              </div>}
              {!ollama && !choice.Ready && (
                <p>
                  {t(
                    "Kies een model voor je computer. De benodigde software wordt automatisch meegenomen.",
                    "Choose a model for your computer. Required software is included automatically.",
                  )}
                </p>
              )}
              {ollama ? <p>{t("Ollama op de USB-schijf verwerkt tekst en afbeeldingen lokaal.", "Ollama on the USB drive handles text and images locally.")}</p> : engine && <p>
                {engine.Title} · {fmt(engine.Size)} ·{" "}
                {engine.Ready
                  ? t("beschikbaar", "ready")
                  : t("vereist", "required")}
              </p>}
              {estimate(choice) * 1e9 > s.Available && (
                <p role="alert">
                  {t(
                    "Nu te weinig geheugen. Sluit andere apps of kies een kleiner model.",
                    "Insufficient memory. Close other apps or choose a smaller model.",
                  )}
                </p>
              )}
            </>
          )}
          <button
            class="switch"
            disabled={
              !s.Writable ||
              busy ||
              (need.length > 0
                ? offline || unavailable || !pendingNeed.length
                : !!choice && estimate(choice) * 1e9 > s.Available)
            }
            onClick={save}
          >
            {need.length
              ? offline
                ? t(
                    "Internet nodig voor download",
                    "Internet required to download",
                  )
                : !pendingNeed.length
                  ? t("In wachtrij", "Queued")
                  : t("Downloaden", "Download") +
                    " · " +
                    fmt(pendingNeed.reduce((n, f) => n + f.Size, 0))
              : model
                ? t("AI-instellingen opslaan", "Save AI settings")
                : t("AI uitschakelen", "Disable AI")}
          </button>
          <p role="status">{note}</p>
          {error && (
            <p role="alert">
              {t(
                "Actie mislukt. Controleer de schijf en de wachtrij.",
                "Action failed. Check the drive and queue.",
              )}
            </p>
          )}
        </>
      )}
    </section>

    </>
  );
}
type Source = {
  ranked?: boolean;
  entry?: Entry;
  overview?: string;
  ID: string;
  Title: string;
  Path: string;
  Text: string;
  // Linked candidates receive no invented lexical search score.
  score?: number;
};
function excerpts(text: string, q: string, limit = 7) {
  if (limit > 1 && new TextEncoder().encode(text).length <= 5500) return text;
  const chunks = text.match(/[\s\S]{1,700}/gu) || [];
  const words = terms(q);
  const ranked = chunks.map((v, i) => ({
    v,
    i,
    score: words.filter((w) => v.toLowerCase().includes(w)).length,
  }));
  const selected = ranked
    .sort((a, b) => b.score - a.score)
    .slice(0, limit)
    .sort((a, b) => a.i - b.i)
    .map((x) => x.v)
    .join("\n…\n");
  return new TextDecoder().decode(
    new TextEncoder().encode(selected).slice(0, 5500),
  );
}
type Turn = {
  stopped?: boolean;
  filename?: string;
  picture?: string;
  q: string;
  a: string;
  extra: string;
  refs: Source[];
  mode: string;
};
// Use the browser's local calendar, including its timezone, at submission time.
const stop = new Set(
  "toch immers eigenlijk ik wil iets weten would like know about please graag informatie info vandaag vandaagse today huidige current nu now dag datum date day moment jij mij hoezo daar dan this kun kunnen meer graag please just beste best most better het de een wie wat waar welke wanneer hoeveel hoe waarom zijn van voor naar deze die dat niet uit over aan met mijn bij ligt staat kun kan vertellen geven geef volgens wordt heeft hebben weet vind vindt mooi jouw vind je vertel know think beautiful about what where when which how that this for from are was were with does did please tell about the and can you this is".split(
    " ",
  ),
);
function terms(q: string) {
  return [
    ...new Set(
      q
        .toLowerCase()
        .match(/[\p{L}\p{N}][\p{L}\p{N}-]+/gu)
        ?.filter((w) => !stop.has(w)) || [],
    ),
  ]
    .sort((a, b) => b.length - a.length)
    .slice(0, 7);
}
// Automatic conversation is not an implicit request to scan the entire library.
// A selected source, explicit library mode, or source-seeking intent opts in;
// medical classification independently retains its conservative source route.
// Only complete contact probes are exempt from speculative source retrieval.
// This does not change the server's medical classification or answer policy.
export function contactProbe(question: string) {
  const normalized = question.normalize("NFKC").toLowerCase().replace(/\s+/gu, " ").trim().replace(/[.!?]+$/u, "").trim();
  return /^(?:test|testing|hallo|hoi|hey|hi|hello|werkt dit|werkt het|does this work|is this working|are you there|ben je daar)$/.test(normalized);
}
export function sourceRequest(question: string) {
  return /\b(?:bibliotheek|bronnen?|bronvermelding|naslag|library|sources?|references?|citations?|cite|look up|zoek op|opzoeken|volgens|according to)\b/i.test(question);
}
export function automaticSourceBudget<T extends {ID: string; Title: string; Description?: string}>(books: T[], question: string, previousIDs: string[]) {
  const keys = terms(question);
  const previous = new Set(previousIDs);
  return books.map((book, position) => ({book, position, score:
    (previous.has(book.ID) ? 1000 : 0) + keys.filter(key =>
      (book.Title + " " + (book.Description || "")).toLowerCase().includes(key)).length,
  })).sort((a,b) => b.score-a.score || a.position-b.position).slice(0,8).map(item=>item.book);
}

async function retrieve(
  books: Book[],
  index: DocumentIndex,
  session: string,
  signal: AbortSignal,
  q: string,
  previous: Turn | undefined,
  t: T,
  progress: (s: string) => void,
  automatic: boolean,
  semantic: boolean,
  temporary: boolean,
  language: string,
  reranking = false,
  documentsOnly = false,
  searchContext = "",
  explicitDocumentSearch = false,
) {
  const semanticAvailable = semantic;
  const found: Source[] = [];
  let keys = terms(q).filter(
    (k) => !(["maak", "make", "doe"].includes(k) && /\b(hoe|how)\b/i.test(q)),
  );
  const originalKeys = [...keys];
  let focus = keys.length <= 2 && keys[0]?.length >= 6 ? keys[0] : "";
  const mentions = (text: string) =>
    !!focus &&
    (text.toLowerCase().match(/[\p{L}\p{N}-]+/gu) || ([] as string[])).includes(
      focus,
    );
  const english = (b: Book) =>
    /^(en|eng)(,|$)/.test(b.Language) || /_en_/.test(b.Name);
  const foreign = (b: Book) =>
    language === "nl"
      ? english(b)
      : /^(nl|nld|dut)(,|$)/.test(b.Language) || /_nl_/.test(b.Name);
  const similarity = async (texts: string[], releaseAfter = reranking) => {
    if (!semantic || !texts.length) return [];
    try {
      return await call<number[]>(
        session,
        "similarity",
        {
          Query: Array.from(q).slice(0, 420).join(""),
          Texts: texts.map((x) => x.slice(0, 540)),
          Temporary: temporary,
          ReleaseAfter: releaseAfter,
        },
        signal,
      );
    } catch {
      signal.throwIfAborted();
      semantic = false;
      return [];
    }
  };
  const rankTexts = async (texts: string[], top: number) => {
    try {
      const r = await call<{ Indices: number[] }>(session, "rerank", {
        Query: q, Texts: texts, TopN: Math.min(top, texts.length),
      }, signal);
      return r.Indices;
    } catch {
      signal.throwIfAborted();
      reranking = false;
      semantic = semanticAvailable;
      return [];
    }
  };
  const literalPassage = async (text: string) => {
    const candidates = passageCandidates(text);
    if (candidates.length === 1) return candidates[0];
    if (reranking && candidates.length) {
      const order = await rankTexts(candidates, 1);
      if (candidates[order[0]]) return candidates[order[0]];
    }
    return excerpts(text, q, 1);
  };
  // Every eligible index is searched; metadata embeddings cannot improve coverage.
  let translated: string[] = [];
  const normalizedKeywords = (words: string) => (words.toLowerCase().match(/[\p{L}\p{N}][\p{L}\p{N}-]{1,}/gu) || [])
    .filter((word) => !stop.has(word)).slice(0, 3);
  const metadataTerms = async (target: string) => {
    const metadata = await call<{ Terms: string[] }>(session, "search-terms", {
      Question: q, Previous: searchContext || previous?.q || "",
      Language: language, TargetLanguage: target,
    }, signal);
    return normalizedKeywords(Array.isArray(metadata.Terms)
      ? metadata.Terms.filter((term) => typeof term === "string").join(" ") : "");
  };
  progress(t("Zoektermen bepalen…", "Preparing search terms…"));
  try { const local = await metadataTerms(language); if (local.length) keys = local; }
  catch { signal.throwIfAborted(); }
  if (books.some(foreign)) {
    try { translated = await metadataTerms(language === "nl" ? "en" : "nl"); }
    catch { signal.throwIfAborted(); }
  }
  focus = keys.length <= 2 && keys[0]?.length >= 6 ? keys[0] : "";
  const matchingKeys = [...new Set([...keys, ...originalKeys])];
  const keywords = (b: Book) =>
    foreign(b) && translated.length ? translated : keys;

  const summarize =
    books.length === 1 &&
    /samenvat|vat .*samen|summari|vertaal|translate/i.test(q);
  // Multiple occurrences and partial matches inside unrelated words add no evidence.
  // Allow adjacent terms written as a single compound, but no arbitrary substrings.
  const ordered = q.toLowerCase().match(/[\p{L}\p{N}]+/gu) || [];
  const compounds = ordered
    .slice(1)
    .map((w, i) => [ordered[i], w])
    .filter(([a, b]) => keys.includes(a) && keys.includes(b));
  const rank = (s: string) => {
    const words = new Set(s.toLowerCase().match(/[\p{L}\p{N}]+/gu));
    for (const [a, b] of compounds)
      if (words.has(a + b)) {
        words.add(a);
        words.add(b);
      }
    return matchingKeys.filter((k) => k.split("-").every((w) => words.has(w))).length;
  };
  const match = (s: string) =>
    Math.max(
      rank(s),
      englishCoverage(s, translated),
    );
  let failed = 0;
  const unindexed: Book[] = [];
  const collectionHits: Source[][] = Array.from({ length: books.length }, () => []);
  let started = 0;
  const searchCollection = async ({ book: b, position: i }: { book: Book; position: number }) => {
    const collected = collectionHits[i];
    signal.throwIfAborted();
    progress(
      t("Doorzoeken", "Searching") +
        " · " +
        (++started) +
        " / " +
        books.length +
        " · " +
        b.Title,
    );
    try {
      if (b.Format) {
        const contents = b.Format === "PDF" && !explicitDocumentSearch
          ? await index.lookupCached(b, session, signal) : await index.lookup(b, session, signal);
        if (!contents) { unindexed.push(b); return; }
        const { text, lower } = contents;
        const candidates: Source[] = [];
        for (let j = 0; j < text.length; j++) {
          const line = lower[j];
          if (!line) continue;
          const key = keywords(b).find((k) => line.includes(k));
          if (!key && !summarize) continue;
          const at = key ? line.indexOf(key) : 0;
          const snippet = text[j].slice(Math.max(0, at - 175), at + 330);
          const title =
            b.Format === "PDF"
              ? t("pagina", "page")
              : b.Format === "EPUB"
                ? t("alinea", "paragraph")
                : t("regel", "line");
          candidates.push({
            ID: b.ID,
            Title: b.Title + " · " + title + " " + (j + 1),
            Path: String(j + 1),
            Text: snippet,
            score: match(snippet),
          });
          if (summarize && candidates.length === 5) break;
        }
        collected.push(
          ...candidates
            .sort((a, b) => (b.score ?? 0) - (a.score ?? 0))
            .slice(0, summarize ? 5 : 3),
        );
      } else if (keywords(b).length) {
        const searchBook = (Query: string) =>
          call<{ Hits: { Title: string; Path: string; Snippet: string }[] }>(
            session,
            "wiki/search",
            { ID: b.ID, Query },
            signal,
          );
        const searched = await relaxedSearch(keywords(b), searchBook);
        const query = searched.query;
        let r = searched.result;
        if (
          focus &&
          !foreign(b) &&
          query !== focus &&
          !r.Hits?.some((h) => mentions(h.Title + " " + h.Snippet))
        ) {
          const narrow = await searchBook(focus);
          if (narrow.Hits?.some((h) => mentions(h.Title + " " + h.Snippet)))
            r = narrow;
        }
        r = await compoundSearch(keywords(b), r, searchBook, signal);
        for (const hit of (r.Hits || []).slice(0, 24)) {
          let text = hit.Snippet?.replace(/\[\d+\]/g, "").trim();
          if (
            !documentsOnly &&
            focus &&
            query === focus &&
            r.Hits.length === 1 &&
            !mentions(text || "")
          ) {
            const full = await call<string>(
              session,
              "wiki/text",
              { ID: b.ID, Path: hit.Path },
              signal,
            );
            const at = full?.toLowerCase().indexOf(focus);
            if (at >= 0) text = full.slice(Math.max(0, at - 120), at + 300);
          }
          if (!match((text || "") + " " + hit.Title)) continue;
          text ||= "";
          collected.push({
            ID: b.ID,
            Title: b.Title + " · " + hit.Title,
            Text: text.slice(0, 720),
            Path: hit.Path,
            score: match(text) + 2 * match(hit.Title),
          });
        }
      }
    } catch {
      signal.throwIfAborted();
      failed++;
    }
    if (i % 8 === 0) await new Promise((r) => setTimeout(r, 0));
  };
  const jobs = books.map((book, position) => ({ book, position }));
  await Promise.all([
    boundedVisit(jobs.filter(({ book }) => !book.Format), 2, searchCollection),
    boundedVisit(jobs.filter(({ book }) => !!book.Format), 1, searchCollection),
  ]);
  found.push(...collectionHits.flat());
  const follow =
    /^(en |and |hoe zit|what about|waar |welke |what |how |waarom |why )/i.test(
      q,
    ) || /\b(die|dat|daar|it|that|them|hiervan)\b/i.test(q);
  if (previous && follow)
    for (const ref of previous.refs)
      if (
        books.some((b) => b.ID === ref.ID) &&
        !found.some((x) => x.ID === ref.ID && x.Path === ref.Path)
      )
        found.push({ ...ref, score: rank(ref.Text) });
  const applicable = (ref: Source) => {
    if (!automatic || summarize) return true;
    const zones = (ref.Title + " " + ref.Text).match(
      /\b(?:hardiness\s+|usda\s+|klimaat)?zone\s*\d{1,2}[ab]?\b/gi,
    );
    return (
      !zones || zones.every((z) => q.toLowerCase().includes(z.toLowerCase()))
    );
  };
  // A shared generic word alone is weak evidence for a multi-term question.
  const useful = (ref: Source) => {
    if (!automatic || summarize) return true;
    if (!applicable(ref)) return false;
    const text = ref.Title.split(" · ").slice(1).join(" ") + " " + ref.Text;
    if (
      match(text) <
        Math.max(Math.min(2, keys.length), Math.ceil(keys.length / 2)) &&
      !(
        follow &&
        match(text) > 0 &&
        previous?.refs.some((r) => r.ID === ref.ID && r.Path === ref.Path)
      )
    )
      return false;
    // For timing questions look for a date, time or condition in the passage itself.
    if (
      /\b(wanneer|hoe laat|when|what time)\b/i.test(q) &&
      !/\d|\b(januari|februari|maart|april|mei|juni|juli|augustus|september|oktober|november|december|january|february|march|may|june|july|august|october|lente|voorjaar|zomer|herfst|najaar|winter|spring|summer|autumn|fall|zodra|vanaf|na|vooraf|after|before|until|during|once|tijdens|als|uur|dagen|weken|maanden|jaar|weeks|days|months|years)\b|vorst|frost/i.test(
        ref.Text,
      )
    )
      return false;
    return true;
  };
  const ranked = found.filter(applicable).sort((a, b) => (b.score ?? 0) - (a.score ?? 0));
  if (automatic && !summarize && !keys.length && !translated.length) return { refs: [], failed, unindexed };
  if (automatic && !reranking && !semantic && ranked.length) {
    progress(t("Bronteksten lezen…", "Reading source texts…"));
    const prepared: Source[] = [];
    for (const ref of budgetCandidates(ranked).slice(0, 6)) {
      signal.throwIfAborted();
      try {
        const book = books.find(item => item.ID === ref.ID);
        let body = "";
        if (book?.Format) {
          const pages = await index.lookupCached(book, session, signal);
          body = pages?.text[Number(ref.Path) - 1] || "";
        } else {
          body = await call<string>(session, "wiki/text", { ID: ref.ID, Path: ref.Path }, signal);
        }
        signal.throwIfAborted();
        if (!body) continue;
        const passage = nativePassage(passageCandidates(body), match, signal);
        if (passage) prepared.push({ ...ref, Text: passage, ranked: true });
      } catch { signal.throwIfAborted(); failed++; }
    }
    return { refs: prepared, failed, unindexed };
  }
  if ((reranking || documentsOnly) && ranked.length && (!summarize || documentsOnly)) {
    progress(t("Bronteksten lezen…", "Reading source texts…"));
    let original = ranked.slice(0, 12);
    let linked: Source[] = [];
    if (reranking) {
      progress(t("Bronkandidaten vergelijken…", "Comparing source candidates…"));
      const allCandidates = budgetCandidates(ranked);
      const selected = await rerankedSelection(allCandidates, async (batch, top) => {
        signal.throwIfAborted();
        return rankTexts(batch.map((ref) => ref.Title + "\n" + ref.Text), top);
      });
      if (selected) original = selected;
      if (original.length) {
        progress(t("Bronverwijzingen vergelijken…", "Comparing source links…"));
        const seed = original.find((ref) => !books.find((book) => book.ID === ref.ID)?.Format);
        if (seed && reranking) {
          try {
            const links = await call<{ Title: string; Path: string }[]>(session, "wiki/links", { ID: seed.ID, Path: seed.Path }, signal);
            const seen = new Set(original.map((ref) => ref.ID + "\0" + ref.Path));
            const targets: Source[] = [];
            const book = books.find((item) => item.ID === seed.ID)!;
            for (const link of Array.isArray(links) ? links.slice(0, 64) : []) {
              if (!link || typeof link.Path !== "string" || typeof link.Title !== "string" || !link.Path || !link.Title) continue;
              const key = seed.ID + "\0" + link.Path;
              if (seen.has(key)) continue;
              seen.add(key);
              targets.push({ ID: seed.ID, Path: link.Path, Title: book.Title + " · " + link.Title, Text: "" });
            }
            // Every rank request retains the existing 12-candidate limit.
            // At most 64 metadata titles become <=12 finalists and <=4 fulltext targets.
            const finalists: Source[] = [];
            for (let offset = 0; offset < targets.length && reranking; offset += 12) {
              signal.throwIfAborted();
              const batch = targets.slice(offset, offset + 12);
              const order = await rankTexts(batch.map((ref) => ref.Title), 2);
              for (const i of order) if (batch[i]) finalists.push(batch[i]);
            }
            if (reranking && finalists.length) {
              const order = await rankTexts(finalists.slice(0, 12).map((ref) => ref.Title), 4);
              linked = order.map((i) => finalists[i]).filter((ref): ref is Source => !!ref);
            }
          } catch {
            signal.throwIfAborted();
          }
        }
      }
    }
    // Original and one-hop candidates share the existing 12-article fulltext cap.
    const pool = linked.length ? [...original.slice(0, 12 - linked.length), ...linked] : original;
    for (const ref of pool) {
      signal.throwIfAborted();
      const book = books.find((item) => item.ID === ref.ID);
      if (book?.Format) {
        if (reranking || documentsOnly) {
          try {
            const pages = await index.lookup(book, session, signal);
            const page = pages.text[Number(ref.Path) - 1];
            ref.overview = page ? sourceBytes(page, 1800) : "";
            ref.Text = page ? await literalPassage(page) : "";
          } catch {
            signal.throwIfAborted();
            ref.Text = "";
          }
        }
        continue;
      }
      try {
        const article = await call<string>(session, "wiki/text", { ID: ref.ID, Path: ref.Path }, signal);
        if (article) {
          ref.overview = sourceBytes(article, 1800);
          ref.Text = await literalPassage(article);
        }
        else if (documentsOnly) ref.Text = "";
      } catch {
        signal.throwIfAborted();
        if (documentsOnly) ref.Text = "";
      }
    }
    const readable = pool.filter((ref) => ref.Text.trim());
    if (reranking && readable.length) {
      progress(t("Bronnen rangschikken…", "Ranking sources…"));
      const order = await rankTexts(readable.map(r => r.Title + "\n" + r.Text), 6);
      if (order.length) return { refs: order.map(i => ({...readable[i], ranked: true})), failed, unindexed };
    }
    if (documentsOnly) return { refs: readable.slice(0, 6), failed, unindexed };
  }
  // A full text hit may point to a list item far outside the search snippet.
  // Read the matching entry before rejecting or ranking the snippet.
  if (focus && !summarize) {
    const direct: Source[] = [];
    for (const ref of ranked
      .filter((r) => mentions(r.Text + " " + r.Title))
      .slice(0, 3)) {
      const book = books.find((b) => b.ID === ref.ID);
      if (!book || book.Format) continue;
      try {
        const article = await call<string>(
          session,
          "wiki/text",
          { ID: ref.ID, Path: ref.Path },
          signal,
        );
        const entry = articleEntry(article, focus);
        if (!entry) continue;
        const passage = entryText(entry);
        if (
          rank(ref.Title.split(" · ").slice(1).join(" ") + " " + passage) <
          keys.length
        )
          continue;
        if (useful({ ...ref, Text: passage }))
          direct.push({ ...ref, Text: passage, entry });
      } catch {
        signal.throwIfAborted();
      }
    }
    if (direct.length) return { refs: direct, failed, unindexed };
  }
  if (semantic && ranked.length && !summarize) {
    progress(t("Passages vergelijken…", "Comparing passages…"));
    const pool = ranked.slice(0, 24);
    const scores = await similarity(pool.map((r) => r.Title + " " + r.Text));
    if (scores.length) {
      const best = Math.max(...scores);
      const selected = pool
        .map((ref, i) => ({
          ...ref,
          sim: scores[i],
          score: scores[i] + 0.035 * Math.min(6, ref.score ?? 0),
        }))
        .filter(
          (r) =>
            r.sim >= Math.max(0.32, best - 0.1) &&
            match(r.Title.split(" · ").slice(1).join(" ") + " " + r.Text) >=
              Math.min(2, keys.length, translated.length || 2),
        )
        .sort((a, b) => b.score - a.score)
        .slice(0, 3);
      progress(t("Brontekst lezen…", "Reading source text…"));
      for (const r of selected) {
        if (books.find((b) => b.ID === r.ID)?.Format) continue;
        try {
          const article = await call<string>(
            session,
            "wiki/text",
            { ID: r.ID, Path: r.Path },
            signal,
          );
          if (!article) continue;
          const score = (v: string) =>
            match(v) +
            (/\b(hoog|height|hoeveel|wanneer|when)\b/i.test(q) && /\d/.test(v)
              ? 1
              : 0);
          r.Text = bestPassage(article, r.Text, score);
        } catch {
          signal.throwIfAborted();
        }
      }
      return { refs: selected.filter(useful), failed, unindexed };
    }
  }
  if (!automatic || summarize) return { refs: ranked.slice(0, 5), failed, unindexed };

  const relevant = ranked.filter(useful);
  const threshold = (relevant[0]?.score ?? 0) * 0.6;
  return {
    refs: relevant.filter((r) => (r.score ?? 0) >= threshold).slice(0, 3),
    failed,
    unindexed,
  };
}

function sourceBytes(text: string, limit: number) {
  const bytes = new Uint8Array(limit);
  const { written } = new TextEncoder().encodeInto(text, bytes);
  return new TextDecoder().decode(bytes.subarray(0, written));
}

async function streamAnswer(
  session: string,
  body: unknown,
  signal: AbortSignal,
  update: (s: string) => void,
  proposal?: (msg: { tool?: string; permission?: string }) => void,
): Promise<string> {
  const res = await fetch("/api/ask", {
    method: "POST",
    headers: { "X-Session": session, Accept: "application/x-ndjson" },
    body: JSON.stringify(body),
    signal,
  });
  if (!res.ok) {
    throw Error("failed");
  }
  if (!res.body) throw Error("failed");
  if (!res.headers.get("content-type")?.includes("application/x-ndjson"))
    return res.json();
  const reader = res.body.getReader(),
    decoder = new TextDecoder();
  let buffer = "",
    text = "";
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) throw Error("incomplete");
      buffer += decoder.decode(value, { stream: true });
      const lines = buffer.split("\n");
      buffer = lines.pop()!;
      for (const line of lines) {
        const msg = JSON.parse(line);
        if (msg.error) throw Error(msg.error);
        if (typeof msg.answer === "string") {
          if (!msg.answer.trim()) throw Error("failed");
          proposal?.(msg); return msg.answer;
        }
        text += msg.delta;
        if (/(.{12,74}?)\1{5}$/u.test(text.slice(-450))) {
          await reader.cancel();
          throw Error("repeat");
        }
        if (msg.delta?.includes("\n")) {
          const lines = text
            .trimEnd()
            .split("\n")
            .slice(-6)
            .map((l) => l.replace(/^\s*\d+[.)]\s*/, "").trim());
          if (
            lines.length === 6 &&
            lines.every((l, i) => l.length > 18 && l === lines[i % 2])
          ) {
            await reader.cancel();
            throw Error("repeat");
          }
        }
        update(text);
      }
    }
  } finally {
    reader.releaseLock();
  }
}
type Work = { Stage: string; Read: number; Total: number; Tokens: number };
function AnswerProgress({
  session,
  t,
  message,
  asking,
}: {
  session: string;
  t: T;
  message: string;
  asking: boolean;
}) {
  const [work, setWork] = useState<Work>();
  const [seconds, setSeconds] = useState(0);
  useEffect(() => {
    const start = performance.now();
    const timer = setInterval(
      () => setSeconds(Math.floor((performance.now() - start) / 1000)),
      1000,
    );
    return () => clearInterval(timer);
  }, []);
  useEffect(() => {
    if (!asking) return;
    const ctrl = new AbortController();
    let timer: number;
    async function poll() {
      try {
        const p = await call<Work>(
          session,
          "ai-progress",
          undefined,
          ctrl.signal,
        );
        if (!ctrl.signal.aborted) setWork(p);
      } catch {
        /* The answer request remains authoritative. */
      }
      if (!ctrl.signal.aborted) timer = window.setTimeout(poll, 350);
    }
    void poll();
    return () => {
      ctrl.abort();
      clearTimeout(timer);
    };
  }, [session, asking]);
  const labels: Record<string, string> = {
    prepare: t("Model kiezen", "Selecting model"),
    runtime: t("AI-software voorbereiden", "Preparing AI software"),
    check: t("Model lezen en controleren", "Reading and verifying model"),
    load: t("Model in het geheugen laden", "Loading model into memory"),
    run: t(
      "Model laden en antwoord maken",
      "Loading model and generating answer",
    ),
    generate: work?.Tokens
      ? t("Antwoord schrijven", "Writing answer")
      : t("Vraag verwerken", "Processing question"),
  };
  const pct = work?.Total
    ? Math.min(100, Math.floor((work.Read * 100) / work.Total))
    : undefined;
  const label =
    work?.Stage === "generate" &&
    message === t("Zoektermen vertalen…", "Translating search terms…")
      ? message
      : labels[work?.Stage || ""] || message;
  return (
    <div class="ai-progress" data-stage={work?.Stage}>
      <div>
        <span role="status">{label}</span>
        <span>
          {pct !== undefined
            ? pct + "% · "
            : work?.Tokens
              ? work.Tokens + " tokens · "
              : ""}
          {Math.floor(seconds / 60)}:{String(seconds % 60).padStart(2, "0")}
        </span>
      </div>
      {pct !== undefined ? (
        <progress aria-label={label} value={pct} max={100} />
      ) : (
        <div class="ai-working" aria-hidden="true" />
      )}
    </div>
  );
}
function ModelControl({cfg,session,t,busy}:{cfg:Info;session:string;t:T;busy:boolean}){
 const nl=t("nl","en")==="nl";
 const [choice,select]=useState(localModelChoice(cfg));
 const [saving,save]=useState(false);
 const [error,setError]=useState("");
 const options=(cfg.Files||[]).filter(f=>f.Ready&&(f.Name.startsWith("ai-qwen-")||f.Name.startsWith("ai-library-model-")));
 const active=options.find(f=>f.Name===cfg.Active);
 const chosen=options.find(f=>f.Name===choice);
 const fit=chosen&&advice(chosen,cfg,nl)[0];
 const current=localModelChoice(cfg);
 useEffect(()=>select(current),[current]);
 const loaded=options.find(f=>f.Name===cfg.Loaded);
 const reason=!cfg.Automatic&&!cfg.Model?t("Lokale AI staat uit.","Local AI is off."):
 !cfg.Supported?t("De AI-runtime voor deze computer ontbreekt.","The AI runtime for this computer is unavailable."):
 !options.length?t("Download een geschikt model via Content beheren.","Download a compatible model in Content management."):
 !active?t("Controleer het beschikbare RAM en de installatie van het gekozen model.","Check available RAM and the model installation."):
 cfg.Automatic?(loaded?t("Automatisch behoudt het geladen model.","Automatic keeps the loaded model."):t("Automatisch kiest op basis van beschikbare modellen en RAM, met voorkeur voor geheugenruimte over.","Automatic considers installed models and RAM, preferring to leave memory free.")):
 cfg.Model===cfg.Active?t("Je hebt dit model zelf gekozen.","You selected this model."):t("Je keuze is hier niet beschikbaar. Een lokaal alternatief is geselecteerd.","Your preferred model is unavailable here. A local alternative was selected.");
 async function apply(){
 save(true);setError("");
 try{
 const {Personal,Calculator,DisableSystemFacts,DisableReaderTools,SupplyTools,SystemPrompt,Vulkan}=cfg;
 await call(session,"ai-settings",{...modelPreferenceForSave(cfg,choice,true),ModelEdited:true,Personal,Calculator,DisableSystemFacts,DisableReaderTools,SupplyTools,SystemPrompt,Vulkan});
 window.dispatchEvent(new Event("ai-change"));
 }catch{setError(t("Modelkeuze niet opgeslagen.","Could not save your selection."))}finally{save(false)}
 }
 return <details class="model-control">
 <summary>{active?.Title||t("Lokale AI","Local AI")} · {busy?t("Bezig","Busy"):cfg.Loaded==="unknown"?t("Laadstatus onbekend","Load status unknown"):loaded?t("Geladen","Loaded"):active?t("Laadt bij je volgende vraag","Loads on your next question"):t("Niet geladen","Not loaded")}</summary>
 <p>{reason} {t("RAM voor AI","AI memory budget")} · {cfg.Available?memoryLabel(cfg.Available,nl):t("onbekend","unknown")}</p>
 {cfg.ModelPreferenceScope==="host"&&<p>{t("Modelkeuze voor deze computer. Automatisch kiest hier een passend geïnstalleerd model.","Model choice for this computer. Automatic selects a suitable installed model here.")}</p>}
 <div><select aria-label={t("AI-model kiezen","Choose AI model")} disabled={busy||saving||!cfg.Writable} value={choice} onChange={e=>select(e.currentTarget.value)}>
 <option value="auto">{t("Automatisch","Automatic")}</option>
 {options.map(f=><option value={f.Name}>{f.Title} · ≈ {estimate(f)}{" "}{uiText("GB RAM")}</option>)}
 {cfg.Model&&current===cfg.Model&&!options.some(f=>f.Name===cfg.Model)&&<option disabled value={cfg.Model}>{cfg.Model} · {t("niet beschikbaar","unavailable")}</option>}
 <option value="">{t("AI uit","AI off")}</option></select>
 <button type="button" disabled={saving||busy||!cfg.Writable||choice===current||fit==="low"} onClick={apply}>{t("Toepassen","Apply")}</button></div>
 {fit==="low"&&<p role="alert">{t("Dit model past nu niet in het RAM-budget. Maak geheugen vrij of kies een kleiner model.","Not enough available RAM. Free memory or select a smaller model.")}</p>}
 {fit==="tight"&&<p role="status">{t("Dit model laat weinig RAM over. Je computer kan trager worden.","This model leaves little RAM free and may slow down your computer.")}</p>}
 {error&&<p role="alert">{error}</p>}
 </details>
}

// One active conversation per page session. Never write temporary chats to disk.
let liveChat: {session:string; turns:Turn[]; id:string; top:number; follow:boolean; temporary:boolean; mode:string; scope:string; pinned?:Source} | undefined;
// Keep a streaming answer alive across navigation without keeping the old view mounted.
type Stream = {session:string; ctrl:AbortController; draft:Turn; update?:(turn:Turn,done:boolean,id:string)=>void};
let stream:Stream|undefined;
export function Assistant({
  packages,
  session,
  books,
  index,
  reader,
  open,
  t,
  input,
  setInput,
  classic,
  scope,
  filter,
  children,
}: {
  session: string;
  packages: Book[];
  books: Book[];
  index: DocumentIndex;
  reader: boolean;
  open: (id: string, path?: string) => void;
  t: T;
  input: string;
  setInput: (v: string) => void;
  classic: (q: string) => void;
  scope: string;
  filter: (id: string) => void;
  children: (
    discuss?: (
      book: Book,
      hit: { Title: string; Path: string; Snippet: string },
    ) => void,
    eligible?: Book[],
  ) => import("preact").ComponentChildren;
}) {
  if(liveChat?.session !== session) liveChat = undefined;
  if(stream && stream.session!==session){stream.ctrl.abort();stream=undefined;}
  const resume = useRef(liveChat).current;
  const ongoing = useRef(stream).current;
  const [radioPacks, setRadioPacks] = useState<Book[]>([]);
  const localPackages = () => packages.filter(b => !b.ID.startsWith("app:") || cfg?.Personal);
  const [cfg, configure] = useState<Info>();
  const [pinned, pin] = useState<Source|undefined>(resume?.pinned);
  const [reading, readSource] = useState<Source>();
  const [temporary, setTemporary] = useState(resume?.temporary ?? false);
  const [plain, showPlain] = useState(false),
    [mode, choose] = useState(resume?.mode ?? "auto"),
    [turns, setTurns] = useState<Turn[]>(resume?.turns ?? []);
  const [draft, preview] = useState<Turn|undefined>(ongoing?.draft);
  const [progress, report] = useState(ongoing?"…":""),
    [error, fail] = useState(""),
    [pending, ask] = useState(ongoing?.draft.q??"");
  const controller = useRef<AbortController | null>(ongoing?.ctrl??null);
  const stopping = useRef<AbortController | null>(null);
  const [stopPending, setStopPending] = useState(false);
  const [mcpConsent,setMCPConsent]=useState<{name:string;connect:boolean;resolve:(ok:boolean)=>void}>();
  function confirmMCP(name:string,connect:boolean,signal:AbortSignal){
    if(signal.aborted)return Promise.resolve(false);
    report(t("Wacht op je bevestiging","Waiting for your confirmation"));
    return new Promise<boolean>(resolve=>{
      const finish=(ok:boolean)=>{signal.removeEventListener("abort",cancel);setMCPConsent(undefined);resolve(ok)};
      const cancel=()=>finish(false);
      signal.addEventListener("abort",cancel,{once:true});
      setMCPConsent({name,connect,resolve:finish});
    });
  }

  const field = useRef<HTMLTextAreaElement>(null);
  const [dragging, drag] = useState(false);
  const [loadingPhoto, loading] = useState(false);
  const photoRevision = useRef(0);
  const picker = useRef<HTMLInputElement>(null);
  const [photoHelp, explainPhoto] = useState(false);
  const [doc, setDoc] = useState<{
    name: string;
    text: string;
    from: number;
  }>();
  const [photo, attach] = useState("");
  const transcript = useRef<HTMLDivElement>(null);
  const followBottom = useRef(resume?.follow ?? true);
  const scrollDirection = useRef(0);
  const lastScrollTop = useRef(resume?.top ?? 0);
  const touchY = useRef<number | undefined>(undefined);
  function scrollIntent(direction: number) {
    scrollDirection.current = direction;
    if (direction < 0) followBottom.current = false;
    else if (direction > 0) {
      const el = transcript.current;
      if (el && el.scrollHeight - el.scrollTop - el.clientHeight < 4) followBottom.current = true;
    }
  }
  const length = Array.from(input).length;
  useLayoutEffect(() => {
    const el = field.current;
    if (!el) return;
    el.style.height = "auto";
    if (input) el.style.height = el.scrollHeight + "px";
  }, [input, plain, cfg?.Active]);
  const chatting = Boolean(turns.length || pending) && !plain;
  useLayoutEffect(() => {
    if (chatting && transcript.current) {
      transcript.current.parentElement?.scrollIntoView({block:"start"});
      if(!followBottom.current) transcript.current.scrollTop = lastScrollTop.current;
    }
  }, [chatting,cfg?.Active]);
  useLayoutEffect(() => {
    const el = transcript.current;
    if (chatting && el && followBottom.current) {
      el.scrollTop = el.scrollHeight;
      lastScrollTop.current = el.scrollTop;
    }
  }, [chatting, turns, draft, pending, progress, error,cfg?.Active,mcpConsent]);
  type Saved = { ID: string; Title: string; Updated: number; Turns?: Turn[] };
  const [chats, setChats] = useState<Saved[]>([]);
  const [listVisible, list] = useState(false);
  const [query, find] = useState("");
  const [saveError, notice] = useState("");
  const conversation = useRef(resume?.id ?? "");
  useLayoutEffect(() => {
    liveChat = turns.length || pending ? {session,turns,id:conversation.current,top:lastScrollTop.current,follow:followBottom.current,temporary,mode,scope,pinned} : undefined;
  }, [session,turns,temporary,mode,scope,pinned,pending]);
  useLayoutEffect(()=>{
    if(!ongoing || ongoing!==stream)return;
    ongoing.update=(turn,done,id)=>{
      if(!done){preview(turn);return;}
      conversation.current=id;
      setTurns([...turns,turn]);preview(undefined);report("");ask("");controller.current=null;
    };
    return ()=>{ongoing.update=undefined};
  },[]);
  const sequence = useRef(Promise.resolve());
  function historyAction(Action: string, ID = "", Title = "", Turns?: Turn[]) {
    const data = {
      Action,
      ID,
      Title,
      Turns: Turns?.map(({ q, a, mode, refs, filename, stopped }) => ({
        stopped,
        q,
        a,
        mode,
        refs,
        filename,
      })),
    };
    sequence.current = sequence.current
      .then(async () => {
        const rows = await call<Saved[]>(session, "chats", data);
        if (Action === "open") {
          if (!rows[0]?.Turns) throw Error();
          reset();
          conversation.current = ID;
          setTemporary(false);
          choose("auto");
          filter("");
          setInput("");
          list(false);
          setTurns(rows[0].Turns);
        } else {
          setChats(rows);
          if (Action === "delete" && conversation.current === ID) reset();
        }
        notice("");
      })
      .catch(() =>
        notice(
          t(
            "Gesprekken konden niet worden gelezen of bewaard. Controleer de schijf en de beschikbare ruimte.",
            "Could not read or save conversations. Check drive access and space.",
          ),
        ),
      );
  }
  useEffect(() => {
    historyAction("list");
  }, [session]);
  function finishTurn(turn: Turn) {
    const next = [...turns, turn];
    setTurns(next);
    if (!temporary && cfg?.Writable) {
      if (!conversation.current) conversation.current = crypto.randomUUID();
      historyAction("save", conversation.current, "", next);
    }
    if(stream && stream.ctrl===controller.current){
      if(liveChat?.session===session){liveChat.turns=next;liveChat.id=conversation.current;}
      stream.update?.(turn,true,conversation.current);
      stream=undefined;
    }
  }
  function exportChat() {
    const data = turns
      .map((turn) =>
        [
          "## " + turn.q,
          turn.a,
          ...turn.refs.map(
            (v, i) => "[" + (i + 1) + "] " + v.Title + " · " + v.Path,
          ),
        ].join("\n\n"),
      )
      .join("\n\n");
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([data], { type: "text/markdown" }));
    a.download = "CarryOnDrive.md";
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  }
  const prev = turns.at(-1);
  function reset() {
    if (stopping.current) return;
    liveChat = undefined;
    if(stream?.ctrl===controller.current)stream=undefined;
    lastScrollTop.current = 0;
    pin(undefined);
    readSource(undefined);
    conversation.current = "";
    followBottom.current = true;
    explainPhoto(false);
    setDoc(undefined);
    attach("");
    photoRevision.current++;
    loading(false);
    drag(false);
    controller.current?.abort();
    controller.current = null;
    preview(undefined);
    setTurns([]);
    report("");
    ask("");
    fail("");
  }
  useEffect(() => {
    let alive = true;
    let timer: number;
    let revision = 0;
    function refresh() {
      window.clearTimeout(timer);
      const current = ++revision;
      showPlain(false);
      async function check() {
        try {
          const v = await call<Info>(session, "ai");
          if (!alive || revision !== current) return;
          configure(v);
          if (v.Automatic && v.Packages.some((f) => f.Queued))
            timer = window.setTimeout(check, 3000);
        } catch {
          if (alive && revision === current) configure(undefined);
        }
      }
      void check();
    }
    if(resume) filter(resume.scope);
    refresh();
    window.addEventListener("ai-change", refresh);
    return () => {
      alive = false;
      window.clearTimeout(timer);
      if(stream?.ctrl!==controller.current) controller.current?.abort();
      window.removeEventListener("ai-change", refresh);
    };
  }, [session]);
  const vision = !!cfg?.Vision;
  async function addPhoto(file?: File) {
    if (!file || progress) return;
    const documentFile = /\.(pdf|docx|txt|md|csv)$/i.test(file.name);
    if (!vision && !documentFile) {
      explainPhoto(true);
      return;
    }
    const revision = ++photoRevision.current;
    loading(true);
    fail("");
    attach("");
    setDoc(undefined);
    explainPhoto(false);
    try {
      if (documentFile) {
        if (file.size > 20 * 1024 * 1024) throw Error();
        const text = (
          /\.docx$/i.test(file.name)
            ? await fetch("/api/attachment/docx", {
                method: "POST",
                headers: { "X-Session": session },
                body: file,
              }).then(async (r) => {
                if (!r.ok) throw Error();
                return (await r.json()) as string;
              })
            : /\.pdf$/i.test(file.name)
              ? (
                  await readPDF(
                    await file.arrayBuffer(),
                    new AbortController().signal,
                  )
                ).join("\n")
              : await file.text()
        ).trim();
        if (!text || text.includes("\0")) throw Error();
        if (revision === photoRevision.current) {
          setDoc({ name: file.name, text, from: turns.length });
          field.current?.focus({ preventScroll: true });
        }
        return;
      }
      const data = await photoData(file);
      if (revision !== photoRevision.current) return;
      attach(data);
      field.current?.focus({ preventScroll: true });
    } catch {
      if (revision === photoRevision.current)
        fail(
          documentFile
            ? t(
                "Geen leesbare tekst. Kies een tekst-pdf, DOCX, TXT, MD of CSV tot 20 MB.",
                "No readable text. Choose a searchable PDF, DOCX, TXT, MD or CSV up to 20 MB.",
              )
            : t(
                "Kies een JPG, PNG of WebP tot 20 MB.",
                "Choose a JPG, PNG or WebP up to 20 MB.",
              ),
        );
    } finally {
      if (revision === photoRevision.current) loading(false);
    }
  }
  useEffect(()=>{
    if(progress)return;
    const c=new AbortController();
    const update=()=>{if(!document.hidden)void call<Info>(session,"ai",undefined,c.signal).then(v=>{if(!c.signal.aborted)configure(v)}).catch(()=>{})};
    const once=window.setTimeout(update,800);
    const timer=window.setInterval(update,30000);
    return ()=>{c.abort();clearTimeout(once);clearInterval(timer)};
  },[session,progress,turns]);
  if (!cfg) return <>{children()}</>;
  const modelControl=<><HardwareAdvice cfg={cfg} t={t} session={session} save={async()=>{
    const saved=await call<boolean>(session,"ai/hardware-warning",undefined,AbortSignal.timeout(7000));
    if(saved===true)configure(current=>current?{...current,HardwareWarningDismissed:true}:current);
    return saved;
  }}/><ModelControl cfg={cfg} session={session} t={t} busy={!!progress}/></>;
  const available = !!cfg.Active;
  const choices = books.filter(
    (b) =>
      (cfg.Personal || !b.ID.startsWith("loose:")) &&
      !b.Broken &&
      (b.Format ? ["PDF", "EPUB", "TXT"].includes(b.Format) : reader),
  );
  const lang = t("nl", "en");
  const unknown = t(
    "Ik vond geen onderbouwd antwoord in de gekozen bronnen.",
    "I found no supported answer in the selected sources.",
  );
  function reportCoverage(result: { failed: number; unindexed: Book[] }) {
    const notices: string[] = [];
    if (result.failed) notices.push(t("Niet alle collecties konden worden doorzocht.", "Some collections could not be searched."));
    if (result.unindexed.length) notices.push(
      t("Geen bruikbare tekstindex voor ", "No usable text index for ") + result.unindexed.length +
      t(" document(en): ", " document(s): ") + result.unindexed.slice(0, 3).map((book) => book.Title).join(", ") +
      (result.unindexed.length > 3 ? " …" : "") + ". " +
      t("Deze zijn niet doorzocht. Kies zo'n document afzonderlijk voor zoeken in de volledige tekst.", "These were not searched. Select an individual document to search its full text."),
    );
    if (notices.length) fail(notices.join(" "));
  }
  function fallback() {
    controller.current?.abort();
    const q = (input || pending || prev?.q || "").slice(0, 200);
    setInput(q);
    classic(q);
    showPlain(true);
  }
  async function send() {
    let partial: Turn | undefined;
    const q = input.trim();
    if (!q || loadingPhoto || progress || stopping.current || length > 6000) return;
    const c = new AbortController();
    controller.current = c;
    const signal = c.signal;
    fail("");
    report(t("Vraag bekijken…", "Reading question…"));
    followBottom.current = true;
    ask(q);
    setInput("");
    try {
      const mcpEligible = !doc && !photo && (mode === "auto" || mode === "chat");
      const local = mcpEligible && !scope;
      if (mcpEligible) {
        type Server = {ID:string;Name:string;URL:string;Enabled:boolean};
        type Plan = {Server?:Server;Connect?:Server;Name:string;Message:string;Arguments?:object;Design?:string;Continue?:string;Done?:boolean;Stage?:string};
        const rpc = <R,>(body:object) => call<R>(session,"mcp",body,signal);
        const finish = (a:string) => finishTurn({q,a,extra:"",refs:[],mode:"mcp"});
        const previous = turns.slice(-6).some(x=>x.mode==="mcp")
          ? turns.slice(-6).map(x=>x.q.slice(0,800)+"\n"+x.a.slice(0,600)).join("\n") : "";
        let sent = false;
        try {
          let plan = await call<Plan>(session,"mcp-plan",{Question:q,Previous:previous},signal);
          signal.throwIfAborted();
          if (plan.Message) { finish(plan.Message); return; }
          if (plan.Connect) {
            const server = plan.Connect;
            if (!await confirmMCP(server.Name,true,signal)) {
              signal.throwIfAborted();
              finish(t("Geen server toegevoegd.","No server added.")); return;
            }
            const {Servers} = await rpc<{Servers:Server[]}>({Action:"save",Server:server});
            const added = [...Servers].reverse().find(s=>s.URL===server.URL && s.Name===server.Name);
            if (!added) throw Error();
            try {
              const {Tools} = await rpc<{Tools:unknown[]}>({Action:"tools",ID:added.ID});
              finish(added.Name+" · "+Tools.length+t(" tools beschikbaar. Geef nu je opdracht."," tools available. Enter your request now."));
            } catch {
              signal.throwIfAborted();
              finish(t("Server opgeslagen. Verbinding mislukt. Controleer de poort bij Instellingen.","Server saved. Connection failed. Check the port in Settings."));
            }
            return;
          }
          if (plan.Server && plan.Name && plan.Arguments) {
            const server = plan.Server;
            let approved=false;
            let completed=0;
            for(let step=0;!signal.aborted;step++){
            signal.throwIfAborted();
            if(plan.Server?.ID!==server.ID || !plan.Name || !plan.Arguments) throw Error();

            if(!approved){
              approved=await confirmMCP(server.Name,false,signal);
              signal.throwIfAborted();
              if(!approved){finish(t("Geannuleerd.","Cancelled."));return;}
            }
            report(t("MCP uitvoeren · stap ","Running MCP · step ")+(step+1)+(plan.Stage?" · "+plan.Stage:""));
            const {Review,Server}=await rpc<{Review:unknown;Server:Server}>({Action:"prepare",ID:server.ID,Name:plan.Name,Arguments:plan.Arguments});
            if(!Review || Server.ID!==server.ID || Server.URL!==server.URL || Server.Name!==server.Name) throw Error();
            signal.throwIfAborted();

            if (approved && plan.Design) {
              const current = await call<{Design:string}>(session,"cad-edit",{Inspect:true,ID:server.ID},signal);
              const signature = (raw:string) => {const d=JSON.parse(raw);return JSON.stringify([d.name,d.bodies]);};
              if (signature(current.Design)!==signature(plan.Design)) {
                await rpc({Action:"resolve",Review,Approved:false});
                finish(t("Het ontwerp is intussen gewijzigd. Probeer opnieuw.","Design changed. Try again."));return;
              }
            }
            sent=approved;
            const reply=await rpc<{Result:string}>({Action:"resolve",Review,Approved:approved});
            if (!approved) {finish(t("Geannuleerd.","Cancelled."));return;}
            completed++;
            if(!plan.Continue){finish(server.Name+" · "+plan.Name+"\n\n"+(reply.Result || t("Geen uitvoer ontvangen.","No output returned.")));return;}
            report(t("Ontwerp controleren…","Checking design…"));
            plan=await call<Plan>(session,"mcp-plan",{Question:q,Continue:plan.Continue,Result:reply.Result||""},signal);
            signal.throwIfAborted();
            if(plan.Done || plan.Message){finish(server.Name+"\n\n"+(plan.Message || t("Uitvoering voltooid.","Execution completed."))+"\n\n"+completed+t(" toolaanroepen afgehandeld."," tool calls processed."));return;}
            }
            signal.throwIfAborted();return;
          }
        } catch {
          signal.throwIfAborted();
          finish(sent?t("Uitvoering niet bevestigd. Controleer de server voordat je opnieuw probeert.","Execution unconfirmed. Check the server before retrying."):t("MCP-opdracht mislukt. Controleer de lokale server en het model.","MCP planning failed. Check the local server and model."));
          return;
        }
      }
      const pkg = local ? packageIntent(q) : undefined;
      if (pkg) {
        const finish = (a:string, found=false) => finishTurn({q,a,extra:"",refs:[],mode:found ? "packages" : "package-status"});
        if (cfg?.DisableReaderTools) {
          finish(t("Schakel bibliotheekopdrachten in bij Lokale AI.", "Enable library commands in Local AI."));
          return;
        }
        let packs:Book[] = [];
        if (pkg.kind === "radio") {
          try {
            packs = await call<Book[]>(session,"packs?action=inventory",undefined,signal);
            signal.throwIfAborted();
            setRadioPacks(packs);
          } catch {
            signal.throwIfAborted();
            finish(t("De LoRa-pakketten konden niet worden gecontroleerd.", "Unable to check LoRa packages."));
            return;
          }
        }
        const found = packageMatches(pkg,[...packs,...localPackages()]);
        finish(found.length ? t("Gevonden op CarryOn · ", "Found on CarryOn · ") + found.length + ". " +
          t("Kies een pakket om het in de bibliotheek te bekijken.", "Select a package to view it in the library.") :
          t("Geen passende pakketten gevonden op CarryOn.", "No matching packages found on CarryOn."), found.length > 0);
        return;
      }
      const map = local ? mapIntent(q) : undefined;
      if (map !== undefined) {
        const a = !map
          ? t("Geef een plaatsnaam of geldige coördinaten, bijvoorbeeld 52.38, 4.64.", "Enter a place name or valid coordinates, for example 52.38, 4.64.")
          : map.query
            ? t("Open de kaart om in je offline kaartgegevens te zoeken.", "Open the map to search your offline map data.")
            : map.lat !== undefined
              ? t("Open de kaart bij ", "Open the map at ") + map.lat + ", " + map.lon + "."
              : t("Bekijk je geïnstalleerde kaarten.", "View your installed maps.");
        finishTurn({q, a, extra: "", refs: [], mode: "map"});
        return;
      }
      const stock = local && supplyIntent(q);
      if (stock) {
        const finish = (a: string) => finishTurn({q, a, extra: "", refs: [], mode: "auto"});
        if (!cfg?.SupplyTools) {
          finish(t("Schakel Voorraadplanner in de chat in via Instellingen → Lokale AI.", "Enable Supply planner in chat in Settings → Local AI."));
          return;
        }
        if (hasSupplyDraft()) {
          finish(t("Sla eerst je wijzigingen op in Hulpmiddelen → Voorraadplanner of maak ze ongedaan.", "Save or discard your edits in Tools → Supply planner first."));
          return;
        }
        try {
          const {Report} = await call<{Report: SupplyReport}>(session, "supply-tools", {Action:"report"}, signal);
          signal.throwIfAborted();
          const {text, change} = describeSupply(stock, Report, t, formatLocale(lang === "nl"));
          if (!change) { finish(text); return; }
          const {Review} = await call<{Review: unknown}>(session, "supply-tools", {Action:"prepare", Question:q, ...change}, signal);
          signal.throwIfAborted();
          if (!Review || hasSupplyDraft()) throw Error();
          const Approved = window.confirm(t("Deze wijziging opslaan in je voorraadplanner?", "Save this change to your supply planner?") + "\n\n" + text);
          const {Applied} = await call<{Applied:boolean}>(session, "supply-tools", {Action:"resolve", Review, Approved}, signal);
          signal.throwIfAborted();
          if (Applied !== Approved) throw Error();
          finish(Applied ? t("Voorraad bijgewerkt. ", "Stock updated. ") + text : t("Wijziging geannuleerd.", "Change cancelled."));
        } catch {
          signal.throwIfAborted();
          finish(t("Ik kon de voorraad niet controleren. Open Hulpmiddelen → Voorraadplanner om de actuele stand te bekijken.", "I couldn't verify your supplies. Check Tools → Supply planner for the current quantities."));
        }
        return;
      }
      const command = !doc && !photo && !scope ? readerIntent(q) : undefined;
      let readerPassages: Source[] | undefined;
      if (command) {
        const finishReader = (a: string, refs: Source[] = []) =>
          finishTurn({ q, a, extra: "", refs, mode: "library" });
        if (cfg?.DisableReaderTools) {
          finishReader(t("Bibliotheekopdrachten staan uit in Instellingen → Lokale AI.", "Library commands are disabled in Settings → Local AI."));
          return;
        }
        const permitted = (hit: ReaderHit) => choices.some(b => b.ID === hit.ID);
        const fetchHits = async (Kind: ReaderKind, Query: string, target?: ReaderHit) => {
          const data = await call<{Hits?: ReaderHit[]}>(session, "reader-tools",
            { Kind, Query, Language: lang, ID: target?.ID, Path: target?.Path }, signal);
          signal.throwIfAborted();
          return uniqueReaderHits((data.Hits || []).filter(h => permitted(h) && (!target || h.ID === target.ID)));
        };
        const unavailable = t("Deze bron is niet beschikbaar. Zoek opnieuw in je bibliotheek.", "This source is unavailable. Search your library again.");
        const chooseSource = (hits: Source[]) => finishReader(
          hits.length
            ? t("Kies een bron met het nummer hieronder, bijvoorbeeld ‘Open bron 1’ of ‘Vat bron 1 samen’.", "Choose a source by number below, for example ‘Open source 1’ or ‘Summarize source 1’.")
            : t("Ik vond geen passende bron in je bibliotheek.", "I found no matching source in your library."), hits);
        try {
          let selected: ReaderHit | undefined;
          if (command.kind === "read") {
            const previous = prev?.refs || [];
            if (command.number !== undefined) selected = previous[command.number - 1];
            else if (previous.length === 1) selected = previous[0];
            else if (previous.length > 1) {
              chooseSource(previous.filter(permitted));
              return;
            }
            if (!selected || !permitted(selected)) {
              finishReader(t("Ik kan die bron niet vinden in het vorige antwoord. Zoek eerst in de bibliotheek.", "I cannot find that source in the previous answer. Search the library first."));
              return;
            }
          } else {
            report(t("Bibliotheek doorzoeken…", "Searching library…"));
            const hits = await fetchHits(command.kind, command.query);
            selected = exactReaderHit(hits, command.query);
            if (command.action === "list" || !selected) {
              chooseSource(hits);
              return;
            }
          }
          if (command.action === "open") {
            signal.throwIfAborted();
            open(selected.ID, selected.Path || undefined);
            finishReader(t("Ik heb de bron in de lezer opgevraagd. Je kunt hem ook hieronder openen.", "I requested the source in the reader. You can also open it below."), [selected]);
            return;
          }
          report(t("Brontekst lezen…", "Reading source text…"));
          readerPassages = (await fetchHits("read", command.topic || "", selected))
            .filter(h => h.Text?.trim()).map(h => ({...h, ranked:true}));
          if (!readerPassages.length) {
            finishReader(t("Ik vond geen leesbare passage. Open de bron hieronder.", "I found no readable passage. Open the source below."), [selected]);
            return;
          }
        } catch {
          signal.throwIfAborted();
          finishReader(unavailable);
          return;
        }
      }
      const localQuestion = !doc && !photo && !scope && (mode === "auto" || mode === "chat");
      const readFacts = async (kind: string) => {
        let answer = "";
        if (cfg?.DisableSystemFacts) {
          answer = t("Lokale systeemgegevens staan uit in Instellingen → Lokale AI.", "Local system information is disabled in Settings → Local AI.");
        } else {
          try {
            answer = await call<string>(session, "system-facts", {
              Kind: kind, Language: lang, Question: kind === "auto" ? q : undefined,
            }, signal);
          } catch {
            signal.throwIfAborted();
          }
          if (!answer) answer = t("Ik kon deze gegevens niet lokaal vaststellen.", "I could not verify this information locally.");
        }
        signal.throwIfAborted();
        finishTurn({ q, a: answer, extra: "", refs: [], mode: "auto" });
      };
      // Only whole, unambiguous questions bypass inference and index pausing.
      const directFact = localQuestion && systemIntent(q);
      if (directFact) { await readFacts(directFact); return; }
      // Preserve the user's constraints before spending context on earlier AI prose.
      const subject = terms(q).filter(
        (k) => !["maak", "make", "doe"].includes(k),
      );
      const newTopic =
        !doc &&
        !photo &&
        subject.length > 0 &&
        /^(hoe (?:maak|begin) ik|how (?:do i|to) (?:make|tie)|wat is (?:een|de)|what is a)\b/i.test(
          q,
        ) &&
        !subject.some((k) => prev?.q.toLowerCase().includes(k));
      const recent = newTopic || readerPassages ? [] : turns.slice(-3).filter(turn => turn.mode !== "mcp" && turn.mode !== "packages" && turn.mode !== "package-status" && turn.mode !== "map" && !supplyIntent(turn.q));
      const instructions = recent
        .map((turn) => Array.from(turn.q).slice(-450).join(""))
        .join("\n");
      const recheck =
        /\b(toch|klopt dat|weet je (?:dat )?zeker|are you sure|isn.t|really)\b/i.test(
          q,
        ) && terms(q).length > 0;
      const priorAnswers = (recheck ? [] : recent)
        .filter((turn) => !turn.stopped)
        .map((turn) => turn.a.replace(/\[\d+\]/g, "").slice(0, 300))
        .join("\n");
      const history =
        (priorAnswers
          ? "Earlier AI replies (may be wrong):\n" + priorAnswers + "\n"
          : "") +
        (instructions
          ? "Earlier user requests, in order:\n" + instructions
          : "");
      const context = Array.from(history).slice(-1800);
      while (new TextEncoder().encode(context.join("")).length > 3200)
        context.splice(0, 50);
      const policyDocument = doc ? excerpts(doc.text, q) : undefined;
      let medicalQuestion = true;
      try {
        const policy = await call<{ Medical: boolean }>(
          session, "answer-policy",
          { Question: q, Previous: context.join(""), Document: policyDocument }, signal,
        );
        medicalQuestion = policy.Medical !== false;
      } catch {
        signal.throwIfAborted();
      }
      signal.throwIfAborted();
      const math =
        !medicalQuestion &&
        !photo &&
        mode !== "library" &&
        (doc
          ? splitBill(
              doc.text,
              [
                ...turns
                  .slice(doc.from)
                  .filter((turn) => turn.filename === doc.name)
                  .slice(-3)
                  .map((turn) => turn.q),
                q,
              ],
              lang === "nl",
            )
          : calculate(q, lang === "nl"));
      if (math) {
        finishTurn({
          q,
          a: math,
          extra: "",
          mode: doc ? "document" : "chat",
          filename: doc?.name,
          refs: [],
        });
        return;
      }
      if (
        !medicalQuestion &&
        !photo &&
        !doc &&
        mode !== "library" &&
        !scope && cfg?.Calculator !== "off" &&
        /^(?:bereken|reken uit|hoeveel (?:is|kost|kosten|betaal)|wat kost|calculate|how much|what is)\b/i.test(
          q,
        ) &&
        (q.match(/\d+(?:[.,]\d+)*/g) || []).length >= 2 &&
        q.length <= 512
      ) {
        report("preparing-answer");
        let authorized = false, ask = cfg?.Calculator === "ask";
        const expression = await streamAnswer(
          session,
          { Question: q, Mode: "arithmetic", Language: lang, Sources: [] },
          signal,
          () => {},
          msg => {
            authorized = msg.tool === "calculate" && (!msg.permission || msg.permission === "ask");
            ask ||= msg.permission === "ask";
          },
        );
        signal.throwIfAborted();
        if (authorized && ask && !window.confirm(t("Deze berekening eenmalig lokaal uitvoeren?", "Run this calculation locally once?") + "\n\n" + expression)) {
          finishTurn({ q, a: t("Berekening geannuleerd.", "Calculation cancelled."), extra: "", mode: "chat", refs: [] });
          return;
        }
        const result = authorized && checkedExpression(q, expression, lang === "nl");
        if (result) {
          finishTurn({ q, a: result, extra: "", mode: "chat", refs: [] });
          return;
        }
      }
      if (localQuestion && !medicalQuestion && q.length <= 240 &&
          /^(?:kun je|kan je|controleer|toon|geef|check|show|can you|could you)\b/i.test(q) &&
          /\b(?:carryon(?:drive)?|deze (?:computer|mac|pc)|this (?:computer|mac|pc))\b/i.test(q) &&
          /\b(?:opslagruimte|vrije ruimte|schijfruimte|werkgeheugen|ram|besturingssysteem|processorarchitectuur|disk space|free space|storage|operating system|cpu architecture)\b/i.test(q)) {
        await readFacts("auto");
        return;
      }
      const help =
        !medicalQuestion && !photo && !doc &&
        (creationPrompt(q)
          ? t("Ik kan foto’s analyseren, maar geen afbeeldingen maken.",
              "I can analyze photos but cannot generate images.")
          : mode === "auto" && capability(q, vision, t));
      if (help) {
        finishTurn({ q, a: help, extra: "", refs: [], mode: "auto" });
        return;
      }
      let indexedSources = false;
      let refs: Source[] = readerPassages || [],
        a = "",
        extra = "";
      const get = (kind: string, sources: Source[]) =>
        streamAnswer(
          session,
          {
            Mode: kind,
            Document: policyDocument,
            Image: photo ? photo.split(",")[1] : undefined,
            Language: lang,
            Question: readerPassages
              ? command?.topic
                ? t("Wat zeggen de aangeleverde passages over ", "What do the supplied excerpts say about ") + command.topic + "?"
                : t("Vat de inhoud van de aangeleverde passages in het Nederlands samen. Benoem het onderwerp en de belangrijkste feiten uit de tekst. Verwijs met [1] naar de eerste passage.", "Summarize the supplied excerpts in English. Identify the subject and key facts from the text. Cite the first excerpt with [1].")
              : q,
            Previous: context.join(""),
            Sources: sources.map((r) => ({
              ID: r.ID,
              Text: r.ranked ? sourceBytes(r.Title + "\n" + r.Text, 2400) : (r.Title + "\n" + r.Text).slice(0, 790),
            })),
          },
          signal,
          (text) => {
            if (
              signal.aborted ||
              (kind === "library" && "UNKNOWN".startsWith(text.trim()))
            )
              return;

            partial = {
              q,
              mode: readerPassages ? "library" : photo ? "photo" : doc ? "document" : mode,
              filename: doc?.name,
              picture: turns.some((turn) => turn.picture === photo)
                ? undefined
                : photo,
              refs,
              a: text,
              extra: "",
            };
            if(!stream)stream={session,ctrl:c,draft:partial};
            if(stream.ctrl===c){stream.draft=partial;stream.update?.(partial,false,"");}
            preview(partial);
          },
        );
      if (readerPassages) {
        report("preparing-answer");
        const answer = await get("library", readerPassages);
        signal.throwIfAborted();
        const body = answer.replace(/\bUNKNOWN\b/gi, () => unknown);
        const label = command?.topic ? "" : t("**Samenvatting van de gevonden passages**", "**Summary of retrieved excerpts**");
        const start = medicalAnswer(body) ? body.indexOf("\n\n") + 2 : 0;
        const displayed = label && body && body !== unknown
          ? body.slice(0, start) + label + "\n\n" + body.slice(start)
          : body || unknown;
        finishTurn({ q, a: displayed, extra: "", refs: readerPassages, mode: "library" });
        return;
      }
      if (photo || doc) {
        const kind = doc ? "document" : "photo";
        report("preparing-answer");
        const answer = await get(kind, []);
        signal.throwIfAborted();
        finishTurn({
          q,
          a: answer,
          extra: "",
          picture: turns.some((turn) => turn.picture === photo)
            ? undefined
            : photo,
          refs: [],
          mode: kind,
          filename: doc?.name,
        });
        return;
      }
      const imageRequest =
        !medicalQuestion &&
        mode !== "chat" &&
        q.match(
          /^(?:(?:kun|kan) (?:je|jij) |can you )?(?:toon|zoek|laat|show|find|give)(?: me| mij)? (?:een |de |an? |the )?(?:foto[s’']*|afbeelding(?:en)?|plaatjes?|illustraties?|pictures?|images?|photos?) (?:zien )?(?:van|of) (.+)/i,
        );
      const topic =
        imageRequest && imageRequest[1].replace(/\s+zien[?.!]*$/i, "").trim();
      let sourceMode = mode;
      const explicitSources = mode === "library" || !!scope || !!pinned || !!topic || sourceRequest(q);
      const continuedSources = !newTopic && recent.some(turn=>turn.refs.length > 0);
      const safeContactProbe = !doc && !photo && !explicitSources && !continuedSources && contactProbe(q);
      const search = mode !== "chat" && !safeContactProbe;
      // Explicit searches retain complete coverage. Implicit safety retrieval has
      // a fixed collection budget, with conversational sources reserved first.
      const sourceBooks = explicitSources
        ? choices.filter((book) => !scope || book.ID === scope)
        : automaticSourceBudget(choices, q, recent.flatMap(turn=>turn.refs.map(ref=>ref.ID)));
      const sourceIDs = sourceBooks.map(book=>book.ID);
      const readSources = async (signal: AbortSignal) => {
      if (search && pinned && pinned.ID === scope && !topic) {
        report(t("Brontekst lezen…", "Reading source text…"));
        const b = choices.find((b) => b.ID === scope);
        if (!b) throw Error();
        const body = b.Format
          ? (await index.lookup(b, session, signal)).text[
              Number(pinned.Path) - 1
            ]
          : await call<string>(
              session,
              "wiki/text",
              { ID: scope, Path: pinned.Path },
              signal,
            );
        const passage = body ? excerpts(body, q, 1).slice(0, 670) : pinned.Text;
        if (passage) refs = [{ ...pinned, Text: passage }];
      } else if (search && sourceBooks.length) {
        const result = await indexFirstSources<Source, Awaited<ReturnType<typeof retrieve>>>(
          async () => {
            if (topic) return { refs: [], partial: true };
            report(t("AI-index doorzoeken…", "Searching AI index…"));
            // Index service checks installed sources and privacy independently of the live reader.
            const found = await queryAIIndex(session, q, sourceBytes(recent.map(turn => turn.q).join("\n"), 3000), lang, sourceIDs, signal);
            const seen = new Set<string>();
            const refs: Source[] = (found.Hits || []).filter(hit => {
              const key = hit.ID + "\n" + hit.Path;
              if (!hit.Text?.trim() || seen.has(key) || (!cfg?.Personal && hit.ID.startsWith("loose:")) || (scope && hit.ID !== scope)) return false;
              seen.add(key); return true;
            }).slice(0, 6).map(hit => ({ ID: hit.ID, Path: hit.Path, Title: hit.Title, Text: hit.Text, score: hit.Score, ranked: true }));
            return { refs, partial: found.Partial };
          },
          () => retrieve(
            sourceBooks,
            index, session, signal, topic || q, newTopic ? undefined : prev,
            t, report, mode === "auto", false, temporary, lang, false, false,
            sourceBytes(recent.map((turn) => turn.q).join("\n"), 3000), !!scope,
          ), signal,
        );
        refs = result.refs;
        indexedSources = result.indexed;
        if (result.native) reportCoverage(result.native);
      }
      if (!topic && mode === "auto" && refs.length && !indexedSources) {
        report(t("Relevantie van bronpassages controleren…", "Checking source passage relevance…"));
        const candidates = refs.slice(0, 6);
        try {
          const relevant = await call<{ Indices: number[] }>(session, "passage-relevance", {
            Question: q,
            Previous: sourceBytes(recent.map((turn) => turn.q).join("\n"), 3000),
            Scope: "passage",
            Sources: candidates.map((ref) => ({
              ID: ref.ID,
              Text: ref.ranked ? sourceBytes(ref.Title + "\n" + ref.Text, 2400) : (ref.Title + "\n" + ref.Text).slice(0, 790),
            })),
          }, signal);
          const selected = new Set(Array.isArray(relevant.Indices)
            ? relevant.Indices.filter((i) => Number.isInteger(i) && i >= 0 && i < candidates.length) : []);
          refs = candidates.filter((_, i) => selected.has(i));
        } catch {
          signal.throwIfAborted();
          refs = [];
        }
      }
      };
      if (search) {
        const bounded = mode === "auto" && !explicitSources && !medicalQuestion;
        if (!bounded) await readSources(signal);
        else {
          const phase = new AbortController();
          const cancel = () => phase.abort(signal.reason);
          signal.addEventListener("abort", cancel, {once:true});
          const timeout = new DOMException("Source search budget exhausted", "TimeoutError");
          const timer = window.setTimeout(() => phase.abort(timeout), 20000);
          try {
            signal.throwIfAborted();
            await readSources(phase.signal);
            phase.signal.throwIfAborted();
          } catch (error) {
            signal.throwIfAborted();
            if (phase.signal.reason !== timeout) throw error;
            // Discard incomplete context. Confirm helper shutdown before starting
            // another inference; a failed shutdown remains an explicit error.
            refs = [];
            indexedSources = false;
            const stopped = await call<boolean>(session, "ai-cancel", undefined,
              AbortSignal.any([signal, AbortSignal.timeout(7000)]));
            signal.throwIfAborted();
            if (stopped !== true) throw Error("failed");
            sourceMode = "chat";
          } finally {
            window.clearTimeout(timer);
            signal.removeEventListener("abort", cancel);
          }
        }
      }
      if (topic) {
        const media = refs
          .filter((r) =>
            books.some(
              (b) => b.ID === r.ID && (!b.Format || b.Format === "PDF"),
            ),
          )
          .slice(0, 2);
        finishTurn({
          q,
          a: media.length
            ? t(
                "Deze bronnen sluiten aan bij je vraag.",
                "Related sources from your library.",
              )
            : t(
                "Ik vond geen passende bron met beeldmateriaal.",
                "No matching source with images found.",
              ),
          mode: "pictures",
          refs: media,
          extra: "",
        });
        return;
      }
      report("preparing-answer");
      const exact=!medicalQuestion && refs.length===1 && refs[0].entry && !pinned && !doc && !photo
        ? classification(q,refs[0].entry,lang==="nl") : "";
      if(exact) {
        a=exact;
      } else if (mode === "auto") {
        a = await get("auto", refs);
      } else if (mode === "chat") {
        a = await get("chat", []);
      } else {
        a = refs.length ? await get("library", refs) : "UNKNOWN";
        if (/UNKNOWN/i.test(a)) {
          const warningEnd = a.indexOf("\n\n");
          a = (medicalAnswer(a) && warningEnd >= 0 ? a.slice(0, warningEnd + 2) : "") + unknown;
          refs = [];
        }
      }
      signal.throwIfAborted();
      if (!answerContent(a).text.trim()) throw Error("failed");
      finishTurn({ q, a, extra, mode: sourceMode, refs: refs.map(({entry,overview,...ref})=>ref) });
      requestAnimationFrame(() => {
        field.current?.focus({ preventScroll: true });
      });
    } catch (e) {
      if (!signal.aborted) {
        if (partial && answerContent(partial.a).text.trim()) {
          if (e instanceof Error && e.message === "repeat") {
            finishTurn({
              ...partial,
              a: (medicalAnswer(partial.a) && partial.a.includes("\n\n")
                ? partial.a.slice(0, partial.a.indexOf("\n\n") + 2) : "") + t(
                "Ik heb de herhalende instructies afgebroken. Ik kan deze stappen niet betrouwbaar onderbouwen.",
                "I stopped repetitive instructions. I cannot verify these steps.",
              ),
              refs: [],
              stopped: true,
            });
            return;
          }
          finishTurn({ ...partial, stopped: true });
          fail(
            t(
              "De verbinding met het model is onderbroken. Het gedeeltelijke antwoord blijft staan.",
              "The model connection was interrupted. The partial answer has been kept.",
            ),
          );
          return;
        }
        setInput(q);
        if (photo) {
          fail(
            t(
              "Qwen kon de foto niet analyseren. Controleer het model en het beschikbare geheugen.",
              "Qwen could not analyze the photo. Check the model and available memory.",
            ),
          );
          return;
        } else if (e instanceof Error && e.message === "memory") {
          fallback();
          return;
        }
        fail(
          e instanceof Error && e.message === "memory"
            ? t(
                "Te weinig geheugen. Kies een kleiner model.",
                "Insufficient memory. Choose a smaller model.",
              )
            : t(
                "AI kon niet antwoorden. Probeer gewoon zoeken of controleer het model bij Instellingen.",
                "AI could not respond. Try regular search or check your model in Settings.",
              ),
        );
      }
    } finally {
      if(stream?.ctrl===c)stream=undefined;
      if (controller.current === c && stopping.current !== c) {
        preview(undefined);
        report("");
        ask("");
        controller.current = null;
      }
    }
  }
  const selection = (
    <select
      aria-label={t("Zoekbereik", "Scope")}
      value={scope}
      disabled={!!progress}
      onChange={(e) => {
        reset();
        filter(e.currentTarget.value);
      }}
    >
      <option value="">{t("Hele bibliotheek", "Entire library")}</option>
      {choices.map((b) => (
        <option value={b.ID}>{b.Title}</option>
      ))}
    </select>
  );
  if (!available) return <>{modelControl}{children()}</>;
  if (plain)
    return (
      <>
        <div class="ai-tools">
          {available ? (
            <>
              <button onClick={() => showPlain(false)}>
                {t("Terug naar AI", "Back to AI")}
              </button>
              {selection}
            </>
          ) : (
            <p>
              {t(
                "Lokale AI is niet beschikbaar. Controleer het model in Instellingen. Zoeken zonder AI werkt nog.",
                "Local AI is unavailable. Check your model in Settings. Search without AI is available.",
              )}
            </p>
          )}
        </div>
        {children(
          available
            ? (book, hit) => {
                reset();
                filter(book.ID);
                choose("auto");
                setInput("");
                list(false);
                showPlain(false);
                const source = {
                  ID: book.ID,
                  Path: hit.Path,
                  Title: book.Title + " · " + hit.Title,
                  Text: hit.Snippet,
                  score: 1,
                };
                readSource(source);
                pin(source);
                requestAnimationFrame(() => field.current?.focus());
              }
            : undefined,
          choices,
        )}
      </>
    );
  return (
    <section
      class={
        "local-ai" +
        (turns.length || pending || reading ? " chatting" : "") +
        (reading ? " with-source" : "")
      }
    >
      {reading && (
        <aside
          class="ai-reading"
          aria-label={t("Bronfragment", "Source excerpt")}
        >
          <button
            type="button"
            onClick={() => {
              readSource(undefined);
              pin(undefined);
            }}
          >
            {t("Bron sluiten", "Close source")}
          </button>
          <h3>{reading.Title}</h3>
          <p>{reading.Text}</p>
          {choices
            .filter((b) => b.ID === reading.ID)
            .map((book) => (
              <LibraryLink book={book} locale={lang}>
                {t("Naar bibliotheek", "Go to library")}
              </LibraryLink>
            ))}
          <button type="button" onClick={() => open(reading.ID, reading.Path)}>
            {t("Origineel openen", "Open original")}
          </button>
        </aside>
      )}
      {modelControl}
      <small>{t("AI kan fouten maken of onvolledig zijn. Controleer zelf de oorspronkelijke bronnen.", "AI can make mistakes or omit information. Check the original sources yourself.")}</small>
      <div
        class="ai-transcript"
        ref={transcript}
        tabIndex={0}
        onWheel={(e) => { if (e.deltaY) scrollIntent(Math.sign(e.deltaY)); }}
        onTouchStart={(e) => { touchY.current = e.touches[0]?.clientY; }}
        onTouchMove={(e) => {
          const y = e.touches[0]?.clientY;
          if (y !== undefined && touchY.current !== undefined && y !== touchY.current) scrollIntent(Math.sign(touchY.current - y));
          touchY.current = y;
        }}
        onPointerDown={() => { followBottom.current = false; scrollDirection.current = 0; }}
        onKeyDown={(e) => {
          if (["ArrowUp", "PageUp", "Home"].includes(e.key) || (e.key === " " && e.shiftKey)) scrollIntent(-1);
          else if (["ArrowDown", "PageDown", "End", " "].includes(e.key)) scrollIntent(1);
        }}
        onScroll={(e) => {
          const el = e.currentTarget;
          if (el.scrollTop < lastScrollTop.current - 0.5) followBottom.current = false;
          else if (el.scrollTop > lastScrollTop.current + 0.5 && el.scrollHeight - el.scrollTop - el.clientHeight < 4) followBottom.current = true;
          lastScrollTop.current = el.scrollTop;
          if(liveChat?.session===session){liveChat.top=el.scrollTop;liveChat.follow=followBottom.current;}
        }}
      >
        <div class="ai-tools">
          <button onClick={fallback}>
            {t("Zoeken zonder AI", "Search without AI")}
          </button>
          <button
            type="button"
            disabled={!!progress}
            aria-expanded={listVisible}
            onClick={() => list(!listVisible)}
          >
            {t("Gesprekken", "Chats")}
          </button>
          <button
            type="button"
            disabled={!!progress || !cfg.Writable}
            aria-pressed={temporary || !cfg.Writable}
            onClick={() => {
              reset();
              setTemporary(!temporary);
              list(false);
              setInput("");
              filter("");
              choose("auto");
            }}
          >
            <svg
              width="18"
              height="18"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-dasharray="3 2"
              stroke-width="2"
              aria-hidden="true"
            >
              <path d="M5 18a9 9 0 1 1 4 2l-6 2z" />
            </svg>{" "}
            {t("Tijdelijk", "Temporary")}
          </button>
          {(turns.length > 0 || pending) && (
            <button
              onClick={() => {
                reset();
                setInput("");
              }}
            >
              {t("Nieuw gesprek", "New chat")}
            </button>
          )}
        </div>
        {saveError && <small role="alert">{saveError}</small>}
        {(temporary || !cfg.Writable) && (
          <small>
            {t(
              "Dit gesprek wordt niet opgeslagen.",
              "This chat will not be saved.",
            )}
          </small>
        )}
        {listVisible && (
          <section class="ai-history">
            <input
              type="search"
              value={query}
              placeholder={t("Zoek in titels", "Search titles")}
              onInput={(e) => find(e.currentTarget.value)}
            />
            {turns.length > 0 && (
              <button onClick={exportChat}>
                {t("Gesprek exporteren", "Export chat")}
              </button>
            )}
            {!chats.length && (
              <p>
                {t("Nog geen opgeslagen gesprekken.", "No saved chats yet.")}
              </p>
            )}
            {chats
              .filter((c) =>
                c.Title.toLowerCase().includes(query.toLowerCase()),
              )
              .map((c) => (
                <div key={c.ID}>
                  <button
                    disabled={!!progress}
                    class="library-link"
                    onClick={() => historyAction("open", c.ID)}
                  >
                    {c.Title}
                  </button>
                  <small>{new Date(c.Updated).toLocaleDateString(intlLocales(lang))}</small>
                  <button
                    disabled={!cfg.Writable || !!progress}
                    onClick={() => {
                      const title = prompt(
                        t("Titel", "Title"),
                        c.Title,
                      )?.trim();
                      if (title) historyAction("rename", c.ID, title);
                    }}
                  >
                    {t("Hernoemen", "Rename")}
                  </button>
                  <button
                    disabled={!cfg.Writable || !!progress}
                    onClick={() => {
                      if (
                        confirm(
                          t("Gesprek verwijderen? ", "Delete chat? ") + c.Title,
                        )
                      )
                        historyAction("delete", c.ID);
                    }}
                  >
                    {t("Verwijderen", "Delete")}
                  </button>
                </div>
              ))}
            <small>
              {t(
                "Gesprekken staan onversleuteld op deze schijf. Bijlagen zelf worden niet bewaard.",
                "Chats are stored unencrypted on this drive. Attachments are not saved.",
              )}
            </small>
          </section>
        )}
        <h1>
          {turns.length || pending
            ? t("Lokale AI", "Local AI")
            : t("Wat wil je weten?", "What would you like to know?")}
        </h1>

        {!photo && !doc && (
          <div class="ai-tools">
            <select
              aria-label={t("Antwoordmodus", "Answer mode")}
              value={mode}
              disabled={!!progress}
              onChange={(e) => {
                reset();
                choose(e.currentTarget.value);
              }}
            >
              <option value="auto">{t("Automatisch", "Automatic")}</option>
              <option value="library">
                {t("Alleen bibliotheek", "Library only")}
              </option>
              <option value="chat">
                {t("Chat zonder bronnen", "Chat without sources")}
              </option>
            </select>
            {mode !== "chat" && selection}
          </div>
        )}
        {!photo &&
          !doc &&
          (mode === "library" || mode === "auto") &&
          choices.some((b) => b.ID === scope && b.Format) && (
            <div class="ai-tools">
              <span>{t("Eerste vijf fragmenten", "First five excerpts")}</span>
              <button
                disabled={!!progress}
                onClick={() => {
                  setInput(
                    t(
                      "Vat deze fragmenten samen.",
                      "Summarize these excerpts.",
                    ),
                  );
                  field.current?.focus();
                }}
              >
                {t("Samenvatten", "Summarize")}
              </button>
              <button
                disabled={!!progress}
                onClick={() => {
                  setInput(
                    t(
                      "Vertaal deze fragmenten naar het Nederlands.",
                      "Translate these excerpts into English.",
                    ),
                  );
                  field.current?.focus();
                }}
              >
                {t("Vertalen", "Translate")}
              </button>
            </div>
          )}
        {(draft ? [...turns, draft] : turns).map((turn, i) => {
          const pkg = turn.mode === "packages" && !cfg?.DisableReaderTools ? packageIntent(turn.q) : undefined;
          const matches = pkg ? packageMatches(pkg,[...radioPacks,...localPackages()]) : [];
          const map = turn.mode === "map" ? mapIntent(turn.q) : undefined;
          const cited: Source[] = [];
          const sourceNumber = (r: Source) => 1 + turn.refs.findIndex(x => x.ID === r.ID && x.Path === r.Path);
          const generated = answerContent(turn.a);
          const linksOnly = turn.mode === "medical-document-links";
          const medical = linksOnly || turn.mode === "medical-documents" || medicalAnswer(turn.a);
          const answer = linksOnly ? (
            <div class="ai-answer medical-document-links">
              <p>{turn.a}</p>
              {turn.refs.map((ref, n) => (
                <section key={ref.ID + ref.Path} class="medical-document-link">
                  <button class="library-link" onClick={() => open(ref.ID, ref.Path)} aria-label={t("Open bron ", "Open source ") + (n + 1) + " · " + ref.Title}>
                    {sourceLinkLabel(ref.Title, t)}
                  </button>
                </section>
              ))}
            </div>
          ) : turn.mode === "medical-documents" ? (
            <div class="ai-answer medical-document-passages">
              <p>{turn.a}</p>
              {turn.refs.map((ref, n) => (
                <section key={ref.ID + ref.Path} class="medical-document-passage">
                  <button class="library-link" onClick={() => open(ref.ID, ref.Path)} aria-label={t("Open bron ", "Open source ") + (n + 1) + " · " + ref.Title}>
                    {sourceLinkLabel(ref.Title, t)}
                  </button>
                  <blockquote style={{ whiteSpace: "pre-wrap" }}>{ref.Text}</blockquote>
                </section>
              ))}
            </div>
          ) : Answer({
            text: generated.text,
            cite: (id) => {
                    const r = turn.refs[id - 1];
                    if (!r) return null;
                    if (!cited.includes(r)) cited.push(r);
                    const n = sourceNumber(r);
                    return (
                      <button
                        class="library-link"
                        disabled={!choices.some((b) => b.ID === r.ID)}
                        onClick={() => open(r.ID, r.Path)}
                        aria-label={
                          t("Open bron ", "Open source ") + n + " · " + r.Title
                        }
                        title={r.Title}
                      >
                        [{n}]
                      </button>
                    );
                  },
          });
          const { shown, illustrated, consulted } = sourcePresentation(turn.mode, turn.refs, linksOnly, cited, turn.a);
          return (
            <article key={i} aria-busy={i === turns.length}>
              <p class="ai-question">{turn.q}</p>
              {turn.mode !== "auto" && (
                <span class="ai-origin">
                  {turn.mode === "mcp" ? "MCP" : turn.mode === "packages" || turn.mode === "package-status" ? "Software · LoRa" : turn.mode === "map" ? t("Offline kaarten", "Offline maps") : linksOnly
                    ? t("Documentverwijzingen · geen medisch advies", "Document links · no medical advice")
                    : turn.mode === "medical-documents"
                    ? t("Alleen documentpassages · geen medisch advies", "Document passages only · no medical advice")
                    : turn.mode === "document"
                    ? turn.filename
                    : turn.mode === "photo"
                      ? t("Qwen · fotoanalyse", "Qwen · image analysis")
                      : turn.mode === "chat"
                        ? t(
                            "Lokale AI · zonder bronnen",
                            "Local AI · no sources",
                          )
                        : t("Uit je bibliotheek", "From your library")}
                </span>
              )}
              {!medical && turn.picture && (
                <div class="visual-output">
                  <img src={turn.picture} alt={turn.q} />
                </div>
              )}
              {answer}
              {matches.length > 0 && <div class="ai-packages">
                {matches.map(b => <button key={b.ID} class="library-link" type="button" data-package-id={b.ID}
                  onClick={() => visitLibrary(b)}>
                  {[b.Title,b.Platform,b.Date].filter(Boolean).join(" · ")}
                </button>)}
              </div>}
              {map && (
                <button class="library-link" type="button"
                  data-map-target={map.query ? "query" : map.lat !== undefined ? "coordinate" : "open"}
                  onClick={() => window.dispatchEvent(new CustomEvent("carryon:map", {detail: map}))}>
                  {map.water ? t("Waterkaart openen", "Open nautical chart") : t("Kaart openen", "Open map")}
                  {map.query ? " · " + map.query : ""}
                </button>
              )}
              {!linksOnly && turn.mode !== "medical-documents" && shown.length > 0 && (
                <section class="ai-sources" aria-label={t("Bronnen", "Sources")}>
                  <strong>{cited.length ? t("Bronnen", "Sources") : t("Geraadpleegde bronnen", "Consulted sources")}</strong>
                  {shown.filter(r => (cited.length === 0 || cited.includes(r)) &&
                    shown.find(x => x.ID === r.ID && x.Path === r.Path && (!cited.length || cited.includes(x))) === r
                  ).map(r => (
                    <div class="ai-ref" key={sourceNumber(r)}>
                      <button class="library-link" onClick={() => open(r.ID, r.Path)}>
                        [{sourceNumber(r)}] {sourceLinkLabel(r.Title, t)}
                      </button>
                    </div>
                  ))}
                  {(consulted || generated.hadBibliography) && <small>{t("De bronnen onderbouwen niet automatisch elke uitspraak.", "Sources do not necessarily support every statement.")}</small>}
                </section>
              )}
              {generated.hadBibliography && !turn.refs.length && <small>{t("Geen documentbronnen beschikbaar om dit antwoord te controleren.", "No document sources are available to verify this answer.")}</small>}
              {turn.stopped && (
                <small class="ai-stopped">
                  {t("Antwoord gestopt", "Response stopped")}
                </small>
              )}
              {i < turns.length && !medical && turn.mode === "pictures" &&
                illustrated.map((r) => {
                  const b = choices.find((b) => b.ID === r.ID);
                  return (
                    b &&
                    (!b.Format || b.Format === "PDF") && (
                      <SourceImages
                        key={r.ID + r.Path}
                        session={session}
                        auto={turn.mode === "pictures"}
                        source={r}
                        pdf={b.Format === "PDF"}
                        t={t}
                        open={() => open(r.ID, r.Path)}
                      />
                    )
                  );
                })}
              {!medical && turn.extra && (
                <>
                  <span class="ai-origin">
                    {t(
                      "Modelkennis · zonder bronnen",
                      "Model knowledge · no sources",
                    )}
                  </span>
                  <Answer text={turn.extra} />
                </>
              )}
              {turn.mode === "mcp" && <MCPNotice t={t}/>}
            </article>
          );
        })}
        {pending && !draft && <p class="ai-question">{pending}</p>}
        {mcpConsent && <section class="mcp-consent" aria-label={t("MCP bevestigen","Confirm MCP")}>
          <p>{mcpConsent.connect ? t("Wil je de MCP-koppeling met ","Would you like to connect to ")+mcpConsent.name+t(" opslaan en inschakelen?"," via MCP?") : t("Wil je dat ik hiervoor de MCP-koppeling met ","Would you like me to use the MCP connection to ")+mcpConsent.name+t(" gebruik?"," for this?")}</p>
          <div><button type="button" class="switch" ref={el=>el?.focus({preventScroll:true})} onClick={()=>mcpConsent.resolve(true)}>{mcpConsent.connect?t("Ja, verbinden","Yes, connect"):t("Ja, gebruik ","Yes, use ")+mcpConsent.name}</button>
          <button type="button" onClick={()=>mcpConsent.resolve(false)}>{t("Annuleren","Cancel")}</button></div>
        </section>}
        {progress && !mcpConsent && (
          <AnswerProgress
            session={session}
            t={t}
            asking={
              progress === "preparing-answer" ||
              progress ===
                t("Zoektermen vertalen…", "Translating search terms…")
            }
            message={
              progress === "preparing-answer"
                ? t("Antwoord voorbereiden…", "Preparing answer…")
                : progress
            }
          />
        )}
        {error && <p role="alert">{error}</p>}
      </div>
      {photoHelp && !vision && (
        <small role="status">
          {t(
            "Fotoanalyse vereist een Qwen-model met beeldondersteuning. Voeg die toe via Losse content → AI.",
            "Photo analysis requires Qwen with vision support. Add it under Individual content → AI.",
          )}
        </small>
      )}
      <form
        class={dragging ? "photo-drop" : ""}
        onDragOver={(e) => {
          if (!e.dataTransfer?.types.includes("Files")) return;
          e.preventDefault();
          e.dataTransfer.dropEffect = progress ? "none" : "copy";
          drag(!progress);
        }}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node | null))
            drag(false);
        }}
        onDrop={(e) => {
          if (!e.dataTransfer?.types.includes("Files")) return;
          e.preventDefault();
          drag(false);
          void addPhoto(e.dataTransfer.files[0]);
        }}
        onPaste={(e) => {
          const file = e.clipboardData?.files[0];
          if (file) {
            e.preventDefault();
            void addPhoto(file);
          }
        }}
        onSubmit={(e) => {
          e.preventDefault();
          void send();
        }}
      >
        {
          <input
            hidden
            ref={picker}
            type="file"
            accept=".pdf,.docx,.txt,.md,.csv,image/png,image/jpeg,image/webp"
            onChange={(e) => {
              const file = e.currentTarget.files?.[0];
              e.currentTarget.value = "";
              void addPhoto(file);
            }}
          />
        }
        {(photo || doc) && (
          <div class="photo-preview">
            {doc ? (
              <span>
                {doc.name}{" "}
                {doc.text.length > 4900
                  ? t("· selectie van fragmenten", "· excerpts")
                  : ""}
              </span>
            ) : (
              <img src={photo} alt={t("Gekozen foto", "Selected photo")} />
            )}
            <button
              type="button"
              disabled={!!progress}
              aria-label={
                doc
                  ? t("Document weghalen", "Remove document")
                  : t("Foto weghalen", "Remove photo")
              }
              onClick={() => {
                setDoc(undefined);
                attach("");
                field.current?.focus();
              }}
            >
              ×
            </button>
          </div>
        )}
        <button
          type="button"
          class="attach-photo"
          aria-label={
            photo
              ? t("Foto vervangen", "Replace photo")
              : t("Bijlage toevoegen", "Add attachment")
          }
          title={t(
            "Foto of document kiezen, slepen of plakken (PDF, DOCX, TXT, MD, CSV)",
            "Choose, drop or paste a photo or document (PDF, DOCX, TXT, MD, CSV)",
          )}
          disabled={!!progress}
          onClick={() => {
            picker.current?.click();
          }}
        >
          <svg
            width="18"
            height="18"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            aria-hidden="true"
          >
            <path
              stroke-linecap="round"
              d="M21 11 12 20a6 6 0 0 1-8.5-8.5L13 2a4 4 0 0 1 5.7 5.7l-9.5 9.5a2 2 0 0 1-2.8-2.8L15 5.8"
            />
          </svg>
        </button>
        {dragging && (
          <span class="drop-hint">
            {t("Laat je bijlage hier los", "Drop your attachment here")}
          </span>
        )}
        <textarea
          ref={field}
          rows={2}
          aria-label={t("Vraag", "Question")}
          value={input}
          disabled={!!progress}
          placeholder={
            doc
              ? t("Stel een vraag over je document…", "Ask about the document…")
              : photo
                ? t("Stel een vraag over je foto…", "Ask about the photo…")
                : prev
                  ? t("Stel een vervolgvraag…", "Ask a follow-up…")
                  : !vision
                    ? t(
                        "Stel je vraag of sleep hier een document…",
                        "Ask a question or drop a document here…",
                      )
                    : t(
                        "Stel je vraag of sleep hier een foto of document…",
                        "Ask a question or drop a photo or document here…",
                      )
          }
          onInput={(e) => setInput(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
              e.preventDefault();
              void send();
            }
          }}
        />
        {progress ? (
          <button
            key="stop"
            type="button"
            disabled={stopPending}
            onClick={async () => {
              const active = controller.current;
              if (!active || stopping.current) return;
              stopping.current = active;
              setStopPending(true);
              active.abort();
              fail("");
              if (draft && answerContent(draft.a).text.trim()) finishTurn({ ...draft, stopped: true });
              else setInput(pending);
              try {
                // Cancellation must reach the backend even though the question's
                // request signal is already aborted. Keep the composer locked
                // until this request settles so it cannot cancel a later turn.
                const stopped = await call<boolean>(session, "ai-cancel", undefined, AbortSignal.timeout(7000));
                if (stopped !== true) throw Error("failed");
              } catch {
                fail(t(
                  "AI kon niet antwoorden. Probeer gewoon zoeken of controleer het model bij Instellingen.",
                  "AI could not respond. Try regular search or check your model in Settings.",
                ));
              } finally {
                if (controller.current === active) {
                  preview(undefined);
                  ask("");
                  report("");
                  controller.current = null;
                }
                if (stopping.current === active) stopping.current = null;
                setStopPending(false);
                requestAnimationFrame(() => field.current?.focus({ preventScroll: true }));
              }
            }}
          >{" "}{uiText("Stop")}{" "}</button>
        ) : (
          <button
            key="send"
            class="switch"
            disabled={loadingPhoto || !input.trim() || length > 6000}
          >
            {t("Vraag", "Ask")} ↑
          </button>
        )}
      </form>
      {length >= 5400 && (
        <small role="status">
          {length} / 6000 {t("tekens", "characters")}
          {length > 6000 &&
            t(
              " · Kort je vraag in of voeg een document toe.",
              " · Shorten your question or attach a document.",
            )}
        </small>
      )}
      <small>

        {doc
          ? t(
              "Je document blijft lokaal en actief voor vervolgvragen.",
              "Your document stays local and active for follow-ups.",
            )
          : photo
            ? t(
                "Je foto blijft lokaal en actief voor vervolgvragen. Het model kan details verkeerd herkennen of verzinnen.",
                "Your photo stays local and active for follow-ups. The model may misidentify or invent details.",
              )
            : t(
                "Lokaal op deze computer. Controleer antwoorden aan de hand van de bronnen.",
                "On this computer. Verify answers against the sources.",
              )}
      </small>
    </section>
  );
}
