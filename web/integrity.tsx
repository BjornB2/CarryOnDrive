import {intlLocales} from "./intl.ts";
import {translatePair as uiPair} from "./i18n.ts";
import { useEffect, useRef, useState } from "preact/hooks";
import { translate, type Locale } from "./i18n.ts";
import { wikiEN } from "./wiki-en";
import "./integrity.css";

type Finding = {
  ID: string;
  File: string;
  Title: string;
  Status: "ok" | "missing" | "damaged" | "unregistered" | "unreadable";
  Reason: string;
  CanRestore: boolean;
  CanDownload: boolean;
};
type Audit = {
  Running: boolean;
  Current: string;
  Checked: number;
  Total: number;
  Finished: string;
  Error: string;
  Items: Finding[] | null;
};
type Props = {
  offline: boolean;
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
export function Integrity({ offline, state, locale, run, busy, free }: Props) {
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  const [repair, select] = useState<Finding | null>(null);
  const modal = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (repair) modal.current?.showModal();
  }, [repair]);
  if (!state) return null;
  const audit: Audit | undefined = state.Audit;
  const items = audit?.Items ?? [];
  const issues = items.filter((x) => x.Status !== "ok");
  const validated = items.filter((x) => x.Status === "ok");
  const running = !!audit?.Running;
  const blocked =
    !!busy ||
    running ||
    !!state.External?.Running ||
    ["downloading", "verifying"].includes(state.Job?.Status);
  const protectedMode = blocked || !state.Writable;
  const fmt = new Intl.NumberFormat(intlLocales(locale), { maximumFractionDigits: 2 });
  const stamp = new Date(audit?.Finished ?? "");
  const finished = stamp.getFullYear() > 1970;
  const labels: Record<Finding["Status"], string> = {
    ok: t("In orde", "Verified"),
    missing: t("Ontbreekt", "Missing"),
    damaged: t("Beschadigd", "Damaged"),
    unregistered: t(
      "Installatiebewijs ontbreekt",
      "Missing installation record",
    ),
    unreadable: t("Niet leesbaar", "Unreadable"),
  };
  function row(item: Finding) {
    return (
      <div class="wk-title integrity-item" key={item.File}>
        <div>
          <b>{item.Title || item.File}</b>
          {item.Title && <small>{item.File}</small>}
          <span
            class={
              item.Status === "ok" ? "integrity-good" : "integrity-attention"
            }
          >
            {labels[item.Status]}
          </span>
          {item.Reason && (
            <small>{translate(locale, wikiEN, item.Reason)}</small>
          )}
        </div>
        {item.CanRestore ? (
          <button
            disabled={protectedMode}
            onClick={() => run("restore", item.ID)}
          >
            {t("Installatiebewijs herstellen", "Restore installation record")}
          </button>
        ) : item.CanDownload && !offline ? (
          <button
            disabled={protectedMode || free < 0}
            onClick={() => select(item)}
          >
            {t("Opnieuw downloaden", "Download again")}
          </button>
        ) : null}
      </div>
    );
  }
  return (
    <section class="integrity" aria-labelledby="audit-title">
      <div class="wk-title">
        <div>
          <h2 id="audit-title">{t("Bestandscontrole", "File integrity")}</h2>
          {finished && !running && (
            <small>
              {t("Laatste controle", "Last check")} ·{" "}
              {new Intl.DateTimeFormat(intlLocales(locale), {
                dateStyle: "medium",
                timeStyle: "short",
              }).format(stamp)}
            </small>
          )}
        </div>
        {running ? (
          <button disabled={!!busy} onClick={() => run("pause")}>
            {t("Controle stoppen", "Stop check")}
          </button>
        ) : (
          <button disabled={blocked} onClick={() => run("audit")}>
            {t("Bestanden controleren", "Check files")}
          </button>
        )}
      </div>
      {running && audit ? (
        <div>
          <progress
            aria-label={t("Voortgang bestandscontrole", "File check progress")}
            max={audit.Total || 1}
            value={audit.Total > 0 ? audit.Checked : undefined}
          />
          <small role="status">
            {audit.Total > 0
              ? fmt.format(audit.Checked) +
                t(" van ", " of ") +
                fmt.format(audit.Total) +
                " · "
              : ""}
            {audit.Current || t("Bestanden zoeken…", "Looking for files…")}
          </small>
        </div>
      ) : (
        <p>
          {t(
            "Controleer lokaal of je ZIM-bestanden compleet en leesbaar zijn. Grote bestanden kunnen meer tijd kosten.",
            "Check whether your local ZIM files are complete and readable. Large files may take longer.",
          )}
        </p>
      )}
      {audit?.Error && (
        <p role="alert">{translate(locale, wikiEN, audit.Error)}</p>
      )}
      {!running && finished && !items.length && !audit?.Error && (
        <p>
          {t(
            "Geen bestanden gevonden om te controleren.",
            "No files found to check.",
          )}
        </p>
      )}
      {issues.length > 0 && <div>{issues.map(row)}</div>}
      {validated.length > 0 && (
        <details>
          <summary>
            {t("In orde", "Verified")} ({fmt.format(validated.length)})
          </summary>
          {validated.map(row)}
        </details>
      )}
      {issues.some((item) => item.CanRestore) && (
        <small>
          {t(
            "Herstel van het installatiebewijs controleert de inhoud en leesbaarheid opnieuw zonder download.",
            "Restoring a record checks the contents and readability again without downloading.",
          )}
        </small>
      )}
      <dialog
        class="wk-dialog"
        ref={modal}
        aria-labelledby="repair-title"
        onClose={() => select(null)}
      >
        {repair && (
          <>
            <h2 id="repair-title">
              {t("Editie opnieuw downloaden?", "Download this edition again?")}
            </h2>
            <b>{repair.Title}</b>
            <small>{repair.File}</small>
            <p>
              {t(
                "De volledige editie wordt via internet opgehaald en gecontroleerd. Een beschadigd bestand blijft op de schijf staan en neemt ruimte in.",
                "The full edition will be downloaded and verified. A damaged file stays on the drive and continues to use storage.",
              )}
            </p>
            <div class="wk-title">
              <button autoFocus onClick={() => modal.current?.close()}>
                {t("Annuleren", "Cancel")}
              </button>
              <button
                class="switch"
                disabled={
                  protectedMode ||
                  free < 0 ||
                  !issues.some(
                    (item) =>
                      item.ID === repair.ID &&
                      item.File === repair.File &&
                      item.CanDownload,
                  )
                }
                onClick={() => {
                  modal.current?.close();
                  void run("repair", repair.ID);
                }}
              >
                {t("Download bevestigen", "Confirm download")}
              </button>
            </div>
          </>
        )}
      </dialog>
    </section>
  );
}
