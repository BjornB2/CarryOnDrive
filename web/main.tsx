import {AppUpdate, type AppUpdateNotice} from "./app-update";
import {rememberedBrowserSession,rememberBrowserSession,forgetBrowserSession} from "./browser-session";
import {displayNames, intlLocales} from "./intl.ts";
import {translatePair as uiPair} from "./i18n.ts";
import { MCPSettings, MCPChat } from "./mcp";
/// <reference types="vite/client" />
import {AISettings} from "./ai";
import {IndexExplanation,useAIIndex} from "./ai-index";
import {UpdatePreferences} from "./updates";
import { mapTarget, type MapTarget } from "./map-target";
import { Supply } from "./supply";
import { iso6393To1 } from "iso-639-3";

import { Composer } from "./composer";
import { Settings, type Preferences } from "./settings";
import { english } from "./main-en";
import { translate, normalizeLocale, setUILocale, loadLocale } from "./i18n.ts";
import { Wikipedia } from "./wiki";
import { render } from "preact";
import { useEffect, useState, useRef } from "preact/hooks";
import "./style.css";

type Status = {
  Path: string;
  Detached: boolean;
  OtherSession: boolean;
  ID: string;
  Mode: "write" | "read" | "recover";
  Free: number;
  Total: number;
};
const root = document.querySelector("main")!;
const key = location.hash.slice(1);
history.replaceState(null, "", "/");
async function call(route: string, session: string, prefs?: unknown) {
  const response = await fetch("/api/" + route, {
    method: "POST",
    body: prefs ? JSON.stringify(prefs) : undefined,
    headers: { "X-Session": session },
  });
  if (!response.ok) throw Error();
  if (route === "status") rememberBrowserSession(session);
  return response.status === 204 ? null : response.json();
}
function browserPreferences(): Preferences {
  const language = new Intl.Locale(navigator.language).language;
  const code =
    Object.keys(iso6393To1).find((key) => iso6393To1[key] === language) ??
    (/^[a-z]{3}$/.test(language) && language !== "und" ? language : undefined);
  return {
    Countries: [],
    Language: normalizeLocale(language),
    Preferred: code && code !== "eng" ? [code, "eng"] : ["eng"],
  };
}
function App({
  session,
  initial,
  preferences,
}: {
  session: string;
  initial: Status;
  preferences: Preferences & {
    FirstRun: boolean;
    Regions: Record<string, string>;
  };
}) {
  const [prefs, setPrefs] = useState<Preferences>(() =>
    preferences.FirstRun && initial.Mode === "write"
      ? browserPreferences()
      : preferences,
  );
  const [welcome, setWelcome] = useState(
    preferences.FirstRun && initial.Mode === "write",
  );
  const locale = prefs.Language;
  setUILocale(locale);
  const [,refreshLocale] = useState(0);
  useEffect(() => {
    let alive = true;
    loadLocale(locale).then(() => { if(alive) refreshLocale(n => n + 1); }).catch(() => {});
    return () => { alive = false; };
  },[locale]);
  const indexUI=useAIIndex({session,locale});
  const [category, selectCategory] = useState("general");
  const [settings, showSettings] = useState(false);
  const [hasAI,setHasAI]=useState(false);
  useEffect(()=>{
    let active=true;
    const refresh=()=>call("ai",session).then(data=>{
      if(active)setHasAI(!!data?.Files?.some((file:{Ready:boolean;Name:string})=>file.Ready && file.Name.startsWith("ai-qwen-")));
    }).catch(()=>{});
    refresh();
    window.addEventListener("focus",refresh);
    return ()=>{active=false;window.removeEventListener("focus",refresh)};
  },[settings,session]);
  const ix=indexUI.status;
  const ixSources=ix?.Sources||[];
  const done=ixSources.filter(item=>item.State==="complete").length;
  const showIndexIntro=hasAI && ix?.Supported && !ix.Running && !indexUI.preparing &&
    ix.Stage!=="paused" && ixSources.length>0 && !ixSources.some(source=>
      source.Indexed>0 || source.Chunks>0 || ["running","complete","partial","paused"].includes(source.State));
  const selectedSources=ixSources.filter(item=>item.Selected);
  const showQueue=!!selectedSources.length && (ix?.Running || ix?.Stage==="paused" || selectedSources.some(source=>source.State==="paused" && source.Indexed>0));
  const percentage=indexUI.queue.percentage;
  const [available, setAvailable] = useState<string[]>([]);
  useEffect(() => {
    if (!welcome && !settings) return;
    void call("languages", session)
      .then((data) => setAvailable(Object.keys(data)))
      .catch(() => {});
  }, [welcome, settings, session]);
  const t = (text: string) => translate(locale, english, text);
  useEffect(() => {
    document.documentElement.lang = locale;
  }, [locale]);
  const number = new Intl.NumberFormat(intlLocales(locale), { maximumFractionDigits: 2 });
  const gb = (n: number) =>
    n > 0 && n < 1e7 ? t("< 0,01 GB") : number.format(n / 1e9) + " GB";
  const labels = {
    write: t("Lezen en schrijven"),
    read: t("Alleen lezen"),
    recover: t("Herstel nodig"),
  };
  const [s, set] = useState(initial);
  const [selecting, choose] = useState<
    | "maps"
    | "tools"
    | "read"
    | "manage"
    | "index"
    | "software" | "radio" | "map-downloads" | "files"
    | "setup"
    | "setup-compose"
    | "wizard-compose"
    | "compose"
    | "catalog"
    | null
  >(null);
  const mapRequest = useRef<MapTarget | undefined>(undefined);
  useEffect(() => {
    if (s.Mode === "recover") return;
    function openMap(event: Event) {
      const request = mapTarget((event as CustomEvent<unknown>).detail);
      if (!request) return;
      mapRequest.current = request;
      showSettings(false);
      choose("maps");
      increment(n => n + 1);
      window.scrollTo(0, 0);
    }
    window.addEventListener("carryon:map", openMap);
    return () => window.removeEventListener("carryon:map", openMap);
  }, [s.Mode]);
  const destination = useRef<import("./library-link").Destination | undefined>(undefined);
  useEffect(()=>{
    function openItem(event: Event) {
      const item=(event as CustomEvent<import("./library-link").Destination>).detail;
      destination.current=item;
      showSettings(false);
      choose(item.Format==="GZ" && item.Category==="maps" || item.Format==="PMTILES" ? "maps":"read");
      increment(n=>n+1);
      window.scrollTo(0,0);
    }
    window.addEventListener("library-item",openItem);
    return ()=>window.removeEventListener("library-item",openItem);
  },[]);
  const [visit, increment] = useState(0);
  useEffect(() => {
    destination.current = undefined;
    mapRequest.current = undefined;
  }, [visit]);
  const names = displayNames(locale, { type: "region" });
  const text = (nl: string, en: string) => (uiPair(locale, nl, en));
  useEffect(() => {
    document.title =
      "CarryOnDrive · " +
      (selecting === "maps"
        ? text("Kaarten", "Maps")
        : selecting === "tools"
          ? text("Hulpmiddelen", "Tools")
          : t("Bibliotheek"));
  }, [locale, selecting]);
  const [network, networkState] = useState<{
    State: string;
    Unavailable: string[];
    AppUpdate?: AppUpdateNotice;
  }>({
    State:
      prefs.Connection === "auto"
        ? "checking"
        : prefs.Connection === "offline"
          ? "manual"
          : "unset",
    Unavailable: [],
  });
  const modal = useRef<HTMLDialogElement>(null);
  const [end, finish] = useState("");
  useEffect(() => {
    if (welcome || end || s.Detached) return;
    let alive = true,
      seq = 0;
    const refresh = async (check = false) => {
      const id = ++seq;
      try {
        const data = await call(
          check ? "connection/check" : "connection",
          session,
        );
        if (alive && id === seq) networkState(data);
      } catch {
        if (alive && id === seq)
          networkState({ State: "unknown", Unavailable: [] });
      }
    };
    const check = () => refresh(true);
    refresh();
    const timer = setInterval(() => refresh(), 4000);
    for (const ev of ["online", "offline", "focus", "recheck"])
      window.addEventListener(ev, check);
    return () => {
      alive = false;
      clearInterval(timer);
      for (const ev of ["online", "offline", "focus", "recheck"])
        window.removeEventListener(ev, check);
    };
  }, [welcome, end, prefs.Connection, s.Detached]);
  const status = network.State;
  const label =
    (
      {
        online: "Online",
        manual: text("Altijd offline", "Always offline"),
        offline: "Offline",
        limited: text("Beperkt", "Limited"),
        unset: text("Lokaal", "Local"),
        checking: text("Controleren…", "Checking…"),
      } as Record<string, string>
    )[status] || text("Onbekend", "Unknown");
  const offline =
    prefs.Connection !== "auto" ||
    ["offline", "manual", "unset", "unknown"].includes(status);
  const notice =
    status === "unset"
      ? text(
          "Kies in Instellingen of CarryOnDrive verbinding mag maken met uitgevers.",
          "Choose in Settings whether CarryOnDrive can contact publishers.",
        )
      : status === "manual"
        ? text(
            "Externe verbindingen en automatische controles staan uit.",
            "External connections and automatic checks are off.",
          )
        : status === "limited"
          ? text("Tijdelijk niet bereikbaar", "Temporarily unavailable") +
            " · " +
            network.Unavailable.join(", ")
          : offline
            ? text(
                "Lokale bestanden blijven beschikbaar. Downloads wachten op verbinding.",
                "Local files are available. Downloads are waiting for a connection.",
              )
            : status === "checking"
              ? text(
                  "Bereikbaarheid van bronnen controleren…",
                  "Checking source availability…",
                )
              : text(
                  "De gecontroleerde bronnen zijn bereikbaar.",
                  "Checked sources are reachable.",
                );
  const openSettings = () => {
    modal.current?.close();
    showSettings(true);
    window.scrollTo(0, 0);
  };
  const home = () => {
    showSettings(false);
    choose(null);
    window.scrollTo(0, 0);
  };
  const openIndex=()=>{showSettings(false);choose("index");increment(n=>n+1);window.scrollTo(0,0)};
  const pickSources=!ix?.Writable || !ix.Supported || (!ix.Running && !indexUI.pending.length);
  const indexLabel=pickSources?text("Bronnen kiezen","Choose sources"):ix?.Running?text("Indexeren pauzeren","Pause indexing"):text("Indexeren starten of hervatten","Start or resume indexing");
  const gotoManage = () => {
    showSettings(false);
    increment((n) => n + 1);
    choose("manage");
    window.scrollTo(0, 0);
  };
  useEffect(() => {
    if (end || s.Detached) return;
    let alive = true;
    const refresh = async () => {
      try {
        const next = await call("status", session);
        if (alive) set((old) => (old.Detached ? old : next));
      } catch {
        if (alive)
          finish(t("Verbinding verbroken. Start de launcher opnieuw."));
      }
    };
    const timer = setInterval(refresh, 15000);
    window.addEventListener("focus", refresh);
    window.addEventListener("drive-change", refresh);
    return () => {
      alive = false;
      clearInterval(timer);
      window.removeEventListener("focus", refresh);
      window.removeEventListener("drive-change", refresh);
    };
  }, [end, locale, s.Detached]);
  async function stop() {
    finish(t("Bezig met afsluiten…"));
    try {
      await call("stop", session);
      forgetBrowserSession();
      try { sessionStorage.clear(); } catch {}
      finish(t("Afsluiten aangevraagd. Je kunt dit tabblad sluiten."));
    } catch {
      finish(t("Controleer of de launcher is gestopt."));
    }
  }
  const bar = useRef<HTMLElement>(null);
  useEffect(() => {
    const node = bar.current;
    if (!node) return;
    const style = document.documentElement.style;
    const resize = () => style.setProperty("--bar-height", node.offsetHeight + "px");
    resize();
    const observer = new ResizeObserver(resize);
    observer.observe(node);
    return () => { observer.disconnect(); style.removeProperty("--bar-height"); };
  }, [end, s.Detached]);
  if (end) return <p role="status">{end}</p>;
  if (s.Detached)
    return (
      <article class="drive-lost" aria-live="assertive">
        <h1>{text("Schijf niet beschikbaar", "Drive unavailable")}</h1>
        <p>
          {text(
            "De schijf of de schrijftoegang is veranderd. Sluit af, verbind de oorspronkelijke schijf en start CarryOnDrive opnieuw.",
            "The drive or write access changed. Quit, reconnect the original drive and restart CarryOnDrive.",
          )}
        </p>
        <button onClick={stop}>{t("Afsluiten")}</button>
      </article>
    );
  const valid = s.Total > 0 && s.Free >= 0;
  return (
    <>
      <header ref={bar} class={welcome ? "intro" : ""}>
        <button
          class="home"
          disabled={welcome}
          aria-label={t("CarryOnDrive voorpagina")}
          onClick={home}
        >
          <b>
            <img src="/carryon.svg" width="46" height="46" alt="" />
            <span class="wordmark">
              <span>Keep calm and</span>CarryOnDrive
            </span>
          </b>
        </button>
        {!welcome && (
          <>
            <button
              class={"net " + status}
              onClick={() => modal.current?.showModal()}
              aria-haspopup="dialog"
            >
              {label}
            </button>
            <dialog
              class="wk-dialog net-dialog"
              ref={modal}
              aria-label={text("Verbinding", "Connection")}
            >
              <h2>{label}</h2>
              <p>{notice}</p>
              {prefs.Connection === "auto" && (
                <button
                  onClick={() => {
                    window.dispatchEvent(new Event("recheck"));
                    modal.current?.close();
                  }}
                >
                  {text("Opnieuw controleren", "Check again")}
                </button>
              )}
              <button onClick={openSettings}>{t("Instellingen")}</button>
              <button onClick={() => modal.current?.close()}>
                {text("Sluiten", "Close")}
              </button>
            </dialog>
          </>
        )}
        {hasAI && ix && !welcome && s.Mode!=="recover" && <div class="index-controls"><button class="index-badge" title={showQueue ? text("Gewogen voortgang van de selectie","Weighted selection progress")+(indexUI.end?text(" · Klaar rond "," · Ready around ")+indexUI.end:"") : text("Volledig geïndexeerde bronnen","Fully indexed sources")} onClick={openIndex}>
          {text("AI-index","AI index")} <b>{indexUI.preparing ? "PDF…" : indexUI.error ? "!" : showQueue ? percentage+"% · "+indexUI.remaining : done+" / "+ixSources.length}</b>
          {showQueue && <progress aria-label={text("Totale voortgang selectie","Overall selection progress")} max={100} value={percentage}/>}
        </button>
          <button type="button" class="index-control" aria-label={indexLabel} disabled={indexUI.busy}
            onClick={pickSources?openIndex:ix.Running?indexUI.pause:indexUI.start}>
            <svg viewBox="0 0 20 20" width="18" height="18" aria-hidden="true" fill="currentColor">
              <path d={pickSources?"M9 3h2v6h6v2h-6v6H9v-6H3V9h6Z":ix.Running?"M4 3h4v14H4ZM12 3h4v14h-4Z":"M5 2L18 10L5 18Z"}/>
            </svg><span class="drive-tip">{indexLabel}</span>
          </button>
        </div>}
        <nav class="drive-nav">
          {!welcome && (
            <>
              {s.Mode !== "recover" && (
                <button
                  class={!settings && !selecting ? "switch" : ""}
                  aria-current={!settings && !selecting ? "page" : undefined}
                  onClick={home}
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <circle cx="10" cy="10" r="7" />
                    <path d="M15 15l6 6" />
                  </svg>
                  <span class="drive-tip">{text("Zoeken / AI", "Search / AI")}</span></button>
              )}
              {s.Mode !== "recover" && (
                <button
                  class={!settings && selecting === "read" ? "switch" : ""}
                  onClick={() => {
                    showSettings(false);
                    choose("read");
                    window.scrollTo(0, 0);
                  }}
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M12 6Q7 3 2 5V20Q7 18 12 21Q17 18 22 20V5Q17 3 12 6V21" />
                  </svg>
                  <span class="drive-tip">{text("Bibliotheek", "Library")}</span></button>
              )}
              {s.Mode !== "recover" && (
                <button
                  class={!settings && selecting === "maps" ? "switch" : ""}
                  onClick={() => {
                    showSettings(false);
                    choose("maps");
                    window.scrollTo(0, 0);
                  }}
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M2 5L9 2L15 5L22 2V19L15 22L9 19L2 22ZM9 2V19M15 5V22" />
                  </svg>
                  <span class="drive-tip">{text("Kaarten", "Maps")}</span></button>
              )}
              {s.Mode !== "recover" && (
                <button
                  class={!settings && selecting === "tools" ? "switch" : ""}
                  onClick={() => {
                    showSettings(false);
                    choose("tools");
                    window.scrollTo(0, 0);
                  }}
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M3 7H21V21H3ZM8 7V3H16V7M3 12H21M10 12V15H14V12" />
                  </svg>
                  <span class="drive-tip">{text("Hulpmiddelen", "Tools")}</span></button>
              )}
              {s.Mode !== "recover" && (
                <button
                  class={
                    selecting &&
                    selecting !== "read" &&
                    selecting !== "tools" &&
                    selecting !== "maps" &&
                    !settings
                      ? "switch"
                      : ""
                  }
                  onClick={gotoManage}
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M3 16L6 4H18L21 16V21H3ZM3 16H21M16 18.5H18" />
                  </svg>
                  <span class="drive-tip">{text("Content beheren", "Manage content")}</span></button>
              )}

              <button
                aria-pressed={settings}
                disabled={settings}
                onClick={openSettings}
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M3 7H8M13 7H21M3 17H13M18 17H21M8 5H13V9H8ZM13 15H18V19H13Z" />
                </svg>
                <span class="drive-tip">{t("Instellingen")}</span></button>
            </>
          )}
          <button onClick={stop}><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2v10M6 5a9 9 0 1 0 12 0"/></svg><span class="drive-tip">{t("Afsluiten")}</span></button>
        </nav>

      </header>
      <AppUpdate notice={network.AppUpdate} locale={locale} dismissible session={session} writable={s.Mode === "write" && !s.Detached} />
      {s.Mode === "read" && (
        <div class="read-notice" role="alert">
          <b>
            {s.OtherSession
              ? text(
                  "Alleen lezen · Bibliotheek al geopend",
                  "Read only · Library already open",
                )
              : text(
                  "Alleen lezen · Geen schrijftoegang",
                  "Read only · Write access unavailable",
                )}
          </b>
          <p>
            {s.OtherSession
              ? text(
                  "Deze bibliotheek was al open in een andere sessie. Gebruik die sessie om wijzigingen te maken of sluit beide sessies via Afsluiten en start CarryOnDrive opnieuw.",
                  "This library was already open in another session. Use that session to make changes, or quit both sessions using Quit and restart CarryOnDrive.",
                )
              : text(
                  "Je kunt opgeslagen content lezen. Controleer de schrijfrechten van de schijf en de bibliotheekmap en start CarryOnDrive opnieuw.",
                  "You can read saved content. Check write permissions for the drive and library folder, then restart CarryOnDrive.",
                )}
          </p>
        </div>
      )}
      <div class={settings && !welcome ? "settings-stack" : ""} hidden={!welcome && !settings}>
      {settings && !welcome && <>
        <h1>{t("Instellingen")}</h1>
        <nav class="lib-sections settings-nav" aria-label={t("Instellingen")}>
          {[
            ["general",text("Algemeen","General"),"M4 6h16M4 12h16M4 18h16M8 3v6M16 9v6M10 15v6"],
            ["ai",text("Lokale AI","Local AI"),"M3 4h18v13H9l-5 4v-4H3z M8 9h8M8 13h5"],
            ["mcp","MCP-servers","M9 3v5m6-5v5M6 8h12v4a6 6 0 0 1-12 0zM12 18v4"],
            ["updates","Updates","M4 11a8 8 0 0 1 14-5l2 3m0-5v5h-5M20 13a8 8 0 0 1-14 5l-2-3m0 5v-5h5"],
            ["drive",t("Bibliotheekmap"),"M3 5h7l2 3h9v12H3z"]
          ].map(([id,label,path])=><button type="button" class="lib-side" data-category={id} aria-pressed={category===id} onClick={()=>selectCategory(id)}>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={path}/></svg>{label}
          </button>)}
        </nav>
      </>}
      <div class={welcome ? "" : "settings-content"}>
      <div hidden={!welcome && category!=="general"}>
      {(welcome || settings) && (
        <Settings session={session} free={s.Free} total={s.Total}
          welcome={welcome}
          preview={(Language) => setPrefs({ ...prefs, Language })}
          current={prefs}
          regions={preferences.Regions}
          available={available}
          write={s.Mode === "write"}
          close={(target) => {
            if (welcome) choose(target ?? null);
            setWelcome(false);
            showSettings(false);
            window.scrollTo(0, 0);
          }}
          save={async (p,models,ids,selection) => {
            if (s.Mode === "write") await call("preferences", session, p);
            if (p.Connection !== prefs.Connection)
              networkState({
                State: p.Connection === "auto" ? "checking" : "manual",
                Unavailable: [],
              });
            if(welcome&&(models.length||selection)&&s.Mode==="write"){
              const plan=selection?.plan ?? await call("composition",session);
              await call("composition",session,{...plan,Models:models});
              if(selection?.reader) await call("wiki/reader",session);
              if(ids.length)await call("wiki/batch",session,ids);
            }
            setPrefs(p);
          }}
        />
      )}
      </div>
      <div hidden={category!=="ai"}>{settings&&<AISettings session={session} locale={locale} offline={offline}/>}</div>
      {settings && category==="mcp" && <section class="server-panel"><MCPSettings session={session} locale={locale}/><MCPChat session={session} locale={locale}/></section>}
      <div hidden={category!=="updates"}>{settings&&<UpdatePreferences session={session} locale={locale}/>}</div>
      {settings && (
        <section class="identity" hidden={category!=="drive"}>
          <h2>{t("Bibliotheekmap")}</h2>
          <p>{s.Path}</p>
          <p>
            {t("Bibliotheek-ID")} · {s.ID}
          </p>
        </section>
      )}
      </div></div>
      {!welcome && (
        <div hidden={settings}>
          {s.Mode !== "recover" ? (
            <>
              <div class="drive-line">
                <span
                  class="mode"
                  data-path={s.Path}
                  data-id={s.ID}
                  data-mode={s.Mode}
                >
                  {s.Path.startsWith("/Volumes/")
                    ? s.Path.split("/")[2]
                    : s.Path.split(/[\\/]/).filter(Boolean).pop()}{" "}
                  · {labels[s.Mode]}
                </span>
                <button class="where" onClick={openSettings}>
                  {prefs.Countries.length
                    ? prefs.Countries.map((c) => names.of(c)).join(" · ")
                    : text("Geen landvoorkeur", "No country preference")}{" "}
                  · {text("Wijzigen", "Change")}
                </button>
              </div>
              {(offline || status === "limited") && (
                <div class="net-note" role="status">
                  {notice}{" "}
                  {status === "unset" && (
                    <button onClick={openSettings}>
                      {text("Verbinding instellen", "Set connection")}
                    </button>
                  )}
                </div>
              )}
              {!selecting && showIndexIntro && <IndexExplanation locale={locale} open={openIndex} dismissed={ix?.ExplanationDismissed} dismiss={indexUI.dismissExplanation} writable={ix?.Writable} busy={indexUI.busy}/>}
              {selecting === "tools" ? (
                <div class="wiki">
                  <div class="wk-title">
                    <h1>{text("Hulpmiddelen", "Tools")}</h1>
                  </div>
                  <div class="lib-grid">
                    <nav
                      class="lib-sections tool-sections"
                      aria-label={text("Hulpmiddelen", "Tools")}
                    >
                      <button
                        class="lib-side"
                        aria-pressed="true"
                        onClick={() =>
                          document.getElementById("supplies")?.focus()
                        }
                      >
                        <svg viewBox="0 0 24 24" aria-hidden="true">
                          <path d="M5 4H19V22H5ZM9 2H15V6H9ZM8 11L10 13L15 9M8 17H16" />
                        </svg>
                        {text("Voorraadplanner", "Supply planner")}
                      </button>
                    </nav>
                    <Supply
                      nl={locale === "nl"}
                      session={session}
                      writable={s.Mode === "write"}
                    />
                  </div>
                </div>
              ) : (
                <Wikipedia startIndex={selecting==="index"} indexPanel={indexUI.panel} initialItem={destination.current}
                  composer={
                    (selecting === "compose" || selecting === "wizard-compose") ? (live, installed, removeButton) => (
                      <Composer focusThemes={selecting === "wizard-compose"} catalog={live} installed={installed} removeButton={removeButton}
                        session={session}
                        geo={{ prefs, regions: preferences.Regions }}
                        total={s.Total}
                        free={s.Free}
                        manage={gotoManage}
                        offline={offline}
                        unavailable={network.Unavailable}
                      />
                    ) : null
                  }
                  driveWritable={s.Mode === "write"}
                  navigate={(to) => {
                    choose(to);
                    window.scrollTo(0, 0);
                  }}
                  key={locale + (selecting || "home") + visit}
                  home={!selecting}

                  onManage={() => {
                    choose("catalog");
                    window.scrollTo(0, 0);
                  }}
                  destination={selecting ?? undefined} catalog={!!selecting && ["catalog","software","files","radio","map-downloads"].includes(selecting)}
                  compose={() => {
                    choose("compose");
                    window.scrollTo(0, 0);
                  }}
                  unavailable={network.Unavailable}
                  offline={offline}
                  mapPage={selecting === "maps"}
                  initialMap={mapRequest.current}
                  initialManage={
                    !!selecting && selecting !== "read" && selecting !== "maps"
                  }
                  setup={selecting === "setup" || selecting === "setup-compose"}
                  prepared={() =>
                    choose((v) => (v === "setup-compose" ? "wizard-compose" : v))
                  }

                  geography={{ prefs, regions: preferences.Regions }}
                  preferred={prefs.Preferred}
                  locale={locale}
                  session={session}
                  free={s.Free}
                  total={s.Total}
                />
              )}
            </>
          ) : (
            <article>
              {s.Mode === "recover" && (
                <p class="lead">
                  {t(
                    "De configuratie ontbreekt of is ongeldig. Bewaar deze map en raadpleeg de leeswijzer.",
                  )}
                </p>
              )}
              <section aria-label={t("Schijfruimte")}>
                {valid ? (
                  <>
                    <h2>
                      <strong>{gb(s.Free)}</strong> {t("vrij van")}{" "}
                      {gb(s.Total)}
                    </h2>
                    <progress
                      aria-label={t("Bezette schijfruimte")}
                      max={s.Total}
                      value={s.Total - s.Free}
                    />
                    <div class="legend">
                      <span>
                        {gb(s.Total - s.Free)} {t("bezet")}
                      </span>
                      <span>
                        {gb(s.Free)} {t("vrij")}
                      </span>
                    </div>
                  </>
                ) : (
                  <h2>{t("Schijfruimte onbekend")}</h2>
                )}
              </section>
              <dl>
                <div>
                  <dt>{t("Bibliotheekmap")}</dt>
                  <dd>{s.Path}</dd>
                </div>
                <div>
                  <dt>{t("Bibliotheek-ID")}</dt>
                  <dd>
                    <code>{s.ID || t("Onbekend")}</code>
                  </dd>
                </div>
              </dl>
              <footer>
                {t(
                  "Deze map bevat de instellingen van je bibliotheek. Verplaats altijd de hele map, inclusief de launchers.",
                )}{" "}
              </footer>
            </article>
          )}
        </div>
      )}
    </>
  );
}
async function boot() {
  try {
    const session = key
      ? await call("session", key)
      : rememberedBrowserSession();
    if (!session) throw Error();
    render(
      <App
        preferences={await call("preferences", session)}
        session={session}
        initial={await call("status", session)}
      />,
      root,
    );
  } catch {
    forgetBrowserSession();
    root.textContent = "Open CarryOnDrive met het startbestand voor je besturingssysteem.";
  }
}
boot();
