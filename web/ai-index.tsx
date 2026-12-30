import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale, normalizeLocale} from "./i18n.ts";
import {summarizeIndex, indexTimeSummary, indexFinishTime, timeLeft} from "./index-time";
import {prepareIndexPDF} from "./document-search";
import { useEffect, useRef, useState } from "preact/hooks";
import { groupsFor, type Book, type Catalog } from "./composition";
import type { Overview } from "./overview";
import {AISetup, type AISetupFile} from "./ai-setup";
import {IndexUpgrade} from "./index-upgrade";
import {IndexQueue,type IndexQueueItem} from "./index-queue";
import {ReaderPrerequisite, type ReaderPrerequisiteState} from "./reader-prerequisite";

type SourceStatus = {
  ID: string; Title: string; Format?:string; Selected: boolean; State: string; Language?: string; IndexLanguage?: string;
  Model?:string; LegacyAvailable?:boolean; Queryable?:boolean;
  Indexed: number; Chunks: number; Total: number; EstimateSeconds?: number;
  WorkChunks?:number; ElapsedSeconds?:number; Rate?:number; Calibrated?:boolean;
  EstimateLowSeconds?: number; EstimateHighSeconds?: number; Scope?: string; Error?: string;
};
type IndexStatus = {
 UpgradeNoticeDismissed?:boolean; ExplanationDismissed?:boolean; Queue?:IndexQueueItem[];
  Mode: "manual" | "auto"; Writable: boolean; Supported: boolean;
  HardwareSupported?: boolean; RuntimeReady?: boolean; ModelReady?: boolean;
  SetupRequired?: boolean; SetupPackages?: AISetupFile[];
  Model?: string; UpgradeAvailable?: boolean; UpgradeReady?: boolean; UpgradeSetupPackages?: AISetupFile[];
  ReaderPrerequisite?: ReaderPrerequisiteState;
  Running: boolean; Stage: string; SourceID?: string; Read: number;
  Total: number; Chunks: number; Error?: string; QueryLanguage?: string; Sources: SourceStatus[];
};
export type IndexHit = { ID: string; Path: string; Title: string; Text: string; Score: number };
async function indexCall<T>(session: string, route: string, body: unknown, signal?: AbortSignal): Promise<T> {
  const res = await fetch("/api/ai-index/" + route, {
    method: "POST", headers: { "X-Session": session }, body: JSON.stringify(body), signal,
  });
  if (!res.ok) throw Error((await res.text()).trim() || "AI index unavailable");
  return res.json();
}
// The caller obtains terms through the existing search-terms metadata endpoint.
// Preserve native ranking and source paths; this transport performs no reranking.
export function searchAIIndex(session: string, Query: string, IDs: string[], signal: AbortSignal) {
  return indexCall<{ Hits: IndexHit[]; Covered: string[] }>(session, "search", { Query, ...(IDs.length ? { IDs } : {}) }, signal);
}
export async function queryAIIndex(session: string, Question: string, Previous: string, Language: string, IDs: string[], signal: AbortSignal) {
  const status = await indexCall<IndexStatus>(session, "status", {}, signal);
  if (!status.Supported || !(status.Sources || []).some(source =>
    (!IDs.length || IDs.includes(source.ID)) &&
    (source.Queryable || source.Indexed > 0 || source.State === "complete" || source.State === "partial")
  )) return { Hits: [], Covered: [], Partial: true };
  const response = await fetch("/api/search-terms", {
    method: "POST", headers: { "X-Session": session }, signal,
    body: JSON.stringify({ Question, Previous, Language, TargetLanguage: status.QueryLanguage === "multilingual" ? Language : status.QueryLanguage || "en" }),
  });
  if (!response.ok) throw Error("Search terms unavailable");
  const metadata = await response.json() as { Terms: string[] };
  const Query = Array.isArray(metadata.Terms) ? metadata.Terms.filter(v => typeof v === "string" && v.trim()).join(" ") : "";
  if (!Query) return { Hits: [], Covered: [], Partial: true };
  const found = await searchAIIndex(session, Query, IDs, signal);
  const candidates = (found.Hits || []).slice(0, 6);
  if (!candidates.length) return { ...found, Partial: true };
  const clip = (text: string) => new TextDecoder().decode(new TextEncoder().encode(text).slice(0, 2400)).replace(/\uFFFD$/, "");
  const check = await fetch("/api/passage-relevance", {
    method: "POST", headers: { "X-Session": session }, signal,
    body: JSON.stringify({ Question, Previous, Scope: "document", Sources: candidates.map(hit => ({ ID: hit.ID, Text: clip(hit.Title + "\n" + hit.Text) })) }),
  });
  if (!check.ok) throw Error("Source relevance unavailable");
  const relevance = await check.json() as { Indices: number[] };
  const selected = new Set(Array.isArray(relevance.Indices) ? relevance.Indices.filter(i => Number.isInteger(i) && i >= 0 && i < candidates.length) : []);
  const Covered = found.Covered || [];
  const Partial = !IDs.length || IDs.some(id => !Covered.includes(id)) || Covered.some(id => status.Sources?.find(source => source.ID === id)?.Scope === "topic");
  return { Hits: candidates.filter((_, i) => selected.has(i)), Covered, Partial };
}

