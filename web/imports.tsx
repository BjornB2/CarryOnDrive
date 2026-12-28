import {uiText} from "./i18n.ts";
import { useEffect, useRef, useState } from "preact/hooks";
import type { Book } from "./wiki";
import { DocumentIndex } from "./document-search";
import "./imports.css";
type T = (nl: string, en: string) => string;
type Props = {
  t: T;
  session: string;
  files: Book[];
  refresh: () => Promise<Book[]>;
  scan: boolean;
};
function Metadata({
  b,
  t,
  session,
  refresh,
}: Omit<Props, "files" | "scan"> & { b: Book }) {
  const [status, set] = useState("");
  const app = b.Category === "software";
  const fields = [
    ["Title", t("Titel", "Title")],
    ...(app
      ? [
          ["Platform", "Platform"],
          ["Version", t("Versie", "Version")],
        ]
      : [
          ["Subject", t("Onderwerp", "Subject")],
          ["Language", t("Taal (bijv. nld)", "Language (e.g. eng)")],
        ]),
  ];
  return (
    <details>
      <summary>
        {b.File} · {b.Format}
      </summary>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          const data = Object.fromEntries(new FormData(e.currentTarget));
          try {
            const res = await fetch("/api/local-meta", {
              method: "POST",
              headers: { "X-Session": session },
              body: JSON.stringify({ ...data, ID: b.ID }),
            });
            if (!res.ok) throw Error();
            await refresh();
            set(t("Opgeslagen", "Saved"));
          } catch {
            set(
              t(
                "Opslaan mislukt. Controleer de schijf.",
                "Save failed. Check the drive.",
              ),
            );
          }
        }}
      >
        {fields.map(([name, label]) => (
          <label>
            {label}
            <input
              maxLength={70}
              name={name}
              defaultValue={
                name === "Subject"
                  ? b.Tags
                  : name === "Version"
                    ? b.Date
                    : (b[name as keyof Book] as string)
              }
            />
          </label>
        ))}
        <button>{t("Opslaan", "Save")}</button>
        <span role="status">{status}</span>
      </form>
    </details>
  );
}
export function Imports({ t, session, files, refresh, scan }: Props) {
  const input = useRef<HTMLInputElement>(null);
  const [running, run] = useState(false),
    [status, set] = useState(""),
    [errors, report] = useState<string[]>([]),
    [results, show] = useState<Record<string, string>>({});
  const [ctrl] = useState(() => new AbortController());
  useEffect(() => () => ctrl.abort(), []);
  async function check(batch?: File[]) {
    if (running) return;
    run(true);
    report([]);
    show({});
    const fail = (s: string) => report((old) => [...old, s]);
    const names = new Set<string>();
    try {
      for (const [i, f] of (batch || []).entries()) {
        set(
          t("Kopiëren", "Copying") +
            " " +
            (i + 1) +
            " / " +
            batch!.length +
            " · " +
            f.name,
        );
        let code: string;
        try {
          const preflight = await fetch("/api/local-check", {
            method: "POST",
            headers: { "X-Session": session },
            body: JSON.stringify({ Name: f.name, Size: f.size }),
            signal: ctrl.signal,
          });
          code = await preflight.json();
          if (code === "ok") {
            const response = await fetch("/api/local-upload", {
              method: "POST",
              headers: {
                "X-Session": session,
                "X-File": encodeURIComponent(f.name),
              },
              body: f,
              signal: ctrl.signal,
            });
            code = await response.json();
          }
        } catch {
          ctrl.signal.throwIfAborted();
          code = "drive";
        }
        if (code === "ok") names.add(f.name.normalize());
        else
          fail(
            f.name +
              " · " +
              (code === "exists"
                ? t(
                    "Bestaat al. Kies een andere naam.",
                    "Already exists. Choose another name.",
                  )
                : code === "format"
                  ? t(
                      "Leeg, te groot of niet ondersteund.",
                      "Empty, too large or unsupported.",
                    )
                  : code === "space"
                    ? t("Onvoldoende ruimte", "Not enough space")
                    : t("Schrijven mislukt", "Write failed")),
          );
      }
      const list = (await refresh()).filter(
        (b) => !batch || names.has(b.File.normalize()),
      );
      const index = new DocumentIndex();
      for (const [i, b] of list.entries()) {
        ctrl.signal.throwIfAborted();
        set(
          t("Controleren", "Checking") +
            " " +
            (i + 1) +
            " / " +
            list.length +
            " · " +
            b.File,
        );
        let message = t("Software geregistreerd", "Software listed");
        if (b.Category !== "software") {
          try {
            const entry = await index.lookup(b, session, ctrl.signal);
            if (!entry.text.some((v) => v.trim())) throw Error();
            message = t("Tekst doorzoekbaar", "Searchable text");
          } catch {
            message = t(
              "Geen leesbare tekst. Controleer het bestand.",
              "No readable text. Check the file.",
            );
            fail(b.File + " · " + message);
          }
        }
        show((old) => ({ ...old, [b.ID]: message }));
      }
      set(t("Gecontroleerd", "Checked") + " · " + list.length);
    } catch {
      set(
        t(
          "Controle onderbroken. Controleer de schijf en probeer opnieuw.",
          "Check interrupted. Check the drive and retry.",
        ),
      );
    } finally {
      run(false);
    }
  }
  return (
    <section class="own">
      <p>
        {t(
          "Documenten (PDF, EPUB tot 256 MiB en TXT tot 32 MiB) horen in",
          "Documents (PDF, EPUB up to 256 MiB and TXT up to 32 MiB) belong in",
        )}{" "}
        <code>{uiText("Library/Documents")}</code>.{" "}
        {t(
          "Installatiebestanden en archieven horen in",
          "Installers and archives belong in",
        )}{" "}
        <code>{uiText("Software/Local")}</code>.
      </p>
      {scan ? (
        <>
          <p>
            {t(
              "Vervang of verwijder bestanden in deze mappen en controleer daarna opnieuw. Submappen worden overgeslagen.",
              "Replace or remove files in these folders and check again. Subfolders are skipped.",
            )}
          </p>
          <button disabled={running} onClick={() => check()}>
            {t("Mappen controleren", "Check folders")}
          </button>
        </>
      ) : (
        <div
          class="own-drop"
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault();
            if (e.dataTransfer) check([...e.dataTransfer.files]);
          }}
        >
          <strong>{t("Sleep bestanden hierheen", "Drop files here")}</strong>
          <input
            hidden
            ref={input}
            type="file"
            multiple
            onChange={(e) => {
              check(Array.from(e.currentTarget.files || []));
              e.currentTarget.value = "";
            }}
          />
          <button
            class="switch"
            disabled={running}
            onClick={() => input.current?.click()}
          >
            {t("Bestanden kiezen", "Choose files")}
          </button>
        </div>
      )}
      <p role="status">{status}</p>
      {errors.length > 0 && (
        <ul role="alert">
          {errors.map((msg) => (
            <li>{msg}</li>
          ))}
        </ul>
      )}
      <h2>
        {t("Eigen bestanden op de schijf", "Your files on this drive")} (
        {files.length})
      </h2>
      <p>
        {t(
          "Open een bestandsnaam om de gegevens aan te passen. Alleen documenten worden inhoudelijk doorzocht. Controleer zelf de herkomst van software.",
          "Open a filename to edit details. Only documents are searched by content. Verify software sources yourself.",
        )}
      </p>
      {files.map((b) => (
        <div key={b.ID} class="own-row">
          <Metadata {...{ b, t, session, refresh }} />
          <small>{results[b.ID]}</small>
        </div>
      ))}
    </section>
  );
}
