import {AppUpdate} from "./app-update";
import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, uiText} from "./i18n.ts";
import { useEffect, useState, useRef } from "preact/hooks";
import { editionLabel, translate, type Locale } from "./i18n.ts";
import { wikiEN } from "./wiki-en";
import "./updates.css";

type Book = {
  ID: string;
  Title: string;
  Date: string;
  Size: number;
  Language: string;
  Description?: string;
  Flavour: string;
  File: string;
  SourceURL?: string;
  ManualOnly?: boolean;
};
type EditionUpdate = {
  Old: Book;
  New: Book;
  Remaining: number;
  Shortage: number;
  Work: number;
};
type External = {
  Old: Book;
  New: Book;
  Path: string;
  Ready: boolean;
  OldRemoved: boolean;
  Received: number;
  Error: string;
  Running: boolean;
  NeedDelete: boolean;
  Shortage: number;
};
type Confirmation = {
  action: "transfer" | "erase-first" | "discard-stage";
  target: Book;
  edition: Book;
};
type Props = {
  offline: boolean;
  tasks: import("preact").ComponentChildren;
  failed: boolean;
  state: any;
  locale: Locale;
  run: (
    action: string,
    id?: string,
    extra?: Record<string, unknown>,
  ) => Promise<void>;
  busy: string;
  free: number;
};
function githubReleaseRepo(book: Book): string {
  try {
    const url = new URL(book.SourceURL || "");
    if (url.origin !== "https://github.com" || url.username || url.password) return "";
    return url.pathname.match(/^\/([a-zA-Z0-9_.-]+\/[a-zA-Z0-9_.-]+)\/releases\/download\//)?.[1] || "";
  } catch { return ""; }
}
const releaseVersionKey = (value: string) => value.trim().replace(/^v(?=\d)/, "");
export function Updates({
  offline,
  tasks,
  failed,
  state,
  locale,
  run,
  busy,
  free,
}: Props) {
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  const [tab, setTab] = useState(0);
  const [ids, select] = useState<string[]>([]);
  const checking = state.Checking || busy === "refresh";
  const log = state.Log || {};
  const history = log.History || [];
  const [paths, savePath] = useState<Record<string, string>>({});
  const [confirm, ask] = useState<Confirmation | null>(null);
  const modal = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (confirm) modal.current?.showModal();
  }, [confirm]);
  if (!state) return null;
  const ext: External | undefined = state.External || undefined;
  const canTransfer =
    ext?.Ready &&
    free >= 0 &&
    ext.Shortage <= (ext.NeedDelete && !ext.OldRemoved ? ext.Old.Size : 0);
  const canStage = (path: string) =>
    /^(?:\/|[A-Za-z]:[\\/]|\\\\)/.test(path.trim());
  const completed = new Set((state.Installed || []).filter((book: any) => !book.Broken).map((book: Book) => book.ID));
  const seenUpdates = new Set<string>();
  const rawEntries: EditionUpdate[] = state.Updates || [];
  const entries: EditionUpdate[] = rawEntries.filter((item: EditionUpdate) => {
    if (completed.has(item.New.ID) || seenUpdates.has(item.New.ID)) return false;
    seenUpdates.add(item.New.ID);
    return true;
  });
  // Matched downloadable offers use the normal queue action below. Failed,
  // newer and unmatched upstream checks remain separate advisory notices.
  const releaseNotices = (log.Releases || []).filter((notice: any) => notice.Failed || !rawEntries.some(item =>
    githubReleaseRepo(item.New).toLowerCase() === String(notice.Repo || "").toLowerCase() &&
    releaseVersionKey(item.New.Date) === releaseVersionKey(String(notice.Latest || ""))
  ));
  const queued = new Set((state.Queue || []).map((b: Book) => b.ID));
  const pending = entries.filter((item) => !queued.has(item.New.ID));
  const wadaGroups = new Map<string, EditionUpdate[]>();
  for (const item of entries) {
    if (githubReleaseRepo(item.New).toLowerCase() !== "allfather-bv/wadamesh") continue;
    wadaGroups.set(item.New.Date, [...(wadaGroups.get(item.New.Date) || []), item]);
  }
  const wadaIDs = new Set([...wadaGroups.values()].flatMap(items => items.map(item => item.New.ID)));
  const wadaPackages = [...wadaGroups].map(([target, items]) => ({target, items, pending:items.filter(item => !queued.has(item.New.ID) && item.New.ID !== ext?.New.ID)}));
  const individualPending = pending.filter(item => !wadaIDs.has(item.New.ID));
  const availableCount = individualPending.length + wadaPackages.filter(group => group.pending.length).length;
  const updateCount = entries.filter(item => !wadaIDs.has(item.New.ID)).length + wadaPackages.length;
  const blocked =
    offline ||
    checking ||
    !!busy ||
    !!ext?.Running ||
    state.Audit?.Running ||
    !state.Writable;
  const fmt = new Intl.NumberFormat(intlLocales(locale), { maximumFractionDigits: 2 });
  function size(n: number, disk = false) {
    if (!Number.isFinite(n) || n < 0) return t("onbekend", "unknown");
    const gb = disk || n >= 1e9;
    const v = n / (gb ? 1e9 : 1e6);
    return (
      (v > 0 && v < 0.01 ? "< " + fmt.format(0.01) : fmt.format(v)) +
      (gb ? " GB" : " MB")
    );
  }
  function stamp(raw: string, withTime = false) {
    const date = new Date(raw);
    if (!raw || Number.isNaN(date.valueOf()) || date.getUTCFullYear() < 1970)
      return t("Nog niet gecontroleerd", "Not checked yet");
    return new Intl.DateTimeFormat(
      intlLocales(locale),
      withTime
        ? { dateStyle: "medium", timeStyle: "short" }
        : { dateStyle: "medium", timeZone: "UTC" },
    ).format(date);
  }
  const chosen = pending.filter(
    (u) => ids.includes(u.New.ID) && !u.Shortage && u.New.ID !== ext?.New.ID,
  );
  const remaining = chosen.reduce((n, u) => n + u.Remaining, 0);
  const selectedWork = Math.max(2097152, ...chosen.map(item => item.Work));
  const version = (b: Book) =>
    b.ID.startsWith("document:") || b.ID.startsWith("radio:") || !b.ID
      ? b.Date
      : stamp(b.Date);
  const running = ["downloading", "verifying"].includes(state.Job?.Status);
  const deletingStage = confirm?.action === "discard-stage";
  const modalBlocked =
    blocked || running || (confirm?.action === "transfer" && !canTransfer);
  function proceed() {
    if (!confirm || modalBlocked) return;
    modal.current?.close();
    void run(confirm.action, confirm.edition.ID, {
      ConfirmFile: confirm.target.File,
    });
  }
  return (
    <section class="edition-updates" aria-labelledby="edition-title">
      <AppUpdate notice={state.AppUpdate} locale={locale} />
      <div class="wk-title">
        <div>
          <h2 id="edition-title">{" "}{uiText("Updates")}{" "}{updateCount > 0 && " (" + fmt.format(updateCount) + ")"}
          </h2>
          <small>
            {t("Laatste geslaagde controle", "Last successful check")} ·{" "}
            {stamp(log.Success, true)}
            {log.LastUpdate && (
              <>
                <br />
                {t("Laatste update", "Last update")} ·{" "}
                {stamp(log.LastUpdate, true)}
              </>
            )}
          </small>
        </div>
        <button
          data-testid="wiki-refresh"
          disabled={blocked}
          aria-busy={!!checking}
          onClick={() => run("refresh")}
        >
          {checking
            ? state.Background
              ? t("Achtergrondcontrole bezig…", "Checking in background…")
              : t("Controleren…", "Checking…")
            : t("Nu controleren", "Check now")}
        </button>
      </div>
      {offline && (
        <p role="status">
          {t(
            "Offline. Je ziet de bewaarde catalogus.",
            "Offline. Showing the saved catalogue.",
          )}
        </p>
      )}
      <nav class="wk-tabs">
        {[
          t("Beschikbaar", "Available") + " (" + availableCount + ")",
          t("Wachtrij", "Queue") + " (" + queued.size + ")",
          t("Geschiedenis", "History"),
        ].map((name, i) => (
          <button aria-pressed={tab === i} onClick={() => setTab(i)}>
            {name}
          </button>
        ))}
      </nav>
      {tab === 1 ? (
        <>
          {tasks}
          {!queued.size && (
            <p>{t("Geen downloads in de wachtrij.", "No downloads queued.")}</p>
          )}
        </>
      ) : tab === 2 ? (
        <>
          {!!state.Retired?.length && (
            <section>
              <h3>{t("Opruimen volgens voorkeur", "Suggested cleanup")}</h3>
              {state.Retired.map((b: Book) => (
                <div class="edition-row">
                  <b>{b.Title}</b>
                  <span>
                    {version(b)} · {size(b.Size)}
                  </span>
                  <button
                    disabled={
                      !!busy ||
                      !state.Writable ||
                      running ||
                      state.Audit?.Running
                    }
                    onClick={() => {
                      if (
                        window.confirm(
                          t(
                            "Deze oude versie definitief verwijderen? ",
                            "Permanently remove this previous version? ",
                          ) +
                            b.Title +
                            " · " +
                            version(b),
                        )
                      )
                        void run("delete", b.ID, { ConfirmFile: b.File });
                    }}
                  >
                    {t("Verwijderen", "Remove")}
                  </button>
                </div>
              ))}
            </section>
          )}
          {!!history.length && (
            <button
              onClick={() => {
                const a = document.createElement("a");
                a.href = URL.createObjectURL(
                  new Blob(
                    [
                      JSON.stringify(
                        history.map(
                          ({ At, Title, Version, Module, Updated }: any) => ({
                            At,
                            Title,
                            Version,
                            Module,
                            Updated,
                          }),
                        ),
                        null,
                        2,
                      ),
                    ],
                    { type: "application/json" },
                  ),
                );
                a.download = "CarryOnDrive-updates.json";
                a.click();
                setTimeout(() => URL.revokeObjectURL(a.href), 5000);
              }}
            >
              {t("Geschiedenis exporteren", "Export history")}
            </button>
          )}
          {!history.length && (
            <p>
              {t("Nog geen downloads voltooid.", "No completed downloads yet.")}
            </p>
          )}
          {history.map((h: any) => (
            <div class="edition-row">
              <strong>{h.Title}</strong>
              <span>{h.Version}</span>
              <small>{stamp(h.At, true)}</small>
            </div>
          ))}
        </>
      ) : (
        <>
          <details class="edition-update-info">
            <summary>{t("Details", "Details")}</summary>
            <p>
              {t(
                "Een ZIM-update downloadt de volledige editie. Kiwix wordt online gecontroleerd. Beschikbare downloads staan hieronder; overige releases van de bron zijn alleen meldingen.",
                "ZIM updates download the entire edition. Kiwix is checked online. Available downloads are shown below; other upstream releases are notices only.",
              )}
            </p>
            {!!state.DefinitionsRevision && (
              <small>
                {t("Pakketdefinities", "Package definitions")} ·{" "}
                {state.DefinitionsRevision}
              </small>
            )}
          </details>
          {state.RadioRestart && (
            <p role="status">
              {t(
                "Open CarryOnDrive opnieuw om de nieuwe LoRa-definities te gebruiken.",
                "Reopen CarryOnDrive to use the new LoRa definitions.",
              )}
            </p>
          )}
          <dialog
            class="wk-dialog"
            ref={modal}
            aria-labelledby="edition-confirm-title"
            onClose={() => ask(null)}
          >
            {confirm && (
              <>
                <h2 id="edition-confirm-title">
                  {deletingStage
                    ? t("Tijdelijke kopie wissen?", "Delete temporary copy?")
                    : t(
                        "Oude editie definitief wissen?",
                        "Permanently delete the old edition?",
                      )}
                </h2>
                <b>{confirm.target.Title}</b>
                <p>{confirm.target.File}</p>
                <p>
                  {t("Vrij te maken ruimte", "Space to reclaim")} ·{" "}
                  {size(
                    deletingStage ? (ext?.Received ?? 0) : confirm.target.Size,
                  )}
                </p>
                {deletingStage ? (
                  <p>
                    {ext?.Path}
                    <br />
                    {t(
                      "Na het wissen moet je deze editie opnieuw downloaden.",
                      "Deleting this copy means you must download this edition again.",
                    )}
                  </p>
                ) : (
                  <>
                    <p>
                      {t("Nieuwe editie", "New edition")} ·{" "}
                      {confirm.edition.File} · {size(confirm.edition.Size)}
                    </p>
                    <p>
                      {confirm.action === "transfer"
                        ? t(
                            "De tijdelijke kopie is gecontroleerd. De oude editie gaat verloren voordat de overdracht begint. Bij onderbreking kun je de tijdelijke kopie opnieuw overzetten.",
                            "The temporary copy is verified. The old edition will be deleted before transfer. If interrupted, you can retry from the temporary copy.",
                          )
                        : t(
                            "Bij een mislukte download is het oude archief niet meer beschikbaar. Deze keuze geldt alleen voor dit bestand.",
                            "If the download fails, the old archive will no longer be available. This choice applies only to this file.",
                          )}
                    </p>
                  </>
                )}
                <div class="wk-title">
                  <button autoFocus onClick={() => modal.current?.close()}>
                    {t("Annuleren", "Cancel")}
                  </button>
                  <button
                    class="wk-danger"
                    disabled={modalBlocked}
                    onClick={proceed}
                  >
                    {deletingStage
                      ? t("Kopie wissen", "Delete copy")
                      : confirm.action === "transfer"
                        ? t("Wissen en overzetten", "Delete and transfer")
                        : t("Wissen en downloaden", "Delete and download")}
                  </button>
                </div>
              </>
            )}
          </dialog>
          {ext && (
            <div class="edition-row stage-status" aria-live="polite">
              <div>
                <h3>{ext.New.Title}</h3>
                <small>
                  {ext.New.File} · {size(ext.New.Size)}
                </small>
              </div>
              <div>
                {t("Tijdelijke opslag", "Temporary storage")}
                <br />
                <strong>{ext.Path}</strong>
              </div>
              {ext.OldRemoved && (
                <p role="alert">
                  {t(
                    "De oude editie is al verwijderd.",
                    "The old edition has already been deleted.",
                  )}{" "}
                  {ext.Old.File}
                </p>
              )}
              <div>
                {ext.Running
                  ? ext.Ready
                    ? t("Overdracht bezig…", "Transferring…")
                    : t(
                        "Download of controle bezig…",
                        "Downloading or verifying…",
                      )
                  : ext.Ready
                    ? t(
                        "Kopie gecontroleerd. Overzetten kan zonder nieuwe download.",
                        "Verified copy. Transfer without downloading again.",
                      )
                    : t(
                        "Download nog niet volledig gecontroleerd.",
                        "Download not yet verified.",
                      )}
                {!ext.Ready && (
                  <>
                    <progress
                      aria-label={t(
                        "Tijdelijke download",
                        "Temporary download",
                      )}
                      value={ext.Received}
                      max={ext.New.Size}
                    />
                    <small>
                      {size(ext.Received)} / {size(ext.New.Size)}
                    </small>
                  </>
                )}
              </div>
              {ext.Error && (
                <p role="alert">{translate(locale, wikiEN, ext.Error)}</p>
              )}
              {ext.Ready && (
                <div>
                  {t("Vrij op bestemming", "Free at destination")} ·{" "}
                  {size(free, true)}
                  {ext.Shortage > 0 && (
                    <small>
                      {size(ext.Shortage, true)}{" "}
                      {t(
                        "tekort om beide versies te bewaren.",
                        "short of keeping both editions.",
                      )}
                    </small>
                  )}
                  {ext.NeedDelete && !ext.OldRemoved && (
                    <p>
                      {t(
                        "Voor overdracht moet de oude editie weg. Bevestig dit afzonderlijk.",
                        "You must confirm removal of the old edition separately before transfer.",
                      )}{" "}
                      {ext.Old.File} · {size(ext.Old.Size)}
                    </p>
                  )}
                  {!canTransfer && (
                    <p role="alert">
                      {t(
                        "Controleer de doelruimte en maak zo nodig meer ruimte vrij.",
                        "Check destination space and free up more if needed.",
                      )}
                    </p>
                  )}
                </div>
              )}
              <div class="wk-title">
                {ext.Ready ? (
                  <button
                    disabled={blocked || running || !canTransfer}
                    onClick={() =>
                      ext.NeedDelete && !ext.OldRemoved
                        ? ask({
                            action: "transfer",
                            target: ext.Old,
                            edition: ext.New,
                          })
                        : run("transfer", ext.New.ID, { ConfirmFile: "" })
                    }
                  >
                    {t("Overzetten", "Transfer")}
                  </button>
                ) : (
                  <button
                    disabled={blocked || running}
                    onClick={() => run("stage", ext.New.ID, { Path: ext.Path })}
                  >
                    {t("Download hervatten", "Resume download")}
                  </button>
                )}
                <button
                  disabled={!!busy || ext.Running}
                  onClick={() => run("state")}
                >
                  {t("Ruimte opnieuw controleren", "Recheck space")}
                </button>
                <button
                  disabled={blocked || running}
                  onClick={() =>
                    ask({
                      action: "discard-stage",
                      target: ext.New,
                      edition: ext.New,
                    })
                  }
                >
                  {t("Tijdelijke kopie opruimen", "Discard temporary copy")}
                </button>
              </div>
            </div>
          )}
          {state.CheckError && (
            <p role="alert">
              {t("Controle mislukt.", "Check failed.")}{" "}
              {translate(locale, wikiEN, state.CheckError)}
            </p>
          )}
          {failed && !state.CheckError && (
            <p role="alert">
              {t(
                "De controle is mislukt. Je ziet nog de vorige catalogus.",
                "The check failed. The previous catalogue is still displayed.",
              )}
            </p>
          )}
          {!!releaseNotices.length && <div class="edition-release-notices">
            {releaseNotices.map((n: any) => (
              <div key={n.Repo} class="edition-release-note" role={n.Failed ? "alert" : "status"}>
                <div class="edition-release-source">
                  <span class="edition-release-repo">{n.Repo}</span>
                  {!n.Failed && <span class="edition-release-versions">{n.Version} <span aria-hidden="true">→</span> {n.Latest}</span>}
                </div>
                <span class="edition-release-state" data-state={n.Failed ? "failed" : "available"}>
                  {n.Failed
                    ? t("Releasecontrole niet gelukt", "Could not check releases")
                    : t("Alleen een melding, geen downloadpakket", "Notice only; no download package")}
                </span>
              </div>
            ))}
          </div>}
          {!pending.length &&
            !checking &&
            !state.CheckError &&
            !failed &&
            !releaseNotices.length && (
              <p>
                {t(
                  "Geen updates beschikbaar in deze catalogus.",
                  "No updates available in this catalogue.",
                )}
              </p>
            )}
          {pending.length > 0 && (
            <>
              <div class="wk-title">
                <label>
                  <input
                    type="checkbox"
                    checked={
                      chosen.length > 0 &&
                      pending.every((u) => u.Shortage || ids.includes(u.New.ID))
                    }
                    onChange={(e) =>
                      select(
                        e.currentTarget.checked
                          ? pending
                              .filter((u) => !u.Shortage)
                              .map((u) => u.New.ID)
                          : [],
                      )
                    }
                  />{" "}
                  {t("Alles selecteren", "Select all")}
                </label>
                <button
                  disabled={
                    blocked || !chosen.length || remaining + selectedWork > free || free < 0
                  }
                  onClick={() =>
                    run("batch", undefined, {
                      ids: chosen.map((u) => u.New.ID),
                    })
                  }
                >
                  {t("Selectie bijwerken", "Update selection")} ·{" "}
                  {size(remaining)}
                </button>
              </div>
              {chosen.length > 0 && (
                <>
                  <meter
                    style="width:100%"
                    min={0}
                    max={Math.max(1, free)}
                    value={remaining}
                  />
                  <small>
                    {remaining + selectedWork > free
                      ? t("Te weinig ruimte", "Not enough space")
                      : size(free - remaining, true) +
                        " " +
                        t("vrij na download", "free after download")}
                  </small>
                </>
              )}
              {wadaPackages.filter(group => group.pending.length).map(group => {
                const memberIDs = group.pending.map(item => item.New.ID);
                const allIDs = new Set(group.items.map(item => item.New.ID));
                const selectedMembers = memberIDs.filter(id => ids.includes(id)).length;
                const download = group.pending.reduce((sum, item) => sum + item.Remaining, 0);
                const work = Math.max(0, ...group.pending.map(item => item.Work));
                const shortage = Math.max(0, ...group.pending.map(item => item.Shortage), free >= 0 ? download + work - free : 0);
                const queuedMembers = group.items.filter(item => queued.has(item.New.ID)).length;
                const currentVersions = [...new Set(group.items.map(item => version(item.Old)))];
                return <section class="edition-row wada-update-package" key={group.target} data-version={group.target} aria-label={"WadaMesh · "+group.target}>
                  <div>
                    <label><input type="checkbox" checked={selectedMembers === memberIDs.length} disabled={shortage > 0 || free < 0}
                      ref={input => {if(input)input.indeterminate=selectedMembers>0 && selectedMembers<memberIDs.length}}
                      onChange={event => select(event.currentTarget.checked ? [...new Set([...ids,...memberIDs])] : ids.filter(id => !allIDs.has(id)))}/>{" "}<b>WadaMesh</b></label>
                    <small>{fmt.format(group.items.length)} {t("bestanden", "files")}{queuedMembers>0 && " · "+fmt.format(queuedMembers)+" "+t("in wachtrij", "queued")}</small>
                  </div>
                  <div class="edition-versions">
                    <div><small>{t("Huidig", "Current")}</small>{currentVersions.join(" · ")}</div>
                    <div><small>{t("Nieuw", "New")}</small>{group.target} · {size(group.items.reduce((sum,item)=>sum+item.New.Size,0))}</div>
                  </div>
                  <div class="wk-title"><small>
                    {t("Resterende download", "Remaining download")} · <span class="wada-update-remaining">{size(download)}</span><br/>
                    {t("Tijdelijke werkruimte", "Temporary working space")} · <span class="wada-update-work">{size(work)}</span><br/>
                    {t("Inclusief werkruimte", "Including working space")} · <span class="wada-update-total">{size(download+work)}</span>
                  </small><button type="button" disabled={blocked || shortage > 0 || free < 0} onClick={()=>run("batch",undefined,{ids:memberIDs})}>{t("Pakket bijwerken", "Update package")}</button></div>
                  {shortage>0 && <p role="status">{size(shortage)} {t("tekort", "short")}</p>}
                  <details class="wada-update-components"><summary>{t("Onderdelen", "Components")} · {fmt.format(group.items.length)}</summary>
                    <ul>{group.items.map(item=><li key={item.New.ID}><b>{item.New.Title}</b><small>{item.New.File}</small><span>{version(item.Old)} → {version(item.New)} · {size(item.New.Size)}{queued.has(item.New.ID) && " · "+t("In wachtrij", "Queued")}</span></li>)}</ul>
                  </details>
                </section>;
              })}
              {individualPending.map(({ Old, New, Remaining, Shortage, Work }) => {
                if (ext?.New.ID === New.ID) return null;
                const waiting = queued.has(New.ID);
                const path = paths[New.ID] || "";
                const fitsAfter =
                  free >= 0 &&
                  free + Old.Size >= Remaining + Work &&
                  Old.Size >= Shortage;
                const shortage = Math.max(
                  Shortage,
                  free >= 0 ? Remaining + Work - free : 0,
                );
                return (
                  <div key={New.ID} class="edition-row">
                    <div>
                      <label>
                        <input
                          type="checkbox"
                          disabled={!!Shortage}
                          checked={ids.includes(New.ID)}
                          onChange={(e) =>
                            select(
                              e.currentTarget.checked
                                ? [...ids, New.ID]
                                : ids.filter((id) => id !== New.ID),
                            )
                          }
                        />{" "}
                        <b>{New.Title}</b>
                      </label>
                      <small>
                        {New.ID.startsWith("radio:") && (
                          <details>
                            <summary>{t("Onderdelen", "Components")}</summary>
                            {New.Description}{" "}{uiText("· Firmware · Webflasher")}{" "}</details>
                        )}
                        {[New.Language, editionLabel(locale, New.Flavour)]
                          .filter(Boolean)
                          .join(" · ")}
                      </small>
                    </div>
                    <div class="edition-versions">
                      <div>
                        <small>{t("Huidig", "Current")}</small>
                        {version(Old)} {Old.Size > 0 && " · " + size(Old.Size)}
                      </div>
                      <div>
                        <small>{t("Nieuw", "New")}</small>
                        {version(New)} · {size(New.Size)}
                      </div>
                    </div>
                    <div class="wk-title">
                      <small>
                        {t("Resterende download", "Remaining download")} ·{" "}
                        {size(Remaining)}
                        <br />
                        {t(
                          "Tijdelijke werkruimte",
                          "Temporary working space",
                        )}{" "}
                        · {size(Work)}
                        <br />
                        {t(
                          "Inclusief werkruimte",
                          "Including working space",
                        )} · {size(Remaining + Work)}
                      </small>
                      <button
                        disabled={
                          blocked || waiting || shortage > 0 || free < 0
                        }
                        onClick={() => run("download", New.ID)}
                      >
                        {waiting
                          ? t("In wachtrij", "Queued")
                          : New.ManualOnly && githubReleaseRepo(New) ? t("Downloaden", "Download") : t("Bijwerken", "Update")}
                      </button>
                    </div>
                    {shortage > 0 && /^(document|radio):/.test(New.ID) && (
                      <p>
                        {size(shortage)} {t("tekort", "short")}
                      </p>
                    )}
                    {!waiting &&
                      shortage > 0 &&
                      !/^(document|radio):/.test(New.ID) && (
                        <div class="space-options">
                          <p role="alert">
                            {size(shortage, true)}{" "}
                            {t(
                              "tekort om beide edities te bewaren.",
                              "short of keeping both editions.",
                            )}
                          </p>
                          <details>
                            <summary>
                              {t("Later bijwerken", "Update later")}
                            </summary>
                            <p>
                              {t(
                                "Laat de oude editie staan. Controleer de ruimte opnieuw nadat je bestanden hebt verplaatst.",
                                "Keep the old edition. Recheck space after moving other files.",
                              )}
                            </p>
                            <button
                              disabled={
                                offline || checking || !!busy || !!ext?.Running
                              }
                              onClick={() => run("state")}
                            >
                              {t("Ruimte opnieuw controleren", "Recheck space")}
                            </button>
                          </details>
                          <details>
                            <summary>
                              {t(
                                "Eerst elders downloaden en controleren",
                                "Download and verify elsewhere first",
                              )}
                            </summary>
                            <p>
                              {t(
                                "Kies een bestaande map op een andere schijf. De oude editie blijft staan tijdens de download en controle.",
                                "Choose an existing folder on another drive. The old edition stays in place during download and verification.",
                              )}
                            </p>
                            <form
                              onSubmit={(e) => {
                                e.preventDefault();
                                if (
                                  !blocked &&
                                  !running &&
                                  !ext &&
                                  fitsAfter &&
                                  canStage(path)
                                )
                                  void run("stage", New.ID, {
                                    Path: path.trim(),
                                  });
                              }}
                            >
                              <label>
                                {t(
                                  "Volledig pad naar tijdelijke map",
                                  "Full path to temporary folder",
                                )}
                                <input
                                  type="text"
                                  required
                                  autoComplete="off"
                                  spellcheck={false}
                                  value={path}
                                  disabled={
                                    blocked || running || !!ext || !fitsAfter
                                  }
                                  onInput={(e) =>
                                    savePath({
                                      ...paths,
                                      [New.ID]: e.currentTarget.value,
                                    })
                                  }
                                />
                              </label>
                              {path && !canStage(path) && (
                                <small>
                                  {t(
                                    "Gebruik een absoluut pad.",
                                    "Use an absolute path.",
                                  )}
                                </small>
                              )}
                              <button
                                disabled={
                                  blocked ||
                                  running ||
                                  !!ext ||
                                  !fitsAfter ||
                                  !canStage(path)
                                }
                              >
                                {t("Elders downloaden", "Download elsewhere")}
                              </button>
                            </form>
                          </details>
                          <details>
                            <summary>
                              {t(
                                "Eerst oude versie wissen",
                                "Delete old edition first",
                              )}
                            </summary>
                            <p>
                              {Old.File} · {size(Old.Size)}
                            </p>
                            <p>
                              {t(
                                "Als de download mislukt, kun je dit archief niet meer gebruiken.",
                                "If the download fails, this archive will no longer be available.",
                              )}
                            </p>
                            <button
                              disabled={
                                blocked || running || !!ext || !fitsAfter
                              }
                              onClick={() =>
                                ask({
                                  action: "erase-first",
                                  target: Old,
                                  edition: New,
                                })
                              }
                            >
                              {t("Wissen beoordelen", "Review deletion")}
                            </button>
                          </details>
                          {!fitsAfter && (
                            <p>
                              {t(
                                "Zelfs na wissen is er onvoldoende ruimte voor de nieuwe editie en werkruimte. Maak eerst meer ruimte vrij.",
                                "The new edition and working files will not fit even after deletion. Free up more space first.",
                              )}
                            </p>
                          )}
                          {(ext || running) && (
                            <small>
                              {t(
                                "Rond eerst de lopende taak af.",
                                "Finish the current task first.",
                              )}
                            </small>
                          )}
                        </div>
                      )}
                  </div>
                );
              })}
            </>
          )}
        </>
      )}
    </section>
  );
}