export function IndexExplanation({locale,open,dismissed,dismiss,writable=true,busy=false}:{locale:string;open?:()=>void;dismissed?:boolean;dismiss?:()=>Promise<void>;writable?:boolean;busy?:boolean}) {
 if(dismissed)return null;
  const nl=locale==="nl";
  return <aside class="index-explanation">
 {dismiss && <button class="index-explanation-dismiss" type="button" disabled={!writable||busy} aria-label={uiPair(locale,"Uitleg over indexeren niet meer tonen","Hide the indexing explanation permanently")} title={uiPair(locale,"Uitleg over indexeren niet meer tonen","Hide the indexing explanation permanently")} onClick={()=>void dismiss()}>×</button>}
    <div><strong>{uiPair(nl, "Waarom indexeren?", "Why index your sources?")}</strong>
      <p>{uiPair(nl, "Met de index kan de AI op betekenis zoeken en passende passages uit je bibliotheek gebruiken in het antwoord. Je kunt je vraag dus in je eigen woorden stellen.", "The index lets AI search by meaning and use relevant passages from your library in its answer. You can ask questions in your own words.")}</p>
    </div>
    {open && <button type="button" onClick={open}>{uiPair(nl, "Bronnen kiezen", "Choose sources")}</button>}
  </aside>;
}

