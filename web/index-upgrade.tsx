import {useRef,useState} from "preact/hooks";
import {translatePair as uiPair} from "./i18n.ts";
import {displayNames} from "./intl.ts";
import "./index-upgrade.css";
export type IndexUpgradeSource = {ID:string;Title:string;Language?:string;ReindexState?:string;QueueState?:string;QueueModel?:string};
const sourceLanguages = (source:IndexUpgradeSource) => (source.Language || "und").split(/[,\s]+/).filter(Boolean);
const nonEnglish = (source:IndexUpgradeSource) => sourceLanguages(source).some(code=>!["eng","en","und"].includes(code));
const NON_ENGLISH = "non-english";
const alreadyQueued = (source:IndexUpgradeSource) => ["queued","active","running","paused"].includes(source.ReindexState || "");
export function IndexUpgrade({locale, available, ready, writable, running, busy, sources, upgrade, noticeDismissed, dismiss}: {
  locale:string; available:boolean; ready:boolean; writable:boolean; running:boolean; busy:boolean;
  sources:IndexUpgradeSource[]; upgrade:(ids:string[])=>Promise<void>;
  noticeDismissed:boolean; dismiss:()=>Promise<void>;
}) {
  const [confirming, confirm] = useState(false);
  const [language, filterLanguage] = useState("");
  const [chosen, choose] = useState<string[]>([]);
  const [dismissing, pendingDismiss] = useState(false);
  const dismissInFlight = useRef(false);
  if (!available) return null;
  const t = (nl:string,en:string) => uiPair(locale,nl,en);
  const names = displayNames(locale,{type:"language"});
  const languageName = (code:string) => {try{return names.of(code)||code}catch{return code}};
  const languages = [...new Set(sources.flatMap(sourceLanguages))].sort((a,b)=>languageName(a).localeCompare(languageName(b),locale));
  const visible = sources.filter(source=>!language || (language===NON_ENGLISH?nonEnglish(source):sourceLanguages(source).includes(language)));
  const selected = chosen.filter(id=>sources.some(source=>source.ID===id && !alreadyQueued(source)));
  const queued = sources.filter(alreadyQueued);
  const selectable = visible.filter(source=>!alreadyQueued(source));
  const disabled = !writable || !ready || running || busy;
  function stateLabel(value?:string) {
    switch(value) {
      case "active":case "running":return t("Bezig","Running");
      case "queued":return t("In wachtrij","Queued");
      case "paused":return t("Gepauzeerd","Paused");
      case "error":case "failed":return t("Mislukt","Failed");
      case "no-text":return t("Tekst ontbreekt","Text unavailable");
      default:return "";
    }
  }
  function queueLabel(source:IndexUpgradeSource) {
    const state = stateLabel(source.QueueState || source.ReindexState);
    if (!state) return "";
    const model = source.QueueModel?.startsWith("nomic-embed-text") ? "Nomic" : source.QueueModel?.startsWith("multilingual-e5-small") ? "E5-small" : "";
    return (model ? model+" · " : "")+state;
  }
  function open() {
    if (disabled) return;
    filterLanguage(sources.some(nonEnglish)?NON_ENGLISH:"");
    choose([]);
    confirm(true);
  }
  async function rebuild() {
    if (disabled || !selected.length) return;
    confirm(false);
    await upgrade(selected);
  }
  async function hideNotice() {
    if (!writable || busy || dismissInFlight.current) return;
    dismissInFlight.current = true;
    pendingDismiss(true);
    try { await dismiss(); }
    finally { dismissInFlight.current = false; pendingDismiss(false); }
  }
  return <aside class={"index-upgrade"+(noticeDismissed?" index-upgrade-compact":"")} aria-label={t("E5-small voor nieuwe indexen","E5-small for new indexes")}>
    {!noticeDismissed && <div class="index-upgrade-notice"><strong>{t("E5-small voor nieuwe indexen","E5-small for new indexes")}</strong>
      <p>{t("Deze versie gebruikt E5-small voor nieuwe AI-indexen. Je bestaande Nomic-indexen blijven werken.","This version uses E5-small for new AI indexes. Your existing Nomic indexes still work.")}</p>
      <details><summary>{t("Welke bronnen kan ik het beste opnieuw indexeren?","Which sources should I reindex?")}</summary>
        <p>{t("Begin met niet-Engelstalige bronnen. Behoud Engelse indexen als zoeken al goed werkt. De vergelijking testte vooral Nederlands; andere talen zijn nog niet volledig getest.","Start with non-English sources. Keep English indexes if search already works well. The comparison mainly tested Dutch; other languages have not been fully benchmarked.")}</p>
      </details>
    </div>}
    {!noticeDismissed && <button class="index-upgrade-dismiss" type="button" disabled={!writable || busy || dismissing} aria-label={t("Melding verbergen","Dismiss notification")} onClick={()=>void hideNotice()}>×</button>}
    {(running || !ready) && <p class="index-upgrade-blocked">{running ? t("Pauzeer het indexeren voordat je herindexering voorbereidt.","Pause indexing before preparing a rebuild.") : t("Download de benodigde AI-onderdelen voordat je opnieuw indexeert.","Download the required AI components before reindexing.")}</p>}
    {confirming ? <div class="index-upgrade-confirm" role="group" aria-label={t("Kies bestaande bronnen om opnieuw op te bouwen","Choose existing sources to rebuild")}>
      <strong>{t("Kies bestaande bronnen om opnieuw op te bouwen","Choose existing sources to rebuild")}</strong>
      <p>{t("Je bestaande indexen blijven bruikbaar. De geselecteerde bronnen gebruiken E5-small wanneer je het indexeren weer start.","Your existing indexes stay usable. The selected sources will use E5-small when you next start indexing.")}</p>
      <div class="index-upgrade-filter"><label>{t("Taal","Language")}<select value={language} disabled={busy} onChange={event=>filterLanguage(event.currentTarget.value)}>
        <option value="">{t("Alle talen","All languages")}</option><option value={NON_ENGLISH}>{t("Niet-Engelstalige bronnen","Non-English sources")}</option>{languages.map(code=><option key={code} value={code}>{languageName(code)}</option>)}
      </select></label>
        <button type="button" disabled={disabled || !language || !selectable.length} onClick={()=>choose(selectable.map(source=>source.ID))}>{language===NON_ENGLISH?t("Niet-Engelstalige bronnen selecteren","Select non-English sources"):t("Alleen deze taal selecteren","Only select this language")}</button>
        <span class="index-upgrade-counts" aria-live="polite"><span class="index-upgrade-new-count">{selected.length} {t("nieuw geselecteerd","newly selected")}</span> · <span class="index-upgrade-queued-count">{queued.length} {t("al in wachtrij","already queued")}</span></span>
      </div>
      <div class="index-upgrade-sources">{visible.map(source=><label key={source.ID} class={alreadyQueued(source)?"index-upgrade-already-queued":""}><input type="checkbox" checked={alreadyQueued(source) || selected.includes(source.ID)} disabled={disabled || alreadyQueued(source)} onChange={event=>choose(event.currentTarget.checked?[...selected,source.ID]:selected.filter(id=>id!==source.ID))}/>
        <span>{source.Title}<small>{sourceLanguages(source).map(languageName).join(", ")}{queueLabel(source) && " · "+queueLabel(source)}</small></span>
      </label>)}{!visible.length && <p>{t("Geen bestaande indexen voor deze taal.","No existing indexes match this language.")}</p>}</div>
      <div class="index-upgrade-actions"><button type="button" disabled={disabled || !selected.length} onClick={()=>void rebuild()}>{t("Geselecteerde bronnen opnieuw indexeren","Reindex selected sources")}</button>
        <button type="button" disabled={busy} onClick={()=>confirm(false)}>{t("Annuleren","Cancel")}</button></div>
    </div> : <button type="button" disabled={disabled || !sources.length} onClick={open}>{t("Bestaande bronnen opnieuw indexeren…","Reindex existing sources…")}</button>}
  </aside>;
}
