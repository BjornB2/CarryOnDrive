import {ReaderPrerequisite, type ReaderPrerequisiteState} from "./reader-prerequisite";
import {AILibrary} from "./ai-library";
import {displayNames, intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale, uiText} from "./i18n.ts";
import {estimate, recommendedMemory, recommendedModel} from "./model-advice";
import {projector, useModels} from "./model-picker";
import {AISourceLink, aiSourceURL} from "./ai-setup";
import {LibraryLink,visitLibrary,type Destination} from "./library-link";
import { SoftwareGuide } from "./software-guide";
import { Wada } from "./wada";
import {Imports} from "./imports";
import {openLoose} from "./document-search";
import { Radio, Packs } from "./radio";
import { MapViewer, IndexStatus } from "./viewer";
import { MapPicker } from "./maps";
import { Search } from "./search";
import { dependencies } from "./dependencies";
import {
  type Series,
  type Geography,
} from "./overview";
import { Integrity } from "./integrity";
import { Updates } from "./updates";
import { useRef, useEffect, useState, useMemo } from "preact/hooks";
import "./wiki.css";

export type Book = {
  UnpackedSize?: number;
  DownloadAvailable?: boolean;
  SourceCodeURL?: string;
  LegacyMap?: boolean;
  ManualOnly?: boolean;
  StreetIndex?: string;
  IndexedTiles?: number;
  Issued?: string;
  Platform?: string;
  Purpose?: string;
  AppleDeveloperID?: boolean;
  SoftwareSeries?: string;
  Preferred?: boolean;
  Alternate?: boolean;
  Description?: string;
  Author?: string;
  Publisher?: string;
  License?: string;
  Rights?: string;
  Tags?: string;
  Media?: number;

  Category: string;
  Requires?: string;
  Format?: string;
  Country?: string;
  SourceURL?: string;
  Broken?: boolean;
  ID: string;
  Name: string;
  Title: string;
  Language: string;
  Flavour: string;
  Date: string;
  Articles: number;
  Size: number;
  File: string;
};
type State = {
  ReaderPrerequisite?: ReaderPrerequisiteState;
  PackageWarning?: boolean;
  Audit?: { Running: boolean; Error?: string; Items?: { Status: string }[] };
  Notifications?:number; Checking?:boolean; Updates?: unknown[];
  CheckError?: string;
  External?: { Running: boolean };
  Queue?: Book[];
  Pending?: (Book & { Received: number })[];
  Books: Book[];
  Installed: Book[];
  Loose?: Book[]; LocalApps?: Book[];
  Reader: boolean;
  Writable: boolean;
  Updated: string;
  Failures?: { Book: Book; Error: string }[];
  Job: {
    Speed?: number;
    ETA?: number;
    ID: string;
    Status: string;
    Checked: number; NextID?:string; NextReceived?:number; Cancelling?:boolean;
    Received: number;
    Size: number;
    Error: string;
  };
};
import { editionLabel, translate, type Locale } from "./i18n.ts";
import { wikiEN } from "./wiki-en";
export function Wikipedia({
  destination,
  indexPanel,startIndex,
  initialManage,
  catalog,
  home,
  composer,
  driveWritable,
  initialItem,
  initialMap,
  mapPage,
  navigate,

  onManage,
  compose,
  unavailable,
  offline,
  setup,
  prepared,
  target,
  geography,
  preferred,
  locale,
  session,
  free,
  total,
}: {
  startIndex?: boolean;
  indexPanel?: ReturnType<typeof import("./ai-index").useAIIndex>["panel"];
  initialManage: boolean;
  destination?: string;
  catalog: boolean;
  home: boolean;
  composer: ((live: import("./composition").Catalog, installed: Book[], remove: (b: Book) => import("preact").ComponentChildren) => import("preact").ComponentChildren) | null;
  driveWritable: boolean;
  initialItem?:Destination;
  initialMap?: import("./map-target").MapTarget;
  mapPage: boolean;
  navigate: (to: "catalog" | "manage") => void;

  onManage: () => void;
  compose: () => void;
  unavailable: string[];
  offline: boolean;
  setup: boolean;
  prepared: () => void;
  target?: Series;
  geography: Geography;
  preferred: string[];
  locale: Locale;
  session: string;
  free: number;
  total: number;
}) {
  const t = (text: string) => translate(locale, wikiEN, text);
  const message = (text: string) =>
    locale === "nl"
      ? text
      : text
          .split("\n")
          .map((line) =>
            t(line)
              .replace(/^onjuist bereik van /, "Invalid download range from ")
              .replace(
                /^slechts (\d+) van (\d+) ZIM-bestanden zijn controleerbaar$/,
                "Only $1 of $2 ZIM files can be verified",
              ),
          )
          .join("\n");
  const fmt = new Intl.NumberFormat(intlLocales(formatLocale(locale)), {
    maximumFractionDigits: 2,
  });
  const monthFormat = new Intl.DateTimeFormat(intlLocales(locale), {
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });
  const dateFormat = new Intl.DateTimeFormat(intlLocales(locale), {
    dateStyle: "medium",
    timeZone: "UTC",
  });
  function displayDate(value: string, format: Intl.DateTimeFormat) {
    const date = new Date(value);
    return Number.isNaN(date.valueOf()) ? value : format.format(date);
  }
  const names = displayNames(locale, { type: "language" });
  function language(code: string) {
    try {
      return names.of(code) || code;
    } catch {
      return code;
    }
  }
  const size = (n: number, disk = false) =>
    n < 0
      ? t("onbekend")
      : disk || n >= 1e9
        ? (n > 0 && n < 1e7 ? "< " + fmt.format(0.01) : fmt.format(n / 1e9)) +
          " GB"
        : (n > 0 && n < 10000 ? "< " + fmt.format(0.01) : fmt.format(n / 1e6)) +
          " MB";
  const txt = (nl: string, en: string) => (uiPair(locale, nl, en));
  const categories: Record<string, string> = {
    software: "Software",
    lora: "LoRa",
    wikipedia: "Wikipedia",

    textbooks: uiPair(locale, "Studieboeken", "Textbooks"),
    "emergency-plans": uiPair(locale, "Noodplannen", "Emergency plans"),
    ted: "TED",
    devdocs: "DevDocs",
    other: t("Overige content"),
    maps: t("Kaarten"),
    stack_exchange: "Stack Exchange",
    videos: t("Video’s"),
    wikibooks: "Wikibooks",
    wiktionary: t("WikiWoordenboek"),
    wikiquote: "Wikiquote",
    wikisource: "Wikisource",
    zimit: t("Gearchiveerde websites"),
    phet: t("PhET-simulaties"),
    books: t("Boeken"),
    freecodecamp: "freeCodeCamp",
    wikivoyage: "Wikivoyage",
    wikiversity: "Wikiversity",
    vikidia: "Vikidia",
    libretexts: "LibreTexts",
    ifixit: "iFixit",
    mooc: t("Online cursussen"),
    gutenberg: "Project Gutenberg",
    documents: txt("Losse documenten","Local documents"),
  };
  const sourceName = (code: string) =>
    categories[code] || code?.replaceAll("_", " ") || t("Overig");
  const codes = (b: Book) =>
    b.Language.split(",")
      .map((x) => x.trim())
      .filter(Boolean);
  function shortLanguage(b: Book) {
    const values = codes(b);
    if (!values.length) return t("Taal onbekend");
    if (values.length > 2) return fmt.format(values.length) + t(" talen");
    return values.map(language).join(", ");
  }
  const variant = (b: Book) =>
    b.SoftwareSeries
      ? b.Date
      : editionLabel(locale, b.Flavour) || t("Standaard");
  const tag = (b: Book) =>
    b.Name.replace(/^wikipedia_/, "").replaceAll("_", "-") + "-" + b.Flavour;
  const info = (b: Book) => b.ID.startsWith("app:")?["Software/Local",b.Platform,b.Format,txt("Eigen bestand","Personal file")].filter(Boolean).join(" · "):b.ID.startsWith("loose:") ? ["Library/Documents",b.Format,b.Language,b.Tags].filter(Boolean).join(" · ") :
    [
      sourceName(b.Category),
      b.Country,
      b.Format ? b.Publisher : "",
      b.Format,
      b.Flavour ? variant(b) : "",
      b.SoftwareSeries ? kinds[b.Purpose || ""] : shortLanguage(b),
      b.SoftwareSeries
        ? ""
        : b.Format
          ? b.Date
          : displayDate(b.Date, monthFormat),
    ]
      .filter(Boolean)
      .join(" · ");
  const [state, set] = useState<State>(),
    [error, fail] = useState(""),
    [failedCheck, markFailed] = useState<string | null>(null),
    [busy, wait] = useState(""),
    [choice, choose] = useState(""),
    [selectedIDs, setSelectedIDs] = useState<string[]>([]),
    [chosenLanguages, setLanguages] = useState<string[] | null>(null),
    [source, pick] = useState(destination==="software"?"software":""),
    [query, search] = useState(""),
    [flavour, version] = useState(""),
    [link, manual] = useState("");
  useEffect(() => {
    window.dispatchEvent(new Event("drive-change"));
  }, [state?.Installed, Math.floor((state?.Job.Received ?? 0) / 50_000_000)]);
  const [tool, openTool] = useState<"audit" | "updates" | "index" | null>(startIndex?"index":null);
  const [item] = useState(initialItem);
  const [mapRequest] = useState(initialMap);
  const jumped = useRef(false);
  useEffect(()=>{
    if(!item || !state || jumped.current || mapPage) return;
    const node=document.getElementById("library-"+item.ID);
    if(node){
      jumped.current=true;
      node.focus({preventScroll:true});
      node.scrollIntoView({block:"center"});
    }
  },[state,item,mapPage]);
  const manage = initialManage;
  const [localSearch, searchLocal] = useState("");
  const [downloadQueueOpen,setDownloadQueueOpen]=useState(false);
  const downloadQueueRef=useRef<HTMLDetailsElement>(null);
  const downloadAreaRef=useRef<HTMLDivElement>(null);
  const [revealDownloadQueue,setRevealDownloadQueue]=useState(false);
  const [installedOnly, showInstalled] = useState(false);
  const [ai,setAI]=useState(false);
  const [aiView,setAIView]=useState<"carryondrive"|"engines"|"models">("carryondrive");
  const libraryAI=aiView!=="carryondrive";

  const [browse, showCatalog] = useState(setup || catalog || !!target);
  const kiwixDown = offline || unavailable.includes("Kiwix");

  const [cancelling, askCancel] = useState<Book | null>(null);
  const cancelModal = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (cancelling) cancelModal.current?.showModal();
  }, [cancelling]);
  const [removing, confirmRemoval] = useState<Book | null>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (removing) dialog.current?.showModal();
  }, [removing]);
  const books = state?.Books || [],
    installed = state?.Installed || [],
    job = state?.Job;
  const [method,setMethod]=useState(destination==="files"?1:0)
  const adding = manage && browse && !composer;
  const mode = state?.Writable ? method : 0;
  const own = adding && mode !== 0;
  const forcedLocal = (!ai && offline) || !(state?.Writable ?? driveWritable);
  const local = adding && !own && (installedOnly || forcedLocal);
  const canAdd = adding && !own && !local;
  const dashboard = manage && !composer && !adding;
  const openList = () => {
    if (composer) return navigate("catalog");
    showCatalog(true);
    window.scrollTo(0, 0);
  };
  const back = () => {
    if (composer) return navigate("manage");
    showInstalled(false);
    setMethod(0);
    showCatalog(false);
    window.scrollTo(0, 0);
  };
  const hasZim = books.some((b) => !b.Format);
  useEffect(() => {
    if (
      state &&
      !hasZim &&
      source === "wikipedia" &&
      books.some((b) => b.Format)
    )
      pick("emergency-plans");
  }, [state, hasZim, source]);
  const active = job?.Status === "downloading" || job?.Status === "verifying";
  const [platform, setPlatform] = useState("");
  const [purpose, setPurpose] = useState("");
  const [radio, setRadio] = useState(destination==="radio" || item?.Purpose==="radio");
  const [maps, setMaps] = useState(destination==="map-downloads");
  const aiHardware = useModels(session, ai);
  const builtinAI:Book[]=[...books.filter(b=>b.Purpose==="ai"),...(aiHardware?.Packages||[]).filter(f=>f.Name.startsWith("ai-library-model-")).flatMap(f=>{const b=books.find(b=>b.ID===f.ID);return b?[{...b,Purpose:"ai",Name:f.Name,Title:f.Title}]:[]})];
  const recommendedAI = recommendedModel(builtinAI.filter(b=>!isRuntimeName(b.Name)),aiHardware,locale==="nl");
  function isRuntimeName(name:string){return name.startsWith("ai-llama-")||name==="ai-embed-qwen3"||name==="ai-mlx-arm64"||name.startsWith("ai-vision-")}

  const softwareCatalog = source === "software";
  const kinds: Record<string, string> = {
    browser: txt("Webbrowsers", "Web browsers"),
    radio: txt("Mesh en radio", "Mesh and radio"),
    geo: txt("Kaarten en GPS", "Maps and GPS"),
    os: txt("Besturingssystemen", "Operating systems"),
    recovery: txt("Herstelmedia", "Recovery media"),
    usb: txt("USB en SD-kaarten", "USB and SD cards"),
    cad: txt("3D-ontwerp", "3D design"),
    print: txt("3D-printen", "3D printing"),
  };
  const [writerChoices, setWriterChoices] = useState<Record<string, string>>({});
  const writerID = writerChoices[choice] || "";
  const setWriterID = (id: string) => setWriterChoices(old => ({ ...old, [choice]: id }));
  const isImage = (b?: Book) =>
    b?.Purpose === "os" || b?.Purpose === "recovery";
  const radioHelp = (
    <a
      class="usb-help"
      href={"/radio.html#" + locale}
      target="_blank"
      rel="noopener noreferrer"
    >
      {txt("Radiohandleiding", "Radio guide")}
    </a>
  );
  const usbHelp = (
    <a
      class="usb-help"
      href={"/usb.html#" + locale}
      target="_blank"
      rel="noopener noreferrer"
    >
      {txt("USB-handleiding", "USB guide")}
    </a>
  );
  const selected = books.find((b) => b.ID === choice);
  const pending = state?.Pending || [];
  const saved = pending.find((b) => b.ID === choice);
  const queue = state?.Queue || [];
  const queued = new Set(queue.map((b) => b.ID));
  useEffect(()=>{
    if(!revealDownloadQueue)return;
    if(!queue.length && !pending.length && !active){if(!busy)setRevealDownloadQueue(false);return}
    const node=downloadQueueRef.current||downloadAreaRef.current;
    if(!node){if(!busy)setRevealDownloadQueue(false);return}
    const frame=requestAnimationFrame(()=>{node.scrollIntoView({block:"start"});(downloadQueueRef.current?.querySelector("summary")||downloadAreaRef.current)?.focus({preventScroll:true});setRevealDownloadQueue(false)});
    return ()=>cancelAnimationFrame(frame);
  },[revealDownloadQueue,state,busy]);
  useEffect(()=>{if(queue.length<2)setDownloadQueueOpen(false)},[queue.length<2]);
  const failures = (state?.Failures || []).filter(
    ({ Book: b }) => !queued.has(b.ID),
  );
  const failedIDs = new Set(failures.map(({ Book: b }) => b.ID));
  const maintenance = !!state?.Audit?.Running || !!state?.External?.Running;
  const queueBusy = !!busy || maintenance || !state?.Writable;
  const detailsDialog = useRef<HTMLDialogElement>(null);
  const [detail, showDetail] = useState<Book | null>(null);
  useEffect(() => {
    if (detail && detailsDialog.current) {
      detailsDialog.current.showModal();
      detailsDialog.current.scrollTop = 0;
    }
  }, [detail]);
  const sourceDetails = (b: Book) => (
    <button type="button" class="wk-source-link" onClick={() => showDetail(b)}>
      {txt("Broninformatie", "Source details")}
    </button>
  );
  function metadata(item: Book) {
    const fromCatalog = books.find(
      (book) => book.ID === item.ID && book.File === item.File,
    );
    const b = { ...item, ...fromCatalog };
    const local = installed.find(
      (book) => book.ID === item.ID && book.File === item.File,
    );
    const unknown = txt("Niet vermeld", "Not listed");
    const flags = b.Tags?.split(";") || [];
    const index = flags.includes("_ftindex:yes")
      ? txt("Volledige tekst", "Full text")
      : flags.includes("_ftindex:no")
        ? txt("Geen volledige tekstindex", "No full-text index")
        : unknown;
    const values = item.Format
      ? [
          [txt("Uitgever", "Publisher"), item.Publisher || unknown],
          [txt("Versie", "Version"), item.Date],
          ...(item.SoftwareSeries ? [[txt("Controle bij downloaden en opslaan", "Checks on download and save"),
            item.AppleDeveloperID
              ? txt("SHA-256 en Apple Developer ID van de uitgever", "SHA-256 and publisher’s Apple Developer ID")
              : txt("SHA-256. De handtekening van de uitgever wordt niet gecontroleerd.", "SHA-256. The publisher’s signature is not checked."),
          ]] : []),
          [
            txt("Land", "Country"),
            item.Country || txt("Internationaal", "International"),
          ],
          [txt("Bestand", "File"), item.Format + " · " + size(item.Size)],
          [
            txt("Herkomst", "Source"),
            item.SourceURL || txt("Lokale bibliotheek", "Local library"),
          ],
          [
            txt("Licentie en rechten", "Licence and rights"),
            item.License ||
              txt(
                "Controleer de rechten bij de uitgever voor je dit deelt.",
                "Check with the publisher before sharing.",
              ),
          ],
        ]
      : [
          [txt("Maker", "Creator"), b.Author || sourceName(b.Category)],
          [txt("Uitgever", "Publisher"), b.Publisher || unknown],
          [
            txt("Publicatiedatum", "Publication date"),
            b.Issued ? displayDate(b.Issued, dateFormat) : unknown,
          ],
          [
            txt("Catalogusdatum", "Catalogue date"),
            displayDate(b.Date, dateFormat),
          ],
          [
            txt("Lokale editie", "Local edition"),
            local ? displayDate(local.Date, dateFormat) : txt("Nee", "No"),
          ],
          [
            txt("Artikelen", "Articles"),
            b.Articles > 0 ? fmt.format(b.Articles) : unknown,
          ],
          [
            txt("Mediabestanden", "Media files"),
            b.Media != null ? fmt.format(b.Media) : unknown,
          ],
          [txt("Zoekindex", "Search index"), index],
          [
            txt("Licentie en rechten", "Licence and rights"),
            [b.License, b.Rights].filter(Boolean).join(" · ") ||
              txt(
                "Niet vermeld door Kiwix. Raadpleeg de rechteninformatie in het archief.",
                "Not listed by Kiwix. Check the rights information in the archive.",
              ),
          ],
          [txt("Bestand", "File"), item.File + " · " + size(item.Size)],
          [
            txt("Herkomst", "Source"),
            "Kiwix · download.kiwix.org/zim/" + item.Category + "/",
          ],
        ];
    return (
      <>
        <div class="wk-title">
          <h2 id="wk-source-heading">{item.Title}</h2>
          <button autoFocus onClick={() => detailsDialog.current?.close()}>
            {txt("Sluiten", "Close")}
          </button>
        </div>
        <small>{info(item)}</small>
        {b.Description && <p>{b.Description}</p>}
        <dl>
          {values.map(([k, v]) => (
            <div key={k}>
              <dt>{k}</dt>
              <dd>{v}</dd>
            </div>
          ))}
          {aiSourceURL(b) && <div><dt>{txt("Broncode", "Source code")}</dt><dd><AISourceLink file={b} locale={locale}/></dd></div>}
        </dl>
      </>
    );
  }
  const actionIcon = (d: string) => (
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path d={d} />
    </svg>
  );
  const cancelControl = (b: Book) => (
    <button
      type="button"
      class="wk-remove wk-queue-icon"
      aria-label={txt("Download annuleren", "Cancel download") + " · " + b.Title}
      title={txt("Download annuleren", "Cancel download")}
      disabled={queueBusy}
      onClick={() => askCancel(b)}
    >
      {actionIcon("M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7")}
    </button>
  );
  const eta = (seconds: number) => {
    const time = Math.ceil(seconds);
    if (time < 60) return time + " s";
    if (time < 3600) return Math.ceil(time / 60) + " min";
    return (
      Math.floor(time / 3600) +
      txt(" u ", " h ") +
      Math.floor((time % 3600) / 60) +
      " min"
    );
  };
  const planned = queue.reduce((total, b) => {
    const part = pending.find((p) => p.ID === b.ID);
    return (
      total +
      (b.UnpackedSize || 0) +
      (job?.ID === b.ID
        ? job.Size - job.Received
        : (part?.Size ?? b.Size) - (part?.Received ?? 0))
    );
  }, 0);
  const current =
    queue.find((b) => b.ID === job?.ID) ||
    pending.find((b) => b.ID === job?.ID) ||
    books.find((b) => b.ID === job?.ID);
  const installedIDs = new Set(installed.map((b) => b.ID));
  const isRuntime=(b:Book)=>b.Name.startsWith("ai-llama-")||b.Name.startsWith("ai-indexer-")||b.Name==="ai-nomic-embed-text-v15"||b.Name==="ai-embed-qwen3"||b.Name==="ai-mlx-arm64"||b.Name.startsWith("ai-vision-");
  const ollamaMac = (state?.Books || []).some(b => b.SourceURL?.startsWith("https://registry.ollama.ai/") && b.Name.endsWith("-mlx"));
  const availableRuntime = (b:Book) => !ollamaMac || !["ai-mlx-arm64", "ai-llama-mac-arm64"].includes(b.Name);
  const missingRuntimes=(state?.Books||[]).filter(b=>b.Purpose==="ai"&&availableRuntime(b)&&isRuntime(b)&&!b.Name.startsWith("ai-indexer-")&&b.Name!=="ai-nomic-embed-text-v15"&&!installedIDs.has(b.ID)&&!queued.has(b.ID));
  const deps = selected?.Requires
    ? dependencies(books)(selected)
    : { required: [], missing: [] };
  const writers = isImage(selected)
    ? books.filter(
        (b) =>
          b.Purpose === "usb" &&
          (b.Publisher === "balenaEtcher" ||
            (b.Name === "rufus-portable-win-x64" &&
              ["ubuntu-desktop-x64", "systemrescue-x64"].includes(
                selected!.Name,
              ))),
      )
    : [];
  const plugin=selected?.Name.startsWith("bambu-") && selected.Date==="02.09.02.65"
    ?books.find(b=>b.Name==="bambu-network-"+selected.Platform?.toLowerCase() && b.Date==="02.09.02.50"):undefined;
  const slicers=selected?.Name.startsWith("solidcraft-")?books.filter(b=>{
    if(b.Purpose!=="print"||b.Platform!==selected.Platform||b.Name.startsWith("bambu-network-"))return false;
    const arm=/arm64|apple-silicon/.test(selected.Name);
    return b.Name.endsWith("universal") || (arm ? b.Name.endsWith("arm64") : b.Name.endsWith("x64") || b.Name.endsWith("intel"));
  }):[];
  const companions=plugin?[plugin]:slicers.length?slicers:writers;
  const writer = companions.find(
    (b) => b.ID === writerID && !installedIDs.has(b.ID) && !queued.has(b.ID),
  );
  const writerBytes = writer
    ? Math.max(
        0,
        writer.Size - (pending.find((b) => b.ID === writer.ID)?.Received ?? 0),
      )
    : 0;
  const extra =
    writerBytes +
    deps.required.reduce(
      (n, b) => n + (installedIDs.has(b.ID) || queued.has(b.ID) ? 0 : b.Size),
      0,
    );
  const added =
    extra +
    (selected && !queued.has(choice) && !installedIDs.has(choice)
      ? Math.max(
          0,
          (saved?.Size ?? selected.Size) -
            (job?.ID === choice && active
              ? job.Received
              : (saved?.Received ?? 0)),
        )
      : 0);
  const [provider, setProvider] = useState("");
  const originOf = (b: Book) =>
    b.Format ? b.Publisher || "CarryOnDrive" : "Kiwix";
  const availableBooks = useMemo(
    () =>
      books.filter((b) =>
        offline
          ? b.Format === "TXT"
          : b.Purpose !== "radio" && b.Purpose!=="ai" &&
            b.Category !== "maps" && b.Format !== "PMTILES" &&
            (b.Category === "software") === softwareCatalog && !["ai-file","ai-set"].includes(b.Purpose||""),
      ),
    [offline, books, softwareCatalog],
  );
  const providers = useMemo(
    () =>
      [...new Set(availableBooks.map(originOf))].sort((a, b) =>
        a.localeCompare(b, locale),
      ),
    [availableBooks, locale],
  );
  const filtered = useMemo(
    () =>
      provider
        ? availableBooks.filter((b) => originOf(b) === provider)
        : availableBooks,
    [provider, availableBooks],
  );
  const counts = useMemo(() => {
    const next = new Map<string, number>();
    for (const book of filtered)
      next.set(book.Category, 1 + (next.get(book.Category) || 0));
    return [...next.entries()].sort(([a], [b]) =>
      sourceName(a).localeCompare(sourceName(b), locale),
    );
  }, [filtered, locale]);
  const scope = useMemo(
    () => filtered.filter((b) => !source || b.Category === source),
    [filtered, source],
  );
  const languages = useMemo(
    () =>
      [...new Set(availableBooks.flatMap(codes))].sort((a, b) =>
        language(a).localeCompare(language(b), locale),
      ),
    [availableBooks, locale],
  );
  const [software, showSoftware] = useState(item?.Category==="software");
  const [readingSource, pickReading] = useState("");
  const preferenceKey = JSON.stringify(preferred);
  useEffect(() => {
    setLanguages(null);
  }, [preferenceKey]);
  function filter(next: string[]) {
    setLanguages(next);
    changes();
  }
  const results = useRef<HTMLDivElement>(null);
  const followed = useRef(false);
  function openSeries(s: Series) {
    const savedSeries=s.Installed && installed.find(b=>b.Name===s.Name);
    if(savedSeries) return visitLibrary(savedSeries);
    showInstalled(false); setMethod(0); setMaps(false); setRadio(false);
    showCatalog(true);
    setProvider("");
    pick(s.Category);
    search(s.Name);
    version("");
    filter(s.Language.split(",").map((c) => c.trim()));
    requestAnimationFrame(() => {
      results.current?.scrollIntoView({ block: "start" });
      results.current?.focus({ preventScroll: true });
    });
  }
  useEffect(() => {
    if (!followed.current && target && books.length) {
      followed.current = true;
      openSeries(target);
    }
  }, [target, books]);
  const selectedLanguages = chosenLanguages ?? preferred;
  const ordered = [
    ...new Set([
      ...preferred.filter((c) => selectedLanguages.includes(c)),
      ...selectedLanguages,
    ]),
  ];
  const group = (b: Book) =>
    b.SoftwareSeries
      ? ordered.length
      : ordered.findIndex((code) => codes(b).includes(code));
  const priority = (b: Book) => {
    const index = preferred.findIndex((c) => codes(b).includes(c));
    return index < 0 ? preferred.length : index;
  };
  const editions = (b: Book) =>
    installed.filter((x) => x.SoftwareSeries === b.SoftwareSeries);
  const recommended = (b: Book) =>
    books.find((x) => x.SoftwareSeries === b.SoftwareSeries);
  const shown = manage
    ? local ? installed.filter(b => {
        if(["ai-file","ai-set"].includes(b.Purpose||""))return false;
        if(b.Purpose==="ai")return ai; if(ai)return false;
        if (b.Purpose === "radio") return radio;
        if (radio) return false;
        if (b.Category === "maps" || b.Format === "PMTILES") return maps;
        return !maps && (b.Category === "software") === softwareCatalog;
      }) : installed
    : [...installed,...(state?.Loose||[]),...(state?.LocalApps||[])].filter(
        (b) =>
          b.Purpose !== "radio" && !["ai-file","ai-set"].includes(b.Purpose||"") &&
          b.Category !== "maps" && b.Format !== "PMTILES" &&
          (b.Category === "software") === software &&
          (b.ID===item?.ID || (!b.Alternate && (!software || b.Preferred))) &&
          [
            b.Title,b.Platform,b.Date,b.Tags,b.Language,
            b.Name,
            b.Publisher,
            b.File,
            sourceName(b.Category),
            b.Format ? "" : "Kiwix",
          ]
            .join(" ")
            .toLowerCase()
            .includes(localSearch.trim().toLowerCase()),
      );
  const categoryOf = (b: Book) => (b.Purpose === "radio" ? "lora" : b.Category);
  const groups = [...new Set(shown.map(categoryOf))].sort((a, b) =>
    sourceName(a).localeCompare(sourceName(b), locale),
  );
  const usage = dashboard
    ? groups
        .map((category) => {
          const editions = installed.filter((b) => categoryOf(b) === category);
          return {
            category,
            count: editions.length,
            bytes: editions.reduce((sum, b) => sum + b.Size, 0),
          };
        })
        .sort((a, b) => b.bytes - a.bytes)
    : [];
  const libraryBytes = usage.reduce((sum, row) => sum + row.bytes, 0);
  const reading = groups.includes(readingSource) ? readingSource : "";
  const lists = groups.filter((c) => !reading || reading === c);
  const matches = scope.filter(
    (b) =>
      (!softwareCatalog ||
        ((!platform || b.Platform === platform) &&
          (!purpose || b.Purpose === purpose))) &&
      (!flavour || b.Flavour === flavour) &&
      [
        b.Title,
        b.Name,
        b.File,
        b.SoftwareSeries ? b.Description : "",
        b.Publisher,
        b.Country,
        b.Format,
        sourceName(b.Category),
        /^wikipedia_[^_]+_medicine$/.test(b.Name) ? "WikiMed" : "",
      ]
        .join(" ")
        .toLowerCase()
        .includes(query.trim().toLowerCase()),
  );
  const rows = matches
    .filter((b) => b.SoftwareSeries || !ordered.length || group(b) >= 0)
    .sort(
      (a, b) =>
        (softwareCatalog ? 0 : group(a) - group(b)) ||
        (a.SoftwareSeries && a.SoftwareSeries === b.SoftwareSeries
          ? books.indexOf(a) - books.indexOf(b)
          : 0) ||
        a.Title.localeCompare(b.Title, locale) ||
        a.Size - b.Size,
    );
  async function request(
    action: string,
    id?: string,
    extra?: Record<string, unknown>,
  ) {
    const res = await fetch("/api/wiki/" + action, {
      method: "POST",
      headers: { "X-Session": session },
      body:
        action === "batch"
          ? JSON.stringify(extra?.ids)
          : extra
            ? JSON.stringify({ ...extra, ID: id })
            : id
              ? JSON.stringify({
                  ID: id,
                  ConfirmFile: action === "delete" ? removing?.File : undefined,
                })
              : undefined,
    });
    if (!res.ok)
      throw Error((await res.text()).trim() || "De opdracht is mislukt.");
    return res.json();
  }
  async function run(
    action: string,
    id?: string,
    extra?: Record<string, unknown>,
  ) {
    if (busy) return;
    const tab = action === "open" ? window.open("about:blank", "_blank") : null;
    if (tab) tab.opener = null;
    fail("");
    wait(action);
    manual("");
    try {
      if (action==="open" && id?.startsWith("loose:")){
        const file=state?.Loose?.find(b=>b.ID===id)
        if(!file)throw Error()
        await openLoose(tab,file,session,Number(extra?.article)||0)
        return
      }
      if (action === "setup" && !offline) {
        const initial: State = await request("state");
        set(initial);
        if (!initial.Writable) return;
        const problems: string[] = [];
        for (const step of ["reader", "refresh"] as const) {
          if (
            step === "reader"
              ? initial.Reader
              : initial.Books?.some((b) => !b.Format)
          )
            continue;
          wait(step);
          try {
            const result = await request(step);
            set(step === "reader" ? await request("state") : result);
          } catch (e) {
            const label =
              step === "reader"
                ? txt("Kiwix-lezer", "Kiwix reader")
                : txt("Catalogus", "Catalogue");
            problems.push(
              label +
                " · " +
                (e instanceof Error
                  ? message(e.message)
                  : t("Controleer de verbinding.")),
            );
          }
        }
        fail(problems.join(" · "));
        if (!problems.length) prepared();
        return;
      }
      if (
        id?.startsWith("document:") &&
        (action === "open" || action === "delete" || action === "prefer")
      ) {
        const res = await fetch("/api/packages", {
          method: "POST",
          headers: { "X-Session": session },
          body: JSON.stringify({
            Action: action === "delete" ? "remove" : action,
            ID: id,
            Confirm: action === "delete",
          }),
        });
        if (!res.ok)
          throw Error(
            txt(
              "Controleer de schijf en vernieuw de bibliotheek.",
              "Check the drive and refresh the library.",
            ),
          );
        if (action === "open") {
          const url = URL.createObjectURL(await res.blob());
          const location = typeof extra?.article==="string" && /^\d+$/.test(extra.article) ? url+"#page="+extra.article : url;
          if (tab) tab.location.replace(location);
          else manual(location);
          setTimeout(() => URL.revokeObjectURL(url), 120000);
        } else set(await request("state"));
        return;
      }
      const reply = await request(action, id, extra);
      if (action==="cancel" && reply?.Job && reply.Job.ID===job?.ID && active) {
        set(old=>old && old.Job.ID===reply.Job.ID ? {...old, ...reply,
          Pending: reply.Job.Cancelling ? old.Pending : old.Pending?.filter(b=>b.ID!==id)} : old);
        return;
      }
      if (action === "open") {
        const url = new URL(reply.URL);
        if (url.protocol !== "http:" || url.hostname !== "127.0.0.1")
          throw Error(t("Geen lokaal leesadres ontvangen."));
        url.searchParams.set("userlang", locale);
        if (typeof extra?.article === "string")
          url.hash +=
            "/" + extra.article.split("/").map(encodeURIComponent).join("/");
        if (tab) tab.location.replace(url.href);
        else manual(url.href);
      } else {
        const next: State =
          action === "refresh" || action === "state"
            ? reply
            : await request("state");
        set(next);
        if (action === "download" || action === "batch") {
          choose("");
          const submitted = new Set<string>(action === "download" ? id ? [id] : [] : Array.isArray(extra?.ids) ? extra.ids : []);
          setSelectedIDs(old => old.filter(id => !submitted.has(id)));
        }
        if (action === "refresh") markFailed(null);
        if (action === "refresh")
          choose((id) => (next.Books.some((book) => book.ID === id) ? id : ""));
      }
    } catch (e) {
      tab?.close();
      if (action === "refresh") markFailed(state?.Updated ?? "");
      fail(e instanceof Error ? e.message : t("Controleer de verbinding."));
    } finally {
      wait("");
    }
  }
  const indexing = installed.some((b) => b.StreetIndex === "loading");
  useEffect(() => {
    void run(setup && !offline ? "setup" : "state");
  }, [session]);
  useEffect(() => {
    if (!active || (busy && !["cancel","remove"].includes(busy))) return;
    let alive = true;
    let timer: number;
    async function poll() {
      try {
        const progress = await request("progress");
        if (alive) {
          if (
            !indexing && !state?.ReaderPrerequisite?.Running &&
            progress.ID === job?.ID &&
            ["downloading", "verifying"].includes(progress.Status)
          )
            set((old) => (old ? { ...old, Job: progress } : old));
          else {
            const next = await request("state");
            if (alive) set(next);
          }
        }
      } catch {
        if (alive) fail(t("De voortgang kon niet worden opgehaald."));
      }
      if (alive) timer = window.setTimeout(poll, 1200);
    }
    timer = window.setTimeout(poll, 700);
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [active, busy, session, job?.ID, indexing, state?.ReaderPrerequisite?.Running]);
  useEffect(() => {
    if (active || busy) return;
    let alive = true;
    let timer: number;
    const interval =
      state?.Checking || indexing || state?.ReaderPrerequisite?.Running ||
      job?.Status === "paused" ||
      state?.Audit?.Running ||
      state?.External?.Running
        ? 1200
        : 30000;
    async function refresh() {
      try {
        const delta = await request("activity");
        if (!alive) return;
        if ((delta.Audit.Running || delta.External?.Running) && !state?.ReaderPrerequisite?.Running) {
          set((old) =>
            old
              ? { ...old, Audit: delta.Audit, External: delta.External }
              : old,
          );
        } else {
          const next = await request("state");
          if (alive) set(next);
        }
      } catch {
        if (alive) fail(t("De voortgang kon niet worden opgehaald."));
      }
      if (alive) timer = window.setTimeout(refresh, interval);
    }
    timer = window.setTimeout(refresh, tool==="updates"?1200:interval);
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [
    active,
    busy,
    session,
    indexing,
    job?.Status,
    state?.Checking,tool,state?.External?.Running,state?.ReaderPrerequisite?.Running,
    state?.Audit?.Running,
  ]);
  const disable = queueBusy || active;
  const maintenanceDialog = useRef<HTMLDialogElement>(null);
  useEffect(()=>{if(tool==="audit"&&manage)maintenanceDialog.current?.showModal()},[tool,manage]);
  useEffect(()=>{if(!manage)openTool(null)},[manage]);
  const issues =
    state?.Audit?.Items?.filter((item) => item.Status !== "ok").length || 0;
  const auditLabel = uiPair(locale, "Bestandscontrole", "File integrity");
  const closeLabel = uiPair(locale, "Sluiten", "Close");
  const changes = () => choose("");
  const volatileAI=(b?:Book)=>!!b&&b.Purpose==="ai"&&!installedIDs.has(b.ID)&&/\/(latest|nightly|daily|autobuild)\//.test((b.SourceURL||"").toLowerCase());
  const offlineBook = (b?: Book) =>
    !!b &&
    (b.DownloadAvailable === false || (b.Format === "TXT" ? false : offline || unavailable.includes(originOf(b))));
  const required = planned + added > 0 ? planned + added + 2 * 1024 * 1024 : 0;
  const selectedBooks = selectedIDs.map(id => books.find(b => b.ID === id)).filter((b): b is Book => !!b);
  const batchBooks = new Map<string, Book>();
  const batchMissing = selectedIDs.filter(id => !books.some(b => b.ID === id));
  const expand = dependencies(books);
  const addBatch = (b: Book) => {
    if (installedIDs.has(b.ID) || queued.has(b.ID)) return;
    const needs = expand(b);
    batchMissing.push(...needs.missing);
    for (const dep of [...needs.required, b]) {
      if (!installedIDs.has(dep.ID) && !queued.has(dep.ID)) batchBooks.set(dep.ID, dep);
    }
  };
  for (const b of selectedBooks) {
    if (installedIDs.has(b.ID) || queued.has(b.ID)) continue;
    addBatch(b);
    const companionID = writerChoices[b.ID];
    if (companionID) {
      const companion = books.find(b => b.ID === companionID);
      if (companion) addBatch(companion);
      else batchMissing.push(companionID);
    }
  }
  const batchItems = [...batchBooks.values()];
  const batchBytes = batchItems.reduce((sum, b) => sum + Math.max(0, b.Size - (pending.find(p => p.ID === b.ID)?.Received || 0)), 0);
  const batchRequired = planned + batchBytes + batchItems.reduce((sum, b) => sum + (b.UnpackedSize || 0), 0) + 2 * 1024 * 1024;
  const batchUnavailable = batchItems.some(b => offlineBook(b));
  const batchDisabled = queueBusy || !batchItems.length || batchMissing.length > 0 || batchUnavailable || free < batchRequired;

  const tasks = manage ? (
    <div class="wk-download-tasks" ref={downloadAreaRef} tabIndex={-1} aria-label={txt("Downloadwachtrij","Download queue")}>
      {(busy==="cancel"||busy==="remove"||job?.Cancelling)&&<p role="status">{txt("Wachtrij bijwerken…","Updating queue…")}</p>}
      {job &&
        !(job.Status === "error" && failedIDs.has(job.ID)) &&
        ["paused", "error", "downloading", "verifying"].includes(
          job.Status,
        ) && (
          <section class="wk-progress">
            <div class="wk-title">
              <b>
                {current?.Title || "Kiwix"}
                {current && " · " + variant(current)}
              </b>
              {job.Status === "downloading" ? (
                <button disabled={!!busy || !state?.Writable} onClick={() => run("pause")}>
                  {t("Pauzeren")}
                </button>
              ) : !active && current ? (
                <button
                  disabled={disable || offlineBook(current)}
                  onClick={() => run("download", job.ID)}
                >
                  {current?.Format === "PDF"
                    ? txt("Opnieuw ophalen", "Download again") +
                      " · " +
                      size(current.Size)
                    : job.Status === "paused"
                      ? t("Hervatten")
                      : t("Opnieuw proberen")}
                </button>
              ) : null}
            </div>
            <progress
              aria-label={t("Downloadvoortgang")}
              max={job.Size || 1}
              value={job.Status === "verifying" ? job.Checked : job.Received}
            />
            <small role="status">
              {job.Status === "verifying"
                ? t("Integriteit controleren")
                : job.Status === "downloading" && job.Received === job.Size
                  ? txt("Opslaan in bibliotheek","Saving to library")
                  : job.Status === "paused"
                    ? t("Gepauzeerd")
                    : job.Status === "error"
                      ? t("Download gestopt")
                      : locale === "en"
                        ? "Downloading"
                        : t("Downloaden")}{" "}
              · {size(job.Status === "verifying" ? job.Checked : job.Received)}{" "}
              {t("van")} {size(job.Size)}
            </small>
            {job.Status === "downloading" && job.Received < job.Size && (
              <small class="wk-speed">
                {(job.Speed ?? 0) > 0
                  ? size(job.Speed!) + "/s"
                  : txt("Snelheid onbekend", "Speed unknown")}{" "}
                ·{" "}
                {(job.ETA ?? 0) > 0
                  ? txt("Nog ongeveer ", "About ") +
                    eta(job.ETA!) +
                    txt("", " left")
                  : txt("Resterende tijd onbekend", "Time remaining unknown")}
              </small>
            )}
            {current && (
              <div class="wk-task-actions">{cancelControl(current)}</div>
            )}
            {job.Error && <p role="alert">{message(job.Error)}</p>}
          </section>
        )}
      {job?.Status === "done" && job.Error && (
        <p role="alert">{message(job.Error)}</p>
      )}
      {queue.length > 0 && !active && queue[0].ID !== current?.ID && !failedIDs.has(queue[0].ID) && (
        <div class="wk-title"><b>{queue[0].Title}</b>{cancelControl(queue[0])}</div>
      )}
      {queue.length > 1 && (
        <details ref={downloadQueueRef} class="wk-progress wk-download-queue" open={downloadQueueOpen}
          onToggle={e=>setDownloadQueueOpen(e.currentTarget.open)}>
          <summary>{txt("Wachtende downloads","Waiting downloads")} ({queue.length - 1})
            <small>{size(queue.slice(1).reduce((sum,b)=>sum+Math.max(0,b.Size-Math.max(pending.find(p=>p.ID===b.ID)?.Received||0,job?.NextID===b.ID?job.NextReceived||0:0)),0))} {txt("resterend","remaining")}</small>
          </summary>
          {downloadQueueOpen && <div class="wk-queue-items" tabIndex={0} role="region" aria-label={txt("Wachtende downloads","Waiting downloads")}>
          {queue.slice(1).map((b, i) => (
            <div key={b.ID} class="wk-title wk-queue-row">
              <div>
                <b>
                  {i + 1}. {b.Title}
                </b>
                <br />
                <small>
                  {info(b)} · {size(b.Size)}
                </small>
              {job?.NextID===b.ID&&<div>
              <progress max={b.Size} value={job.NextReceived||0} aria-label={t("Downloadvoortgang")}/>
              <small>{job.NextReceived===b.Size?txt("Wacht op controle","Awaiting verification"):t("Downloaden")} · {size(job.NextReceived||0)} / {size(b.Size)}</small>
              </div>}
              </div>
              <div class="wk-task-actions">
                <button
                  disabled={queueBusy || i === 0}
                  class="wk-queue-icon"
                  title={txt("Omhoog", "Move up")}
                  aria-label={txt("Omhoog", "Move up") + " · " + b.Title}
                  onClick={() => run("up", b.ID)}
                >
                  {actionIcon("M12 20V4m-7 7 7-7 7 7")}
                </button>
                <button
                  disabled={queueBusy || i === queue.length - 2}
                  class="wk-queue-icon"
                  title={txt("Omlaag", "Move down")}
                  aria-label={txt("Omlaag", "Move down") + " · " + b.Title}
                  onClick={() => run("down", b.ID)}
                >
                  {actionIcon("M12 4v16m-7-7 7 7 7-7")}
                </button>
                {cancelControl(b)}
              </div>
            </div>
          ))}</div>}
        </details>
      )}
      {failures.map(({ Book: b, Error: error }) => (
        <section class="wk-progress" key={b.ID}>
          <b>{b.Title}</b>
          <small>
            {info(b)} · {size(b.Size)}
          </small>
          <p role="alert">{message(error || t("Download gestopt"))}</p>
          <div class="wk-task-actions">
            <button
              disabled={queueBusy || offlineBook(b)}
              onClick={() => run("download", b.ID)}
            >
              {b.Format === "PDF"
                ? txt("Opnieuw ophalen", "Download again") +
                  " · " +
                  size(b.Size)
                : t("Opnieuw proberen")}
            </button>
            {cancelControl(b)}
          </div>
        </section>
      ))}
      {pending
        .filter(
          (b) => b.ID !== job?.ID && !queued.has(b.ID) && !failedIDs.has(b.ID),
        )
        .map((b) => (
          <section key={b.ID} class="wk-progress">
            <div class="wk-title">
              <b>
                {b.Title} · {variant(b)}
              </b>
              <button
                disabled={!!busy || !state?.Writable || offlineBook(b)}
                onClick={() => run("download", b.ID)}
              >
                {queue.length ? t("In wachtrij zetten") : t("Hervatten")}
              </button>
            </div>
            <small>
              {t("Gepauzeerd")} · {size(b.Received)} {t("van")} {size(b.Size)}
            </small>
            <div class="wk-task-actions">{cancelControl(b)}</div>
          </section>
        ))}
    </div>
  ) : null;
  const installedByID = new Map(installed.map(b => [b.ID,b]));
  function removeButton(item: Book) {
    const b = installedByID.get(item.ID);
    return b ? (
      <button type="button" class="wk-remove"
        disabled={!!busy || !state?.Writable || maintenance}
        data-testid={"wiki-delete-" + tag(b)}
        aria-label={t("Verwijderen") + " · " + b.Title + " · " + b.Date}
        onClick={() => confirmRemoval(b)}>
        {t("Verwijderen")}
      </button>
    ) : null;
  }
  function radioPanel(catalog: boolean) {
    return (
      <div class="radio-library">
      <Radio
        offline={offline}
        savedBrowsers={installed.filter(b=>!b.Broken && b.Purpose==="browser" && /^(brave|chrome)-/.test(b.SoftwareSeries || "")).map(b=>b.Title)}
        browsers={()=>{
          setRadio(false);setMaps(false);changes();
          if(catalog){pick("software");setProvider("");setPlatform("");setPurpose("browser");search("");version("");}
          else{showSoftware(true);pickReading("");searchLocal("");}
        }}
        catalog={catalog}
        session={session}
        locale={locale}
        disabled={queueBusy}
        budget={Math.max(0, free - planned - 2097152)}
        size={size}
      />
      <Wada item={item} removeButton={removeButton}
        budget={Math.max(0, free - planned - 2097152)}
        remaining={b=>Math.max(0,b.Size-(pending.find(p=>p.ID===b.ID)?.Received??0))}
        batch={ids=>run("batch",undefined,{ids})} catalog={catalog} session={session} locale={locale}
        items={catalog?books:installed} saved={installedIDs} queued={queued} size={size}
        canAdd={b=>!queueBusy&&!offlineBook(b)}
        download={b=>run("download",b.ID)}/>
      </div>
    );
  }
  function aiPanel(){return <div class="ai-panel"><nav class="ai-purpose-tabs" aria-label={txt("AI-catalogus","AI catalogue")}>{([
                ["carryondrive",txt("CarryOnDrive-modellen","CarryOnDrive models")],
                ["engines",txt("AI-programma’s","AI programs")],
                ["models",txt("Losse modellen","Separate models")]
              ] as const).map(([view,label])=><button aria-pressed={aiView===view} onClick={()=>{setAIView(view);if(view==="carryondrive")window.dispatchEvent(new Event("ai-change"))}}>{label}</button>)}</nav><div hidden={libraryAI}><div class="wk-local"><p>{txt("Download modellen voor chatten en vragen over je bibliotheek in CarryOnDrive. Kies je standaardmodel via de bestaande AI-instellingen.","Download models for chat and questions about your library in CarryOnDrive. Choose your default model in the existing AI settings.")}</p>
              <p>{ollamaMac ? txt("Kies op deze Mac een Ollama MLX-model voor tekst en foto’s. GGUF kun je downloaden voor Windows en Linux.","Choose an Ollama MLX model for text and photos on this Mac. You can download GGUF for Windows and Linux.") : txt("Kies een model voor je computer. De benodigde software wordt automatisch meegenomen.","Choose a model for your computer. Required software is included automatically.")}</p>
              <details><summary>{txt("Over het geheugenadvies", "About memory guidance")}</summary><p>{txt("RAM voor AI is het geschatte modelverbruik zonder het besturingssysteem. Aanbevolen totaal RAM is een voorzichtige indicatie voor de hele computer, inclusief ruimte voor het besturingssysteem en andere apps. De modelaanbeveling gebruikt het totale RAM, niet het momenteel vrije geheugen. Contextlengte beïnvloedt het werkelijke verbruik; voldoende RAM garandeert geen snelheid.", "RAM for AI estimates model usage excluding the operating system. Recommended total RAM is conservative guidance for the whole computer, including headroom for the operating system and other apps. The model recommendation uses total RAM, not currently available memory. Context length affects actual usage; sufficient RAM does not guarantee speed.")}</p></details>
              {[false,true].map(engine=><section><h3>{engine?"Runtimes":txt("Taalmodellen","Language models")}</h3>
              {builtinAI.filter(b=>availableRuntime(b)&&isRuntime(b)===engine&&(!local||installedIDs.has(b.ID))).map(b=>{
                const ollama = b.SourceURL?.startsWith("https://registry.ollama.ai/") && ["ai-qwen-35-2b-mlx","ai-qwen-35-4b-mlx","ai-qwen-35-9b-mlx"].includes(b.Name);
                const required=dependencies(books)(b).required.filter(x=>!installedIDs.has(x.ID)&&!queued.has(x.ID));
                const missing=[...new Map([...(!engine&&!ollama?missingRuntimes.filter(x=>!x.Name.startsWith("ai-vision-")||x.Name===projector(b.Name)):[]),...required].map(x=>[x.ID,x])).values()];
                const group=[...missing,b];
                const add=missing.find(x=>x.Name===projector(b.Name));
                const amount=group.reduce((v,x)=>v+x.Size-(pending.find(y=>y.ID===x.ID)?.Received||0),0);
                const working=group.reduce((v,x)=>v+(x.UnpackedSize||0),0);
                const requiredAmount=required.reduce((v,x)=>v+x.Size+(x.UnpackedSize||0)-(pending.find(y=>y.ID===x.ID)?.Received||0),0);
                return <div class="wk-row" key={b.ID}><div><b>{b.Title}</b><small>{b.Publisher} · {size(b.Size)} · {b.Platform} · {b.License}</small>
                {!!b.UnpackedSize && <small>{txt("Tijdelijke werkruimte", "Temporary working space")} · {size(b.UnpackedSize!)}</small>}
                {b.DownloadAvailable===false && !installedIDs.has(b.ID) && <small>{txt("Beschikbaar na publicatie van de release", "Available after release publication")}</small>}
                {!engine && (b.Name.startsWith("ai-qwen-")||b.Name.startsWith("ai-library-model-")) && <>
                  {recommendedAI?.Name === b.Name && <small class="catalog-model-recommendation">{txt("Aanbevolen voor deze computer", "Recommended for this computer")}</small>}
                  <small class="catalog-model-memory">{txt("RAM voor AI", "RAM for AI")} ≈ {fmt.format(estimate(b))}{" "}{uiText("GB ·")}{" "}{txt("Aanbevolen totaal RAM", "Recommended total RAM")}: {recommendedMemory(b)} GB {txt("of meer", "or more")}</small>
                  {b.Name.endsWith("-mlx") && <small class="catalog-model-platform">{txt("Voor Apple Silicon (M-processor) · werkt niet op Intel Mac, Windows of Linux", "For Apple Silicon (M processor) · does not run on Intel Mac, Windows or Linux")}</small>}
                </>}{sourceDetails(b)}</div>
                {installedIDs.has(b.ID)?<div>{b.Name.startsWith("ai-library-model-")?<span>{txt("Aanwezig · gedeeld model","Present · shared model")}</span>:<LibraryLink book={b} locale={locale}/>}{required.length>0?<button disabled={queueBusy||required.some(offlineBook)||free-planned-2097152<requiredAmount||required.some(volatileAI)} onClick={()=>run("batch",undefined,{ids:required.map(x=>x.ID)})}>{txt("Benodigde AI-onderdelen", "Required AI components")} · {size(required.reduce((sum,x)=>sum+x.Size,0))}</button>:!engine&&add&&<button disabled={queueBusy||offlineBook(add)||free-planned-2097152<add.Size} onClick={()=>run("batch",undefined,{ids:[add.ID]})}>{txt("Fotoanalyse toevoegen","Add photo analysis")} · {size(add.Size)}</button>}{removeButton(b)}</div>:<button disabled={queueBusy||group.some(x=>offlineBook(x)||volatileAI(x))||queued.has(b.ID)||free-planned-2097152<amount+working} onClick={()=>run("batch",undefined,{ids:group.map(x=>x.ID)})}>{queued.has(b.ID)?t("In wachtrij"):t("Downloaden")+" · "+size(amount)}</button>}</div>
              })}</section>)}</div></div><div hidden={!libraryAI}><AILibrary onQueued={()=>void run("state")} showQueue={()=>{setDownloadQueueOpen(true);setRevealDownloadQueue(true);void run("state")}} tab={aiView==="models"?"models":"engines"} active={libraryAI} installedOnly={local} session={session} locale={locale} offline={offline} free={free-planned} writable={!!state?.Writable}/></div></div>}
  function sections(catalog: boolean) {
    const activeApps = catalog ? softwareCatalog : software;
    return (
      <nav
        class={catalog ? "lib-sections catalog-sections" : "lib-sections"}
        aria-label={
          catalog
            ? txt("Losse content", "Individual items")
            : txt("Bibliotheek", "Library")
        }
      >
        {[false, true].map((apps) => (
          <button
            class="lib-side"
            aria-pressed={!ai && !radio && !maps && activeApps === apps}
            onClick={() => {
              if (!ai && !radio && !maps && apps === activeApps) return;
              setAI(false);
              setRadio(false);
              setMaps(false);
              if (catalog) {
                pickReading("");
                pick(apps ? "software" : "");
                setProvider("");
                setPlatform("");
                setPurpose("");
                search("");
                version("");
                changes();
                return;
              }
              showSoftware(apps);
              searchLocal("");
              pickReading("");
            }}
          >
            {actionIcon(
              apps
                ? "M3 4H21V17H3ZM8 21H16M12 17V21"
                : "M5 2H14L19 7V22H5ZM14 2V7H19M9 12H15M9 16H15",
            )}
            {apps ? "Software" : txt("Documenten", "Documents")}
          </button>
        ))}
        {catalog && (
          <button
            class="lib-side"
            aria-pressed={maps}
            onClick={() => {
              setRadio(false);
              setAI(false);setMaps(true);
              changes();
              pickReading("");
            }}
          >
            {actionIcon(
              "M2 5L9 2L15 5L22 2V19L15 22L9 19L2 22ZM9 2V19M15 5V22",
            )}
            {txt("Kaarten", "Maps")}
          </button>
        )}{" "}
        <button
          class="lib-side radio-link"
          aria-pressed={radio}
          onClick={() => {
            setMaps(false);
            setAI(false);setRadio(true);
            changes();
            pickReading("");
            searchLocal("");
          }}
        >
          {actionIcon(
            "M12 12v10M9 22h6M9 8a3 3 0 1 0 6 0a3 3 0 1 0-6 0M6 3a8 8 0 0 0 0 11M18 3a8 8 0 0 1 0 11",
          )}{" "}{uiText("LoRa")}{" "}</button>
      {catalog&&<button class="lib-side" aria-pressed={ai} onClick={()=>{setAI(true);setRadio(false);setMaps(false);pickReading("");changes()}}>
 {actionIcon("M5 5H19V19H5ZM9 9H15V15H9ZM9 2V5M15 2V5M9 19V22M15 19V22M2 9H5M2 15H5M19 9H22M19 15H22")}
 AI</button>}
      </nav>
    );
  }
  if (mapPage)
    return (
      <div class="wiki">
        <div class="wk-title">
          <h1>{txt("Kaarten", "Maps")}</h1>
        </div>
        {state ? (
          <MapViewer request={mapRequest} item={item} water={installed.filter(b=>b.Category==="maps"&&b.Format==="GZ"&&!b.Alternate)}
            books={installed.filter((b) => !b.Alternate && b.Format === "PMTILES")}
            session={session}
            locale={locale}
          />
        ) : (
          <p>{txt("Kaarten laden…", "Loading maps…")}</p>
        )}
      </div>
    );
  return (
    <div class="wiki">
      <dialog
        class="wk-dialog wk-metadata"
        aria-labelledby="wk-source-heading"
        ref={detailsDialog}
        onClose={() => showDetail(null)}
      >
        {detail && metadata(detail)}
      </dialog>
      {home && active && job && <section class="wk-progress">
        <div class="wk-title"><b>{job.Status==="verifying" ? txt("Controleren","Verifying") : txt("Downloaden","Downloading")} · {current?.Title || job.ID}</b>
          <button onClick={()=>navigate("manage")}>{txt("Wachtrij","Queue")} ({queue.length})</button>
        </div>
        <progress aria-label={t("Downloadvoortgang")} max={job.Size || 1} value={job.Status==="verifying" ? job.Checked : job.Received}/>
      </section>}
      {home ? (
        <Search
          packages={[...installed,...(state?.LocalApps||[])]}
          session={session}
          txt={txt}
          books={[...installed,...(state?.Loose||[])].filter(
            (b) => !b.Alternate && b.Category !== "software" && b.Category !== "maps" && b.Format !== "PMTILES",
          )}
          ready={!!state}
          reader={!!state?.Reader}
          busy={!!busy}
          open={(id, article) =>
            run("open", id, article ? { article } : undefined)
          }
          info={info}
        />
      ) : (
        <div class="wk-title">
          <h1>
            {manage ? txt("Content beheren", "Manage content") : t("Bibliotheek")}
          </h1>
        </div>
      )}
      {manage && total > 0 && free >= 0 && (
        <section class="capacity" aria-busy={!state} data-total={total}>
          <div aria-hidden="true">
            <i style={{ width: ((total - free) * 100) / total + "%" }} />
            <i
              style={{ width: (Math.min(free, planned) * 100) / total + "%" }}
            />
          </div>
          <span>
            {size(total - free, true)} {txt("bezet", "used")} ·{" "}
            {size(planned, true)} {txt("gereserveerd", "reserved")}
          </span>
          <b>
            {size(Math.max(0, free - planned), true)}{" "}
            {txt("vrij van", "free of")} {size(total, true)}
          </b>
        </section>
      )}
      {manage && (
        <>
          <nav
            class="wk-tabs drive-tabs" onClickCapture={e=>{if(!(e.target as Element).closest("[data-testid=tool-updates]"))openTool(null)}}
            aria-label={txt("Content beheren", "Manage content")}
          >
            <button aria-pressed={tool!=="index"&&tool!=="updates"&&dashboard} onClick={back}>
              {actionIcon(
                "M3 3H10V10H3ZM14 3H21V10H14ZM3 14H10V21H3ZM14 14H21V21H14Z",
              )}{" "}
              {txt("Overzicht", "Overview")}
            </button>
            {!offline && (state?.Writable ?? driveWritable) && (
              <>
                <button
                  class="plan-open"
                  aria-pressed={tool!=="index"&&tool!=="updates"&&!!composer}
                  onClick={compose}
                >
                  {actionIcon(
                    "M3 7H8M13 7H21M3 17H13M18 17H21M8 5H13V9H8ZM13 15H18V19H13Z",
                  )}
                  <span>{txt("Themapakketten", "Theme packs")}</span>
                </button>
              </>
            )}
            <button aria-pressed={tool!=="index"&&tool!=="updates"&&adding} onClick={openList}>
              {actionIcon("M5 2H14L19 7V22H5ZM14 2V7H19M9 12H15M9 16H15")}
              <span>{txt("Losse content", "Individual items")}</span>
            </button>
            <button aria-pressed={tool==="index"} onClick={()=>openTool("index")} disabled={!state}>
              {actionIcon("M4 5a8 3 0 1 0 16 0a8 3 0 1 0 -16 0M4 5v14a8 3 0 0 0 16 0V5M4 12a8 3 0 0 0 16 0")}
              {txt("AI-index","AI index")}
            </button>
            <button
              disabled={!state}
              aria-haspopup="dialog"
              data-testid="tool-audit"
              onClick={() => openTool("audit")}
            >
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <path d="M12 2 3 6v5q0 7 9 11 9-4 9-11V6Z M8 12l3 3 5-6" />
              </svg>
              {auditLabel}
              {state?.Audit?.Running
                ? "…"
                : issues
                  ? " (" + issues + ")"
                  : state?.Audit?.Error
                    ? " !"
                    : ""}
            </button>
            {(
              <button
                disabled={!state}
                aria-pressed={tool==="updates"}
                data-testid="tool-updates"
                onClick={() => openTool("updates")}
              >
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M20 5v6h-6M4 19v-6h6M20 11A8 8 0 0 0 5 8M4 13a8 8 0 0 0 15 3" />
                </svg>{" "}{uiText("Updates")}{" "}{state?.Checking || state?.External?.Running || busy === "refresh"
                  ? "…"
                  : state?.Notifications
                    ? " (" + state?.Notifications + ")"
                    : state?.CheckError || failedCheck === state?.Updated
                      ? " !"
                      : ""}
              </button>
            )}
          </nav>
          {installed
            .filter(
              (b) => b.StreetIndex === "loading" || b.StreetIndex === "error",
            )
            .map((b) => (
              <IndexStatus book={b} locale={locale} key={b.ID} />
            ))}
          {tool==="index"&&state&&indexPanel?.(installed,state,offline)}
          {tool!=="index"&&tool!=="updates"&&dashboard && (
            <div class="management">
              <section class="inventory">
                <h2>{txt("Opslag per categorie", "Storage by category")}</h2>
                {state &&
                  (installed.length ? (
                    <>
                      <p>
                        {txt("Edities", "Editions")}{" "}
                        <strong>{installed.length}</strong> ·{" "}
                        {txt("Categorieën", "Categories")}{" "}
                        <strong>{groups.length}</strong> ·{" "}
                        {txt("Totaal", "Total")}{" "}
                        <strong>{size(libraryBytes)}</strong>
                      </p>
                      <ul>
                        {usage.map(({ category, count, bytes }) => (
                          <li key={category}>
                            <span>
                              {sourceName(category)} ({count})
                            </span>
                            <strong>{size(bytes)}</strong>
                            <div aria-hidden="true">
                              <i
                                style={{
                                  width:
                                    (100 * bytes) / Math.max(1, libraryBytes) +
                                    "%",
                                }}
                              />
                            </div>
                          </li>
                        ))}
                      </ul>
                    </>
                  ) : (
                    <p>
                      {txt(
                        "Er staan nog geen documenten op deze schijf.",
                        "There are no documents on this drive yet.",
                      )}
                    </p>
                  ))}
              </section>
              <section class="task-column">
                <h2>{t("Wachtrij")}</h2>
                {state &&
                  !queue.length &&
                  !pending.length &&
                  !state.Failures?.length &&
                  !active && (
                    <p>
                      {txt(
                        "Geen downloads in de wachtrij.",
                        "No downloads queued.",
                      )}
                    </p>
                  )}
                {tasks}
              </section>
            </div>
          )}
        </>
      )}

      {manage&&tool==="index"?null:manage&&state&&tool==="updates"?<>{error&&<p role="alert">{message(error)}</p>}<Updates offline={offline} tasks={tasks} failed={failedCheck===state.Updated} state={state} locale={locale} run={run} busy={busy} free={free-planned}/></>:<>
      {manage &&
        !local && !own && !(canAdd && (softwareCatalog || maps || radio || ai)) &&
        !kiwixDown &&
        state?.Writable &&
        !hasZim &&
        !busy && (
          <button
            disabled={disable||state?.Checking}
            data-testid="wiki-refresh"
            onClick={() => run("refresh")}
          >
            {busy === "refresh"||state?.Checking
              ? t("Ophalen…")
              : txt("Kiwix-catalogus ophalen", "Get Kiwix catalogue")}
          </button>
        )}
      {composer && state && <>
        {(queue.length>0 || active || pending.length>0 || !!state.Failures?.length) && <section class="task-column">
          <h2>{t("Wachtrij")}</h2>
          {tasks}
        </section>}
        {composer({...state,Queue:state.Queue??null,Pending:state.Pending??null},installed,removeButton)}
      </>}
      {adding && <nav class="own-nav" aria-label={txt("Losse content","Individual items")}>
        {[txt("Catalogus","Catalogue"),txt("Eigen bestanden","My files"),txt("Map controleren","Check folder")].map((label,i)=>
          (i===0 || state?.Writable) && <button aria-pressed={mode===i} onClick={()=>setMethod(i)}>{label}</button>)}
        {!own && <label class="installed-filter">
          <input type="checkbox" checked={local} disabled={forcedLocal}
            onChange={e=>{showInstalled(e.currentTarget.checked);pickReading("");changes();}} />
          {txt("Alleen geïnstalleerd","Installed only")}
        </label>}
      </nav>}
 {own&&state?.Writable&&<Imports t={txt} session={session} scan={mode===2} files={[...state.Loose||[],...state.LocalApps||[]]} refresh={async()=>{const next:State=await request("state");set(next);return [...next.Loose||[],...next.LocalApps||[]]}}/>}
      {!manage &&
        state &&
        installed.some((b) => !b.Format) &&
        !state.Reader && (
          <p>
            {t("Haal de Kiwix-lezer op via Beheren om deze edities te openen.")}
          </p>
        )}
      {state && !own && !radio && !maps && !softwareCatalog && !ai &&
        (manage || installed.some(b => !b.Format)) && (
          <ReaderPrerequisite state={state.ReaderPrerequisite} locale={locale}
            offline={offline} writable={state.Writable} busy={!!busy || disable}
            install={() => run("reader-prerequisite")} />
        )}
      {(busy === "reader" || (busy === "refresh" && !hasZim)) && (
        <p role="status">
          {busy === "reader"
            ? t("Lezer ophalen…")
            : txt("Kiwix-catalogus ophalen…", "Getting the Kiwix catalogue…")}
        </p>
      )}
      {!state && !error && <p role="status">{t("Bibliotheek openen…")}</p>}
      {error && !(offline && setup) && (
        <p role="alert">
          {message(error)}{" "}
          {!state && (
            <button onClick={() => run("state")}>
              {t("Opnieuw proberen")}
            </button>
          )}
        </p>
      )}
      {books.some((b) => b.Broken) && (
        <p role="alert">
          {txt("Ontbrekend of beschadigd", "Missing or damaged")} ·{" "}
          {books
            .filter((b) => b.Broken)
            .map((b) => b.Title)
            .join(", ")}
          .{" "}
          {txt(
            "Kies de titel in Content beheren om het bestand te herstellen.",
            "Select the title in Manage content to repair the file.",
          )}
        </p>
      )}
      {state?.PackageWarning && (
        <p role="alert">
          {txt(
            "Controleer het lokale landpakket in Config/catalog/country.json.",
            "Check the local country package in Config/catalog/country.json.",
          )}
        </p>
      )}
      {!home &&
        (manage
          ? canAdd && !radio && !maps && source === "emergency-plans"
          : !radio &&
            !maps &&
            !software &&
            installed.some((b) => b.Category === "emergency-plans") &&
            (!reading || reading === "emergency-plans")) && (
          <p>
            {txt(
              "Opgeslagen noodplannen zijn ook zonder app te openen via START-HERE.html in de bibliotheekmap.",
              "Open saved emergency plans without the app via START-HERE.html in the library folder.",
            )}
          </p>
        )}
      {manage &&
        !local && !own && !(canAdd && (softwareCatalog || maps || radio || ai)) &&
        state &&
        !state.Reader &&
        !busy &&
        !kiwixDown && (
          <section class="wk-title">
            <div>
              <b>{t("Kiwix-lezer voor deze computer")}</b>
              <small>
                {t(
                  "Eenmalig ophalen bij Kiwix. Blijft in de map Apps op deze schijf.",
                )}
              </small>
            </div>
            {state.Writable && (
              <button disabled={disable} onClick={() => run("reader")}>
                {busy === "reader" ? t("Lezer ophalen…") : t("Lezer ophalen")}
              </button>
            )}
          </section>
        )}
      {!manage && link && (
        <a href={link} target="_blank" rel="noopener noreferrer">
          {t("Open de lokale lezer")}
        </a>
      )}
      {manage && state && tool === "audit" && (
        <dialog
          ref={maintenanceDialog}
          class="wk-dialog wk-maintenance"
          aria-label={auditLabel}
          onClose={() => openTool(null)}
          onClick={(e) => {
            if (e.target === e.currentTarget) e.currentTarget.close();
          }}
        >
          <div class="wk-tool-body">
            <button
              class="wk-close"
              aria-label={closeLabel}
              onClick={() => maintenanceDialog.current?.close()}
            >
              ×
            </button>
            {error && <p role="alert">{message(error)}</p>}
            {(
              <Integrity
                offline={kiwixDown}
                state={state}
                locale={locale}
                run={run}
                busy={busy}
                free={free}
              />
            )}
          </div>
        </dialog>
      )}
      {!home && (!manage || local) && !(manage && ai) && (
        <div class="lib-grid">
          {sections(manage)}
          {!manage && radio ? (
            radioPanel(false)
          ) : !manage && !software && !installed.some(b=>b.Category!=="software"&&b.Category!=="maps"&&b.Format!=="PMTILES"&&b.Purpose!=="radio") && !state?.Loose?.length ? (
            <section class="empty">
              <p>
                {txt(
                  "Er staan nog geen documenten op deze schijf.",
                  "There are no documents on this drive yet.",
                )}
              </p>
              {driveWritable && (
                <button onClick={onManage}>
                  {txt(
                    "Voeg je eerste documenten toe",
                    "Add your first documents",
                  )}
                </button>
              )}
            </section>
          ) : (
            <div class="wk-local">
              {local && radio && <Packs local catalog={false} session={session} disabled={queueBusy} budget={0} size={n=>size(n)} t={txt}/>}
              <div class="lib-row">
                {!manage && (
                  <h2>
                    {software ? "Software" : txt("Documenten", "Documents")} (
                    {shown.length})
                  </h2>
                )}
                {(manage || !software) && (
                  <label class="wk-source">
                    {manage && txt("Categorie", "Category")}
                    <select
                      value={reading}
                      aria-label={txt("Categorie", "Category")}
                      onChange={(e) => pickReading(e.currentTarget.value)}
                    >
                      <option value="">
                        {txt("Alle categorieën", "All categories")} (
                        {shown.length})
                      </option>
                      {groups.map((c) => (
                        <option key={c} value={c}>
                          {sourceName(c)} (
                          {shown.filter((b) => categoryOf(b) === c).length})
                        </option>
                      ))}
                    </select>
                  </label>
                )}
              </div>
              {!manage && !software && !localSearch && <p class="scope">{txt("Zet losse PDF-, EPUB- en TXT-bestanden in Library/Documents om ze hier te lezen en vanaf de voorpagina te doorzoeken.","Place PDF, EPUB and TXT files in Library/Documents to read them here and search them from the home page.")}</p>}
              {!manage && software && (
                <p>
                  {txt(
                    "Sla een kopie op je computer op. Het origineel blijft in de map Software op deze schijf.",
                    "Save a copy on your computer. The original stays in the Software folder on this drive.",
                  )}
                </p>
              )}
              {!manage && (
                <div class="library-input">
                  {actionIcon(
                    "M20 20L16 16M10 3a7 7 0 1 1 0 14 7 7 0 1 1 0-14",
                  )}
                  <input
                    type="search"
                    aria-label={
                      software
                        ? txt("Software filteren", "Filter software")
                        : txt("Documenten filteren", "Filter documents")
                    }
                    placeholder={txt(
                      "Filter op titel, bron of bestandsnaam…",
                      "Filter by title, source or filename…",
                    )}
                    value={localSearch}
                    onInput={(e) => searchLocal(e.currentTarget.value)}
                  />
                </div>
              )}
              {!shown.length && !(local && radio) && (
                <p role="status">
                  {software && !localSearch
                    ? txt(
                        "Nog geen software. Kies Content beheren → Losse content.",
                        "No software yet. Go to Manage content → Individual items.",
                      )
                    : txt("Geen lokale resultaten.", "No local results.")}
                </p>
              )}
              {lists.map((c) => (
                <div key={c} class="wk-source-list">
                  {(manage || !software) && <h2>{sourceName(c)}</h2>}
                  {shown
                    .filter((b) => categoryOf(b) === c)
                    .sort(
                      (a, b) =>
                        priority(a) - priority(b) ||
                        a.Title.localeCompare(b.Title, locale) ||
                        a.Size - b.Size,
                    )
                    .map((b) => (
                      <div class="wk-row" id={"library-"+b.ID} tabIndex={-1} key={b.ID} data-installed={b.Name}>
                        <div>
                          <b>
                            {b.Title}
                            {(b.SoftwareSeries||b.Alternate||b.Preferred) && b.Date && " · " + b.Date}
                          </b>
                          {b.Category === "software" && b.Description && (
                            <span class="software-description">
                              {b.Description}
                            </span>
                          )}
                          {manage && (b.Purpose!=="radio" || /^(wadamesh-|radio-cli-)/.test(b.Name)) && <LibraryLink book={b} locale={locale}/>}
                          <small>
                            {info(b)} · {size(b.Size)}
                          </small>
                          {manage&&!b.SoftwareSeries&&b.Preferred&&<small>{txt("Actieve versie","Active version")}</small>}
                          {manage&&b.Alternate&&<button disabled={!!busy||!state?.Writable} onClick={()=>run("activate-edition",b.ID)}>{busy==="activate-edition"?txt("Controleren…","Checking…"):txt("Deze versie gebruiken","Use this version")}</button>}
                          {b.SoftwareSeries &&
                            (manage ? (
                              b.Preferred && (
                                <small>
                                  {txt("Voorkeursversie", "Preferred version")}
                                </small>
                              )
                            ) : (
                              <>
                                {editions(b).length > 1 && (
                                  <label>
                                    {txt(
                                      "Voorkeursversie",
                                      "Preferred version",
                                    )}{" "}
                                    <select
                                      value={b.ID}
                                      disabled={!!busy || !state?.Writable}
                                      onChange={(e) =>
                                        run("prefer", e.currentTarget.value)
                                      }
                                    >
                                      {editions(b).map((x) => (
                                        <option value={x.ID}>{x.Date}</option>
                                      ))}
                                    </select>
                                  </label>
                                )}
                                {recommended(b) &&
                                  !installedIDs.has(recommended(b)!.ID) && (
                                    <small>
                                      {txt(
                                        "Beschikbaar via Losse content",
                                        "Available via Individual items",
                                      )}{" "}
                                      · {recommended(b)!.Date}
                                    </small>
                                  )}
                              </>
                            ))}
                          <SoftwareGuide book={b} locale={locale}/>
                          {!manage && b.SoftwareSeries && (
                            <code class="software-path" dir="ltr">
                              {b.File}
                            </code>
                          )}
                          {!b.ID.startsWith("loose:")&&!b.ID.startsWith("app:")&&sourceDetails(b)}
                          {b.Purpose === "radio" && <> · {radioHelp}</>}
                          {(isImage(b) || b.Purpose === "usb") && (
                            <> · {usbHelp}</>
                          )}
                        </div>
                        {manage ? (
                          removeButton(b)
                        ) : b.Category === "software" ? (
                          <form
                            method="post"
                            action="/api/software-copy"
                            target="_blank"
                            rel="noopener"
                          >
                            <input
                              type="hidden"
                              name="session"
                              value={session}
                            />
                            <input type="hidden" name="id" value={b.ID} />
                            <button
                              type="submit"
                              class="switch"
                              disabled={!!busy}
                            >
                              {txt("Kopie opslaan", "Save a copy")}
                            </button>
                          </form>
                        ) : (
                          <button
                            class="switch"
                            disabled={!!busy || (!b.Format && !state?.Reader)}
                            data-testid={"wiki-open-" + tag(b)}
                            onClick={() => run("open", b.ID)}
                          >
                            {t("Offline lezen")}
                          </button>
                        )}
                      </div>
                    ))}
                </div>
              ))}
            </div>
          )}{" "}
        </div>
      )}
      {manage && (
        <>
          <dialog
            ref={dialog}
            class="wk-dialog"
            aria-labelledby="remove-title"
            onClose={() => confirmRemoval(null)}
          >
            {removing && (
              <>
                <h2 id="remove-title">
                  {t("Editie van de schijf verwijderen?")}
                </h2>
                <b>{removing.Title}</b>
                <small>
                  {info(removing)} · {size(removing.Size)}
                </small>
                {!removing.Format && <p>{removing.File}</p>}
                <p>
                  {removing.Format
                    ? txt(
                        "Dit bestand wordt definitief van deze schijf verwijderd.",
                        "This file will be permanently removed from this drive.",
                      )
                    : t(
                        "Het bestand wordt definitief verwijderd. Als deze editie openstaat, sluit de lezer.",
                      )}
                </p>
                <div class="wk-title">
                  <button autoFocus onClick={() => dialog.current?.close()}>
                    {t("Annuleren")}
                  </button>
                  <button
                    class="wk-danger"
                    disabled={!!busy || !state?.Writable || maintenance || !installedIDs.has(removing.ID)}
                    onClick={() => {
                      void run("delete", removing.ID);
                      dialog.current?.close();
                    }}
                  >
                    {t("Definitief verwijderen")}
                  </button>
                </div>
              </>
            )}
          </dialog>
          <dialog
            class="wk-dialog"
            ref={cancelModal}
            aria-labelledby="cancel-transfer-title"
            onClose={() => askCancel(null)}
          >
            {cancelling && (
              <>
                <h2 id="cancel-transfer-title">
                  {txt(
                    "Download definitief annuleren?",
                    "Cancel this download permanently?",
                  )}
                </h2>
                <b>{cancelling.Title}</b>
                <small>{info(cancelling)}</small>
                <p>{cancelling.File}</p>
                <p>
                  {txt(
                    "Het gedownloade deel wordt gewist. Als je deze editie later wilt downloaden, begin je opnieuw.",
                    "Any partial download will be deleted. If you download this edition later, you will start over.",
                  )}
                </p>
                <div class="wk-title">
                  <button
                    autoFocus
                    onClick={() => cancelModal.current?.close()}
                  >
                    {txt("Terug", "Back")}
                  </button>
                  <button
                    class="wk-danger"
                    disabled={queueBusy || installedIDs.has(cancelling.ID)}
                    onClick={() => {
                      void run("cancel", cancelling.ID, {
                        ID: cancelling.ID,
                        ConfirmFile: cancelling.File,
                      });
                      cancelModal.current?.close();
                    }}
                  >
                    {txt("Definitief annuleren", "Cancel permanently")}
                  </button>
                </div>
              </>
            )}
          </dialog>
          {!composer && !dashboard && !own && tasks}
          {canAdd &&
            !offline &&
            state &&
            !hasZim &&
            !busy &&
            !radio &&
            !maps &&
            source !== "software" &&
            source !== "textbooks" &&
            source !== "emergency-plans" && (
              <p class="lead">
                {t(
                  "Haal de catalogus online op voor Wikipedia, reisgidsen, boeken en andere content. Je kiest daarna zelf welk ZIM-bestand je downloadt.",
                )}
              </p>
            )}
          {(canAdd || local && ai) && state && (
            <div class="lib-grid">
              {sections(true)}
              {ai && aiPanel()}
              {radio && !offline && radioPanel(true)}
              {maps && !offline && (
                <MapPicker removeButton={removeButton}
                  books={books}
                  installed={installedIDs}
                  queued={queued}
                  pending={pending}
                  budget={Math.max(0, free - planned)}
                  disabled={!!busy || !state?.Writable || maintenance}
                  locale={locale}
                  submit={(ids) => run("batch", undefined, { ids })}
                />
              )}
              <div class="catalog-list" hidden={maps || radio || ai}>
                {softwareCatalog ? (
                  <p class="wk-meta">
                    {txt("Bronnen", "Sources")} ·{" "}
                    {new Set(filtered.map((b) => b.Publisher)).size} ·{" "}
                    {txt("Downloads", "Downloads")} · {scope.length} · {usbHelp}
                  </p>
                ) : (
                  <p class="wk-meta">
                    {fmt.format(filtered.length)}{" "}
                    {filtered.length === 1
                      ? txt("editie", "edition")
                      : t("edities")}{" "}
                    · {counts.length}{" "}
                    {counts.length === 1
                      ? txt("categorie", "category")
                      : txt("categorieën", "categories")}
                    {state?.Updated &&
                      t(" · bijgewerkt ") +
                        displayDate(state.Updated, dateFormat)}
                  </p>
                )}
                <div
                  class={
                    softwareCatalog
                      ? "wk-controls software-controls"
                      : "wk-controls"
                  }
                  tabIndex={-1}
                  ref={results}
                >
                  <label>
                    {txt("Bron", "Source")}
                    <select
                      aria-label={txt("Bron", "Source")}
                      value={provider}
                      onChange={(e) => {
                        const next = e.currentTarget.value;
                        setProvider(next);
                        setPlatform("");
                        setPurpose("");
                        if (
                          !softwareCatalog &&
                          next &&
                          !availableBooks.some(
                            (b) =>
                              originOf(b) === next && b.Category === source,
                          )
                        )
                          pick("");
                        version("");
                        changes();
                      }}
                    >
                      <option value="">
                        {txt("Alle bronnen", "All sources")}
                      </option>
                      {providers.map((name) => (
                        <option key={name} value={name}>
                          {name}
                        </option>
                      ))}
                    </select>
                  </label>
                  {!softwareCatalog && (
                    <label>
                      {txt("Categorie", "Category")}
                      <select
                        aria-label={txt("Categorie", "Category")}
                        value={source}
                        onChange={(e) => {
                          pick(e.currentTarget.value);
                          setPlatform("");
                          setPurpose("");
                          version("");
                          changes();
                        }}
                      >
                        <option value="">
                          {txt("Alle categorieën", "All categories")} (
                          {fmt.format(filtered.length)})
                        </option>
                        {counts.map(([code, n]) => (
                          <option key={code} value={code}>
                            {sourceName(code)} ({fmt.format(n)})
                          </option>
                        ))}
                      </select>
                    </label>
                  )}{" "}
                  {softwareCatalog ? (
                    <label>
                      {txt("Platform", "Platform")}
                      <select
                        value={platform}
                        onChange={(e) => {
                          setPlatform(e.currentTarget.value);
                          changes();
                        }}
                      >
                        <option value="">{txt("Alle", "All")}</option>
                        {[...new Set(scope.map((x) => x.Platform || ""))]
                          .filter(Boolean)
                          .sort()
                          .map((v) => (
                            <option value={v}>{kinds[v] || v}</option>
                          ))}
                      </select>
                    </label>
                  ) : (
                    <label>
                      {t("Taal toevoegen")}
                      <select
                        aria-label={t("Taal toevoegen")}
                        value=""
                        onChange={(e) => {
                          const code = e.currentTarget.value;
                          if (code && !selectedLanguages.includes(code))
                            filter([...selectedLanguages, code]);
                          e.currentTarget.value = "";
                        }}
                      >
                        <option value="">{t("Kies een taal")}</option>
                        {languages.map((code) => (
                          <option
                            key={code}
                            disabled={selectedLanguages.includes(code)}
                            value={code}
                          >
                            {language(code)} ({code})
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                  <label>
                    {t("Zoek op titel")}
                    <input
                      type="search"
                      aria-label={t("Zoek op titel")}
                      value={query}
                      placeholder={t("Titel of bestandsnaam")}
                      onInput={(e) => {
                        search(e.currentTarget.value);
                        changes();
                      }}
                    />
                  </label>
                  {softwareCatalog ? (
                    <label>
                      {txt("Soort software", "Software type")}
                      <select
                        value={purpose}
                        onChange={(e) => {
                          setPurpose(e.currentTarget.value);
                          changes();
                        }}
                      >
                        <option value="">{txt("Alle", "All")}</option>
                        {[...new Set(scope.map((x) => x.Purpose || ""))]
                          .filter(Boolean)
                          .sort()
                          .map((v) => (
                            <option value={v}>{kinds[v] || v}</option>
                          ))}
                      </select>
                    </label>
                  ) : (
                    <label>
                      {t("Variant")}
                      <select
                        aria-label={t("Variant")}
                        value={flavour}
                        onChange={(e) => {
                          version(e.currentTarget.value);
                          changes();
                        }}
                      >
                        <option value="">{t("Alle varianten")}</option>
                        {[...new Set(scope.map((b) => b.Flavour))]
                          .filter(Boolean)
                          .sort()
                          .map((v) => (
                            <option value={v}>{editionLabel(locale, v)}</option>
                          ))}
                      </select>
                    </label>
                  )}
                </div>
                {softwareCatalog ? (
                  <p class="wk-meta">
                    {txt(
                      "PC x64 is de computer die je met de stick wilt opstarten. Kies na het selecteren van een image een schrijftool voor de computer waarop je de stick maakt.",
                      "PC x64 is the computer you want to boot. After selecting an image, choose a writer for the computer you use to create the USB drive.",
                    )}
                  </p>
                ) : (
                  <div
                    class="wk-languages"
                    role="group"
                    aria-label={t("Talen")}
                  >
                    <button
                      aria-pressed={!ordered.length}
                      onClick={() => filter([])}
                    >
                      {t("Alle talen")}
                    </button>
                    {[...new Set([...preferred, "nld", "eng", ...ordered])].map(
                      (code) => (
                        <label key={code}>
                          <input
                            type="checkbox"
                            checked={ordered.includes(code)}
                            onChange={() =>
                              filter(
                                ordered.includes(code)
                                  ? ordered.filter((c) => c !== code)
                                  : [...ordered, code],
                              )
                            }
                          />
                          {language(code)}
                        </label>
                      ),
                    )}
                  </div>
                )}
                {selectedIDs.length > 0 && <section class="wk-multiselect" id="wiki-multiselect" tabIndex={-1} aria-label={txt("Geselecteerde bronnen", "Selected sources")}>
                  <div class="wk-multiselect-head">
                    <div><h2>{selectedIDs.length} {selectedIDs.length === 1 ? txt("bron geselecteerd", "source selected") : txt("bronnen geselecteerd", "sources selected")}</h2><p>{txt("Je selectie blijft behouden als je van filter wisselt. Gedeelde onderdelen worden één keer geteld.", "Your selection is kept when you change filters. Shared components are counted once.")}</p></div>
                    <button type="button" disabled={queueBusy} onClick={() => {setSelectedIDs([]);choose("");}}>{txt("Selectie wissen", "Clear selection")}</button>
                  </div>
                  <ul>{selectedIDs.map(id => {
                    const book = books.find(b => b.ID === id);
                    return <li key={id}><span>{book?.Title || id}{installedIDs.has(id) ? " · " + txt("In bibliotheek", "In library") : queued.has(id) ? " · " + t("In wachtrij") : ""}</span><button type="button" disabled={queueBusy} aria-label={txt("Verwijder uit selectie", "Remove from selection") + " · " + (book?.Title || id)} onClick={() => {setSelectedIDs(old => old.filter(x => x !== id));if(choice === id)choose("");}}>{txt("Uit selectie", "Remove")}</button></li>;
                  })}</ul>
                  <div class="wk-multiselect-total"><span>{txt("Extra download", "Additional download")} · <b>{size(batchBytes)}</b>{batchItems.length > 0 && <small>{batchItems.length} {txt("unieke bestanden · benodigde onderdelen inbegrepen", "unique files · required components included")}</small>}</span><button type="button" class="switch" data-testid="wiki-download-selected" disabled={batchDisabled} onClick={() => run("batch", undefined, {ids: batchItems.map(b => b.ID)})}>{txt("Selectie toevoegen", "Add selection")}</button></div>
                  {batchMissing.length > 0 && <p role="alert">{txt("Een geselecteerde bron of benodigd onderdeel ontbreekt in de catalogus.", "A selected source or required component is missing from the catalogue.")}</p>}
                  {batchUnavailable && <p role="alert">{txt("Een geselecteerde bron is tijdelijk niet bereikbaar.", "A selected source is temporarily unavailable.")}</p>}
                  {free < batchRequired && batchItems.length > 0 && <p role="alert">{txt("Onvoldoende vrije ruimte voor de volledige selectie en de bestaande wachtrij.", "Not enough free space for the full selection and existing queue.")}</p>}
                </section>}
                <div class="wk-grid">
                  <div>
                    <h2>
                      {rows.length === 1
                        ? t("1 editie")
                        : fmt.format(rows.length) + t(" edities")}
                    </h2>
                    {!rows.length && (
                      <p>
                        {ordered.length > 0 && matches.length > 0 ? (
                          <>
                            {t("Er zijn resultaten in andere talen.")}{" "}
                            <button onClick={() => filter([])}>
                              {t("Toon alle talen")}
                            </button>{" "}
                          </>
                        ) : (
                          t("Geen edities met deze filters. ")
                        )}
                        <button
                          onClick={() => {
                            setProvider("");
                            setPlatform("");
                            setPurpose("");
                            if (!softwareCatalog) {
                              pick("");
                              filter([]);
                            }
                            search("");
                            version("");
                            changes();
                          }}
                        >
                          {t("Wis filters")}
                        </button>
                      </p>
                    )}
                    {rows.map((b, index) => (
                      <div key={b.ID}>
                        {!softwareCatalog &&
                          ordered.length > 1 &&
                          (index === 0 ||
                            group(rows[index - 1]) !== group(b)) && (
                            <h3 class="wk-language">
                              {b.SoftwareSeries
                                ? "Software"
                                : language(ordered[group(b)])}
                            </h3>
                          )}
                        <div class="catalog-entry"><label key={b.ID} class="wk-row" data-source={b.Name}>
                          <input
                            type="checkbox"
                            name="wiki-edition"
                            data-testid={"wiki-" + tag(b)}
                            disabled={queueBusy}
                            checked={selectedIDs.includes(b.ID)}
                            onChange={(e) => {
                              if (e.currentTarget.checked) {
                                setSelectedIDs(old => old.includes(b.ID) ? old : [...old, b.ID]);
                                choose(b.ID);
                              } else {
                                setSelectedIDs(old => old.filter(id => id !== b.ID));
                                if (choice === b.ID) choose("");
                              }
                            }}
                          />
                          <span>
                            <b>
                              {b.Title}
                              {(b.SoftwareSeries||b.Alternate||b.Preferred) && b.Date && " · " + b.Date}
                            </b>
                            {b.Category === "software" && b.Description && (
                              <span class="software-description">
                                {b.Description}
                              </span>
                            )}
                            {b.SoftwareSeries &&
                              recommended(b)?.ID !== b.ID && (
                                <small>
                                  {txt("Eerdere versie", "Previous version")}
                                </small>
                              )}
                            <small>{info(b)}</small>
                            {choice === b.ID && (
                              <a
                                class="wk-jump"
                                href="#wiki-selection"
                                onClick={(e) => {
                                  e.preventDefault();
                                  document
                                    .getElementById("wiki-selection")
                                    ?.focus();
                                }}
                              >
                                {t("Naar selectie")}
                              </a>
                            )}
                          </span>

                          {!installedIDs.has(b.ID) && <b>
                            {queued.has(b.ID)
                                ? active && b.ID === job?.ID
                                  ? t("Bezig")
                                  : t("In wachtrij")
                                : size(b.Size)}
                          </b>}
                        </label><button type="button" class="wk-source-link" onClick={() => choose(b.ID)}>{txt("Details", "Details")}</button>{installedIDs.has(b.ID) && <LibraryLink book={b} locale={locale}/>}{removeButton(b)}</div>
                      </div>
                    ))}
                  </div>
                  {selected && (
                    <section
                      class="wk-review"
                      id="wiki-selection"
                      tabIndex={-1}
                      aria-label={t("Je selectie")}
                    >
                      <div class="choice-info">
                        <h2>
                          {selected.Title}
                          {selected.SoftwareSeries && " · " + selected.Date}
                        </h2>
                        <div class="choice-meta">
                          {sourceDetails(selected)}

                          {(isImage(selected) ||
                            selected.Purpose === "usb") && <> · {usbHelp}</>}
                        </div>
                        <SoftwareGuide book={selected} locale={locale}/>
                        {slicers.length>0&&!installedIDs.has(choice)&&!queued.has(choice)&&<label class="usb-pair">
                          {txt("Slicer voor hetzelfde platform","Slicer for the same platform")}
                          <select value={writer?.ID||""} onChange={e=>setWriterID(e.currentTarget.value)}>
                            <option value="">{txt("Alleen SolidCraft","SolidCraft only")}</option>
                            {slicers.map(b=><option value={b.ID} disabled={installedIDs.has(b.ID)||queued.has(b.ID)||offlineBook(b)}>{b.Title} · {installedIDs.has(b.ID)?txt("In bibliotheek","In library"):queued.has(b.ID)?t("In wachtrij"):size(b.Size)}</option>)}
                          </select>
                        </label>}
                        {plugin && <label class="usb-pair plugin-choice">
                          <input type="checkbox" checked={writerID===plugin.ID||queued.has(plugin.ID)||installedIDs.has(plugin.ID)}
                            disabled={installedIDs.has(choice)||queued.has(choice)||offlineBook(plugin)||queued.has(plugin.ID)||installedIDs.has(plugin.ID)}
                            onChange={e=>setWriterID(e.currentTarget.checked?plugin.ID:"")}/>
                          {txt("Ook de netwerkplug-in bewaren","Include networking plug-in")} · {plugin.Date} · {installedIDs.has(plugin.ID)?<LibraryLink book={plugin} locale={locale}/>:size(plugin.Size)}
                        </label>}
                        {isImage(selected) && (
                          <>
                            <p>
                              {txt(
                                "Advies: aparte USB-stick van 16 GB. Schrijven wist de stick.",
                                "Recommended: separate 16 GB USB drive. Writing erases the drive.",
                              )}
                            </p>
                            {!installedIDs.has(choice) &&
                              !queued.has(choice) && (
                                <label class="usb-pair">
                                  {txt(
                                    "Schrijftool voor deze computer",
                                    "Writer for this computer",
                                  )}
                                  <select
                                    value={writer?.ID || ""}
                                    onChange={(e) =>
                                      setWriterID(e.currentTarget.value)
                                    }
                                  >
                                    <option value="">
                                      {txt("Alleen het image", "Image only")}
                                    </option>
                                    {writers.map((b) => (
                                      <option
                                        key={b.ID}
                                        value={b.ID}
                                        disabled={
                                          installedIDs.has(b.ID) ||
                                          queued.has(b.ID) ||
                                          offlineBook(b)
                                        }
                                      >
                                        {b.Title.replace(
                                          "balenaEtcher · macOS Apple Silicon",
                                          "Etcher · Mac M1+",
                                        ).replace(
                                          "balenaEtcher · ",
                                          "Etcher · ",
                                        )}{" "}
                                        ·{" "}
                                        {installedIDs.has(b.ID)
                                          ? txt("In bibliotheek", "In library")
                                          : queued.has(b.ID)
                                            ? txt("In wachtrij", "Queued")
                                            : offlineBook(b)
                                              ? txt("Offline", "Offline")
                                              : size(b.Size)}
                                      </option>
                                    ))}
                                  </select>
                                </label>
                              )}
                          </>
                        )}
                        {selected.Broken && (
                          <p role="alert">
                            {txt(
                              "Bestand ontbreekt of is beschadigd.",
                              "Missing or damaged file.",
                            )}
                          </p>
                        )}
                        {deps.required.map((d) => (
                          <p>
                            {txt("Vereist", "Required")} · {d.Title} ·{" "}
                            {installedIDs.has(d.ID)
                              ? <LibraryLink book={d} locale={locale}/>
                              : size(d.Size)}
                          </p>
                        ))}
                        {deps.missing.length > 0 && (
                          <p role="alert">
                            {txt("Ontbreekt", "Missing")} ·{" "}
                            {deps.missing.join(", ")}
                          </p>
                        )}
                        {offlineBook(selected) && (
                          <p>
                            {txt(
                              "Deze bron is tijdelijk niet bereikbaar.",
                              "This source is temporarily unavailable.",
                            )}
                          </p>
                        )}
                      </div>
                      <div class="choice-space">
                        {total > 0 && free >= 0 ? (
                          <>
                            <dl>
                              {queue.length > 0 && (
                                <div>
                                  <dt>{t("Nog te downloaden")}</dt>
                                  <dd>{size(planned, true)}</dd>
                                </div>
                              )}
                              <div>
                                <dt>{t("Toevoegen")}</dt>
                                <dd>{size(added)}</dd>
                              </div>
                              <div>
                                <dt>{t("Daarna vrij")}</dt>
                                <dd>
                                  {size(
                                    Math.max(0, free - planned - added),
                                    true,
                                  )}
                                </dd>
                              </div>
                            </dl>
                            {free < required && (
                              <p role="alert">
                                {size(required - free, true)}{" "}
                                {t(
                                  "te weinig vrije ruimte inclusief werkruimte.",
                                )}
                              </p>
                            )}
                          </>
                        ) : (
                          <p>{t("Schijfruimte onbekend.")}</p>
                        )}
                      </div>
                      {selectedIDs.length <= 1 && (installedIDs.has(choice) ? removeButton(selected) : <button
                        class="switch"
                        data-testid="wiki-download"
                        disabled={
                          !!busy ||
                          !state?.Writable ||
                          queued.has(choice) ||
                          maintenance ||
                          offlineBook(selected) ||
                          offlineBook(writer) ||
                          !selected ||
                          deps.missing.length > 0 ||
                          free < required
                        }
                        onClick={() =>
                          writer
                            ? run("batch", undefined, {
                                ids: [writer.ID, choice],
                              })
                            : run("download", choice)
                        }
                      >
                        {queued.has(choice)
                            ? t("Al in wachtrij")
                            : queue.length
                              ? t("In wachtrij zetten")
                              : selected?.Broken
                                ? txt("Herstellen", "Repair")
                                : selected?.Format === "TXT"
                                  ? txt("Opslaan", "Save")
                                  : saved
                                    ? t("Download hervatten")
                                    : t("Downloaden")}
                      </button>)}
                    </section>
                  )}
                </div>
              </div>
            </div>
          )}
        </>
      )}
    </>}
    </div>
  );
}