export function useAIIndex({ session, locale }: { session: string; locale: string }) {
  const t = (nl: string, en: string) => uiPair(locale, nl, en);
  const [status, set] = useState<IndexStatus>();
  const [error, fail] = useState("");
  const [busy, wait] = useState(false);

  const revision = useRef(0);
  useEffect(() => {
    let active = true, timer = 0;
    const abort = new AbortController();
    async function poll() {
      const current = revision.current;
      try {
        const next = await indexCall<IndexStatus>(session, "status", {}, abort.signal);
        if (active && current === revision.current) set(old=>!next.Running && JSON.stringify(old)===JSON.stringify(next)?old:next);
      } catch {
        if (active) fail(t("AI-indexstatus is niet bereikbaar.", "AI index status is unavailable."));
      } finally {
        if (active) timer = window.setTimeout(poll, 2000);
      }
    }
    void poll();
    return () => { active = false; abort.abort(); clearTimeout(timer); };
  }, [session]);
  const [preparing,showPDF]=useState("");
  const preparation=useRef<AbortController|null>(null);
  useEffect(()=>()=>preparation.current?.abort(),[]);
  async function action(route:string, body:{IDs?:string[];Selected?:string[];Mode?:string;Confirm?:boolean;Dismissed?:boolean;Notice?:string}) {
    if (route === "start" && !status?.Supported) return;
    wait(true); fail(""); revision.current++;
    const abort=new AbortController();
    preparation.current=abort;
    const skipped:string[]=[];
    try {
      const ids=(route === "upgrade" || route==="notice-dismiss") ? [] : body.IDs || (status?.Running ? body.Selected?.filter(id=>!selected.includes(id)) : []) || [];
      for(const source of sources) {
        if(!ids.includes(source.ID)||source.Format!=="PDF"||source.State==="complete")continue;
        showPDF(source.Title);
        try { await prepareIndexPDF(session,source.ID,abort.signal); }
        catch {abort.signal.throwIfAborted(); skipped.push(source.Title)}
      }
      showPDF("");
      abort.signal.throwIfAborted();
      if(skipped.length) {
        fail(t("Geen pdf-tekst beschikbaar voor ","No PDF text available for ")+skipped.join(", ")+". "+t("Controleer of de pdf selecteerbare tekst bevat en of de schijf beschrijfbaar is.","Check for selectable text and a writable drive."));
        if(route==="settings")return;
      }
      const next=await indexCall<IndexStatus>(session,route,body);
      revision.current++;
      set(next);
      if(route==="settings" && status?.Running && !next.Running)fail(t("De vorige taak is afgelopen. Klik op Starten om de selectie te verwerken.","Previous job finished. Click Start to process the selection."));
    } catch(e) {if(!abort.signal.aborted)fail(e instanceof Error && e.message || t("Actie mislukt.","Action failed."));}
    finally {showPDF("");preparation.current=null;wait(false);}
  }
  const [filter,setFilter] = useState("");
  const [theme,setTheme] = useState("");
  const sources = status?.Sources || [];
  const selected = sources.filter(s => s.Selected).map(s => s.ID);
  const mutable = Boolean(status?.Writable && status?.Supported && !busy);
  const current = sources.find(s => s.ID === status?.SourceID);
  const nl=locale==="nl";
  const selection=sources.filter(s=>s.Selected);
  const queue=summarizeIndex(selection);
  const library=summarizeIndex(sources);
  const queueTime=indexTimeSummary(queue,nl);
  const libraryTime=indexTimeSummary(library,nl);
  const end=status?.Running && queue.seconds>0 && !queue.missing ? "± "+indexFinishTime(queue.seconds,nl) : "";
  const remaining=queue.missing?"…":queueTime.label;
  const measured=!!current?.Rate;
  const rate=measured?current!.Rate!.toLocaleString(intlLocales(formatLocale(nl)),{maximumFractionDigits:2}):"";
  function stateLabel(value: string) {
    const labels: Record<string, [string, string]> = {
      running:["Bezig","Running"], index:["Indexeren","Indexing"], "no-text":["Tekst ontbreekt","Text unavailable"], queued: ["In wachtrij", "Queued"], warming: ["Voorbereiden", "Preparing"],
      extracting: ["Tekst lezen", "Reading text"], embedding: ["Zoekindex berekenen", "Building search index"],
      writing: ["Opslaan", "Saving"], paused: ["Gepauzeerd", "Paused"], stopped: ["Gestopt", "Stopped"],
      completed: ["Gereed", "Complete"], complete: ["Gereed", "Complete"], failed: ["Mislukt", "Failed"],
      partial: ["Gedeeltelijk geïndexeerd", "Partially indexed"], idle: ["Niet actief", "Not running"],
      pending: ["Nog te verwerken", "Pending"], unindexed: ["Nog niet geïndexeerd", "Not indexed yet"],
      starting: ["Starten", "Starting"], stopping: ["Stoppen", "Stopping"],
    };
    const label = labels[value];
    return label ? t(...label) : value;
  }
  function estimate(source:SourceStatus){
    if(source.State==="complete")return source.ElapsedSeconds?timeLeft(source.ElapsedSeconds,nl):t("Gereed","Complete");
    if(status?.Running && current===source && !source.Calibrated && !source.EstimateSeconds)return t("Snelheid meten…","Measuring speed…");
    return source.EstimateSeconds?(source.EstimateSeconds>=60?"± ":"")+timeLeft(source.EstimateSeconds,nl):t("Berekenen…","Calculating…");
  }
  async function downloadSetup(ids: string[]) {
    if (busy || !status?.Writable || !ids.length) return;
    wait(true); fail(""); revision.current++;
    try {
      const response = await fetch("/api/wiki/batch", {
        method: "POST", headers: {"X-Session": session}, body: JSON.stringify(ids),
      });
      if (!response.ok) throw Error();
      set(await indexCall<IndexStatus>(session, "status", {}));
    } catch { fail(t("Actie mislukt. Controleer de schijf en de wachtrij.", "Action failed. Check the drive and queue.")); }
    finally { revision.current++; wait(false); }
  }
  async function installPrerequisite(offline: boolean) {
    if (busy || offline || !status?.Writable) return;
    wait(true); fail(""); revision.current++;
    try {
      const response = await fetch("/api/wiki/reader-prerequisite", {
        method: "POST", headers: {"X-Session": session},
      });
      if (!response.ok) throw Error("Prerequisite installation unavailable");
      await response.json();
      set(await indexCall<IndexStatus>(session, "status", {}));
    } finally { revision.current++; wait(false); }
  }
  const panel=(installed: Book[], catalog: Pick<Catalog, "Books">, offline = false) => {
    // Use the same package membership rules as the existing content composer.
    // All available languages/countries and tiers expose membership, not a new plan.
    const books = [...catalog.Books];
    for (const book of installed) if (!books.some(b => b.ID === book.ID)) books.push(book);
    const countries = [...new Set(books.flatMap(b => (b.Country || "").split(" ").filter(Boolean)))];
    const languages = [...new Set(books.flatMap(b => b.Language.split(",").map(v => v.trim()).filter(Boolean)))];
    const groups = groupsFor(books, { prefs: { Countries: countries, Language: locale === "nl" ? "nl" : "en", Preferred: languages }, regions: {} }, { Coverage: {} } as Overview, languages, "extended");
    const memberships = new Map<string, Set<string>>();
    for (const source of sources) {
      const book = installed.find(b => b.ID === source.ID) || books.find(b => b.ID === source.ID);
      if (!book) continue;
      const matching = groups.filter(group => group.books.some(b => b.ID === book.ID || (b.Name === book.Name && b.Language === book.Language)));
      memberships.set(source.ID, new Set(matching.flatMap(group => group.profiles)));
    }
    const themes = [...new Set([...memberships.values()].flatMap(values => [...values]))].sort();
    const visible = sources.filter(source => (!theme || memberships.get(source.ID)?.has(theme)) && source.Title.toLocaleLowerCase().includes(filter.trim().toLocaleLowerCase()));
    return <section class="index-panel">
      <h2>{t("AI-index", "AI index")}</h2>
      <ReaderPrerequisite state={status?.ReaderPrerequisite} product="E5-small" locale={normalizeLocale(locale)} offline={offline} writable={!!status?.Writable} busy={busy} install={() => installPrerequisite(offline)}/>
      {status && !(status.HardwareSupported ?? status.Supported) && <p role="status">{t("Indexeren wordt op deze computer nog niet ondersteund.", "Indexing is not yet supported on this computer.")}</p>}
      {status?.SetupRequired && <AISetup files={status.SetupPackages || []} locale={locale} writable={status.Writable} offline={offline} busy={busy} download={downloadSetup}/>}
      <IndexUpgrade locale={locale} available={!!status?.UpgradeAvailable} ready={!!status?.UpgradeReady} writable={!!status?.Writable} running={!!status?.Running} busy={busy} sources={sources.filter(source=>source.LegacyAvailable).map(source=>{const queued=status?.Queue?.find(item=>item.ID===source.ID);return {...source,QueueState:queued?.State,QueueModel:queued?.Model,ReindexState:queued?.Model?.startsWith("multilingual-e5-small")?queued.State:undefined}})} upgrade={IDs => action("upgrade", {Confirm:true,IDs})} noticeDismissed={!!status?.UpgradeNoticeDismissed} dismiss={()=>action("notice-dismiss",{Dismissed:true})}/>
      {status?.UpgradeAvailable && !status.UpgradeReady && <AISetup files={status.UpgradeSetupPackages || []} locale={locale} writable={status.Writable} offline={offline} busy={busy} download={downloadSetup}/>}
      {status && !status.Writable && <p role="status">{t("De schijf is alleen-lezen. Instellingen en index kunnen niet worden gewijzigd.", "The drive is read-only. Settings and index cannot be changed.")}</p>}
      <div class="index-summary">
        <div><span>{t("Wachtrij","Queue")} · {queue.complete} / {selected.length} {t("gereed","complete")}</span><strong>{selected.length?queue.percentage+"%":"—"}</strong>
          {selected.length>0 && <progress aria-label={t("Voortgang selectie","Selection progress")} value={queue.percentage} max={100}/>}</div>
        <div><span>{t("Resterend in wachtrij","Queue remaining")} · {selected.length-queue.complete} {t("te doen","left")}</span><strong>{selected.length?queueTime.label:"—"}</strong></div>
        <div><span>{t("Wachtrij klaar rond","Queue finishes around")}</span><strong>{end||"—"}</strong></div>
        <div><span>{t("Hele bibliotheek","Entire library")} · {sources.length-library.complete} {t("te doen","left")}</span><strong>{libraryTime.label}</strong></div>
      </div>
      <div class="index-run"><div class="ai-index-progress" aria-live="polite">
        {status?.Running ? <><b>{current?.Title || stateLabel(status.Stage)}</b>
          {current && <span>{estimate(current)}{rate && " · "+rate+" "+"passages/s"}</span>}
          <small>{stateLabel(status.Stage)} · {status.Read}{status.Total>0?" / "+status.Total:""} · {status.Chunks} {t("passages","passages")}</small>
          {status.Total>0 && <progress aria-label={t("Actieve bron","Current source")} max={status.Total} value={status.Read}/>}</> :
          <span>{(status?.Stage==="paused" || selection.some(source=>source.State==="paused" && source.Indexed>0))?t("Gepauzeerd","Paused"):t("Niet actief","Not running")}</span>}
      </div>
      <div class="ai-index-actions"><button type="button" disabled={!mutable || status?.Running || !pending.length} onClick={() => action("start", { IDs: pending })}>{t("Starten / hervatten", "Start / resume")}</button><button type="button" disabled={busy || !status?.Running} onClick={() => action("stop", {})}>{t("Pauzeren", "Pause")}</button></div>
      </div>
      {preparing && <div role="status">{t("Pdf-tekst voorbereiden","Preparing PDF text")} · {preparing} <button type="button" onClick={()=>preparation.current?.abort()}>{t("Voorbereiding annuleren","Cancel preparation")}</button></div>}
      {(error || status?.Error) && <p role="alert">{error || status?.Error}</p>}
      {status && <IndexExplanation locale={locale} dismissed={status.ExplanationDismissed} dismiss={()=>action("notice-dismiss",{Dismissed:true,Notice:"explanation"})} writable={status.Writable} busy={busy}/>}
 <IndexQueue locale={locale} items={status?.Queue||[]} running={!!status?.Running} sourceID={status?.SourceID}/>
      <div class="index-filter index-filter-top">
        <label><span>{t("Themapakket", "Theme pack")}</span><select value={theme} onChange={e => setTheme(e.currentTarget.value)}><option value="">{t("Alle themapakketten", "All theme packs")}</option>{themes.map(name => <option key={name} value={name}>{name}</option>)}</select></label>
        <label><span>{t("Bron zoeken", "Find source")}</span><input type="search" aria-label={t("Bronnen zoeken", "Search sources")} placeholder={t("Zoek op bronnaam…", "Search source names…")} value={filter} onInput={e => setFilter(e.currentTarget.value)} /></label>
        <strong>{visible.length} / {sources.length} {t("bronnen", "sources")}<small>{selected.length} {t("geselecteerd", "selected")}</small></strong>
      </div>
      <div class="ai-index-sources">{visible.map(source => <section key={source.ID}>
        <label><input type="checkbox" role="switch" checked={source.Selected} disabled={!mutable || !!(status?.Running && source.Selected)} onChange={e => action("settings", { Mode: "manual", Selected: e.currentTarget.checked ? [...selected, source.ID] : selected.filter(id => id !== source.ID) })} /><b>{source.Title}</b></label>
        <small>{source.Scope === "topic" ? t("Gedeeltelijke onderwerpindex", "Partial topic index") : t("Bibliotheekbron", "Library source")} · {stateLabel(status?.Running && source.Selected && source.ID!==status.SourceID && !["complete","failed","no-text"].includes(source.State) ? "queued" : source.State)} · {source.Indexed}{source.Total > 0 ? " / " + source.Total : ""}{source.Language ? " · " + source.Language : ""}{source.IndexLanguage ? " → " + source.IndexLanguage : ""}</small>
        <small class="index-time"><span>{source.State==="complete"?(source.ElapsedSeconds?t("Geïndexeerd in","Indexed in"):t("Status","Status")):source.Calibrated?t("Resterend","Remaining"):source.EstimateSeconds?t("Grove schatting","Rough estimate"):t("Geschatte tijd","Estimated time")}</span>{estimate(source)}</small>
        {source.State==="no-text" && source.Format==="PDF" ? <small>{t("Bij de volgende start probeert CarryOn de pdf-tekst automatisch uit te lezen.","CarryOn will try to extract the PDF text on the next start.")}</small> : source.Error && <small role="alert">{source.Error}</small>}
      </section>)}{status && !visible.length && <p>{t("Geen bronnen gevonden","No sources found")}</p>}</div>
      <details><summary>{t("Hoe werkt indexeren?", "How does indexing work?")}</summary>
      <p>{t("De voortgang weegt grote bronnen zwaarder. Tijden zijn schattingen en worden bijgesteld met de gemeten snelheid op deze computer. De eindtijd geldt voor de hele wachtrij zonder pauzes. De bibliotheektijd omvat ook niet-geselecteerde bronnen.","Progress gives more weight to larger sources. Estimates adapt to measured speed on this computer. The finish time assumes no pauses. Library time includes unselected sources.")}</p>
      <p>{t("Start handmatig. Tijdens het indexeren kun je bronnen toevoegen aan de wachtrij.","Start manually. You can add sources to the queue while indexing.")}</p>
      <p><small>{t("Webtekst en beschikbare documenttekst worden verwerkt. Ingesloten PDF’s, afbeeldingen en video’s worden niet mee geïndexeerd. Ontbrekende tekst van losse pdf’s wordt automatisch uitgelezen. Scans zonder tekst worden overgeslagen.", "Web text and available document text are processed. Embedded PDFs, images and videos are not indexed. Missing PDF text is extracted automatically. Scans without text are skipped.")}</small></p>
</details>
    </section>;
  };
  const pending=sources.filter(s=>s.Selected && s.State!=="complete").map(s=>s.ID);
  return {status,panel,busy,preparing,error,pending,queue,remaining,end,
    dismissExplanation:()=>action("notice-dismiss",{Dismissed:true,Notice:"explanation"}),
    pause:()=>action("stop",{}),start:()=>action("start",{IDs:pending})};
}