export function UpdatePreferences({
  session,
  locale,
}: {
  session: string;
  locale: Locale;
}) {
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  type Policy = {
    Keep: string;
    Days: number;
    Modes: string[];
    LimitGB: number;
    ReserveGB: number;
    Metered: boolean;
    Automatic: boolean;
  };
  const [p, set] = useState<Policy>();
  const [message, status] = useState("");
  const [saving, save] = useState(false);
  const failure = t(
    "Updatevoorkeuren niet beschikbaar.",
    "Update preferences unavailable.",
  );
  async function call(data?: Policy) {
    const result = await fetch("/api/wiki/" + (data ? "policy" : "state"), {
      method: "POST",
      headers: { "X-Session": session },
      body: JSON.stringify(data),
    });
    if (!result.ok) throw Error();
    return result.json();
  }
  useEffect(() => {
    call()
      .then((s) => {
        if (s.Writable) set(s.Policy);
      })
      .catch(() => status(failure));
  }, [session]);
  if (!p) return <p>{message}</p>;
  function edit(values: Partial<Policy>) {
    status("");
    set((old) => old && { ...old, ...values });
  }
  return (
    <form
      class="update-settings"
      onSubmit={async (e) => {
        e.preventDefault();
        save(true);
        try {
          await call(p);
          status(t("Voorkeuren opgeslagen.", "Preferences saved."));
        } catch {
          status(failure);
        } finally {
          save(false);
        }
      }}
    >
      <h2>{t("Updatevoorkeuren", "Update preferences")}</h2>
      <fieldset disabled={saving}>
        <section>
          <h3>{t("Controle bij openen", "Check on startup")}</h3>
          <label>
            {t(
              "Online automatisch controleren",
              "Check automatically when online",
            )}
            <input
              type="checkbox"
              checked={!!p.Days}
              onChange={(e) =>
                edit({
                  Days: e.currentTarget.checked ? 1 : 0,
                  Automatic: false,
                })
              }
            />
          </label>
          <p>
            {t(
              "Alleen bij het openen van CarryOnDrive, minimaal 24 uur na de vorige controle. Handmatig controleren kan altijd als je online bent.",
              "Only when you open CarryOnDrive, at least 24 hours after the last check. You can check manually whenever online.",
            )}
          </p>
          <label>
            {t("Verbinding met datalimiet", "Metered connection")}
            <input
              type="checkbox"
              checked={p.Metered}
              onChange={(e) => edit({ Metered: e.currentTarget.checked })}
            />
          </label>
          <p>
            {t(
              "Vink aan om automatische downloads te pauzeren.",
              "Check to pause automatic downloads.",
            )}
          </p>
        </section>
        <section>
          <h3>{t("Automatische downloads", "Automatic downloads")}</h3>
          <label>
            {t("Vorige versies bewaren", "Keep previous versions")}
            <select
              class="keep-versions"
              value={p.Keep}
              onChange={(e) => edit({ Keep: e.currentTarget.value })}
            >
              <option value="">{t("Alle", "All")}</option>
              <option value="0">
                {t(
                  "Tot na controle nieuwe versie",
                  "Until the new version is verified",
                )}
              </option>
              <option value="1">1</option>
              <option value="2">2</option>
            </select>
          </label>
          {(["LimitGB", "ReserveGB"] as const).map((k) => (
            <label>
              {k === "LimitGB"
                ? t(
                    "Daglimiet in GB (0 is onbeperkt)",
                    "Daily limit in GB (0 is unlimited)",
                  )
                : t("Vrijhouden in GB", "Keep free in GB")}
              <input
                type="number"
                min="0"
                max="1000000"
                required
                value={p[k]}
                onInput={(e) => edit({ [k]: e.currentTarget.valueAsNumber })}
              />
            </label>
          ))}
          {[
            t("Documenten", "Documents"),
            t("Kaarten", "Maps"),
            "Software",
            "LoRa",
          ].map((name, i) => (
            <label>
              {name}
              <select
                value={
                  p.Modes[i] || (i === 0 && p.Automatic ? "auto" : "notify")
                }
                onChange={(e) => {
                  let Modes = p.Modes.slice();
                  Modes[i] = e.currentTarget.value;
                  edit({ Modes });
                }}
              >
                <option value="manual">{t("Handmatig", "Manual")}</option>
                <option value="notify">
                  {t("Alleen melden", "Notify only")}
                </option>
                <option value="auto">{t("Downloaden", "Download")}</option>
              </select>
            </label>
          ))}
          <p>
            {t(
              "Geschiedenis toont welke oude ZIM’s, PDF’s, kaarten en installers je kunt verwijderen. Je bevestigt elke verwijdering. Software wordt nooit automatisch uitgevoerd.",
              "History suggests old ZIMs, PDFs, maps and installers for cleanup. You confirm each removal. Software is never run automatically.",
            )}
          </p>
        </section>
      </fieldset>
      <button disabled={saving}>
        {t("Updatevoorkeuren opslaan", "Save update preferences")}
      </button>{" "}
      <span role="status">{message}</span>
    </form>
  );
}
