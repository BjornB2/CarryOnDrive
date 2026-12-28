import {translatePair as uiPair, uiText} from "./i18n.ts";
import { LibraryLink } from "./library-link";
import { useState } from "preact/hooks";
import type { Book } from "./wiki";

type Props = {
  item?: import("./library-link").Destination;
  budget: number;
  remaining: (book: Book) => number;
  batch: (ids: string[]) => void;
  catalog: boolean;
  locale: string;
  session: string;
  removeButton: (book: Book) => import("preact").ComponentChildren;
  items: Book[];
  saved: Set<string>;
  queued: Set<string>;
  size: (n: number) => string;
  canAdd: (b: Book) => boolean;
  download: (b: Book) => void;
};
export function Wada({
  budget,
  remaining,
  batch,
  catalog,
  item,
  removeButton,
  locale,
  session,
  items,
  saved,
  queued,
  size,
  canAdd,
  download,
}: Props) {
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  const [board, select] = useState(item?.Title || "");
  const variants = items.filter(
    (b) => b.Name.startsWith("wadamesh-") && (catalog || saved.has(b.ID)),
  );
  const missing = variants.filter((b) => !saved.has(b.ID) && !queued.has(b.ID));
  const needed = missing.reduce((total, b) => total + remaining(b), 0);
  const onDisk = variants.filter((b) => saved.has(b.ID)).length;
  const names = [...new Set(variants.map((b) => b.Title))].sort((a, b) =>
    a.localeCompare(b, locale),
  );
  const [runtime, setRuntime] = useState(item?.ID || "");
  const kits = items.filter(
    (b) => b.Name.startsWith("radio-cli-") && (catalog || saved.has(b.ID)),
  );
  const browserBytes = items.filter(b =>
    b.Purpose === "browser" && /^(chrome|brave)-/.test(b.SoftwareSeries || "") &&
    !saved.has(b.ID) && !queued.has(b.ID)
  ).reduce((sum,b)=>sum+remaining(b),0);
  const kit = kits.find((b) => b.ID === runtime);
  const action = (b: Book) =>
    saved.has(b.ID) ? (
      <div class="wk-task-actions">
        {catalog && <LibraryLink book={b} locale={locale} />}
        <form
          action="/api/software-copy"
          method="post"
          target="_blank"
          rel="noopener noreferrer"
        >
          <input type="hidden" name="session" value={session} />
          <input type="hidden" name="id" value={b.ID} />
          <button type="submit">{t("Kopie opslaan", "Save a copy")}</button>
        </form>
        {catalog && removeButton(b)}
      </div>
    ) : (
      <button
        disabled={queued.has(b.ID) || !canAdd(b) || remaining(b) + (b === kit ? browserBytes : 0) > budget}
        onClick={() => download(b)}
      >
        {queued.has(b.ID)
          ? t("In wachtrij", "Queued")
          : t("Downloaden", "Download")}
      </button>
    );
  const pack = {
    ID: "wada",
    Title: "WadaMesh",
    Name: "wada",
    Category: "software",
    Purpose: "radio",
  };
  const chosen = names.includes(board) ? board : "";
  return (
    <>
      {names.length > 0 && (
        <section class="radio-group wada" id="library-wada" tabIndex={-1}>
          <h3>{uiText("MeshCore · WadaMesh")}</h3>
          {catalog && (
            <div class="radio-title">
              <div>
                <p>{" "}{uiText("ALLFATHER-BV ·")}{" "}{names.length} {t("apparaten", "devices")} ·{" "}
                  {variants.length} {t("bestanden", "files")} ·{" "}
                  {size(variants.reduce((total, b) => total + b.Size, 0))}
                </p>
                <small aria-live="polite">
                  {onDisk > 0 && onDisk < variants.length ? (
                    <LibraryLink book={pack} locale={locale}>
                      {onDisk} {t("in bibliotheek", "in library")}
                    </LibraryLink>
                  ) : (
                    onDisk + " / " + variants.length
                  )}{" "}
                  · {variants.length - onDisk - missing.length}{" "}
                  {t("in wachtrij", "queued")}
                  {missing.length > 0 && (
                    <>
                      {" "}
                      · {size(needed)} {t("te downloaden", "to download")}
                    </>
                  )}
                  {needed > budget && (
                    <>
                      {" "}
                      · {t("Te weinig vrije ruimte", "Not enough free space")}
                    </>
                  )}
                </small>
              </div>
              {onDisk === variants.length ? (
                <LibraryLink book={pack} locale={locale} />
              ) : (
                <button
                  class="switch"
                  disabled={
                    !missing.length || needed > budget || !missing.every(canAdd)
                  }
                  onClick={() => batch(missing.map((b) => b.ID))}
                >
                  {missing.length
                    ? t("Pakket downloaden", "Download package")
                    : t("Pakket in wachtrij", "Package queued")}
                </button>
              )}
            </div>
          )}
          {(!catalog || onDisk < variants.length) && (
            <>
              <label>
                {catalog
                  ? t("Of kies één apparaat", "Or choose one device")
                  : t("Apparaat", "Device")}
                <select
                  value={chosen}
                  onChange={(e) => select(e.currentTarget.value)}
                >
                  <option value="">
                    {t("Kies een apparaat", "Choose a device")} ({names.length})
                  </option>
                  {names.map((n) => (
                    <option value={n}>{n}</option>
                  ))}
                </select>
              </label>
              {chosen && (
                <>
                  <p>
                    {t(
                      "Bewaar de originele bestandsnaam. Open de MeshCore-flasher en kies Custom Firmware. Een bestand dat eindigt op -merged.bin wist de flash. Maak eerst een back-up. WadaMesh is via deze route in Brave succesvol op een T-Deck geflasht.",
                      "Keep the original filename. Open the MeshCore flasher and choose Custom Firmware. Files ending in -merged.bin erase flash. Back up first. WadaMesh was successfully flashed to a T-Deck this way in Brave.",
                    )}
                  </p>
                  {variants
                    .filter((b) => b.Title === chosen)
                    .map((b) => (
                      <div
                        key={b.ID}
                        id={"library-" + b.ID}
                        tabIndex={-1}
                        class="radio-row"
                      >
                        <div>
                          <b>
                            {b.Name.endsWith("-merged")
                              ? t("Volledige installatie", "Full installation")
                              : t("Alleen app", "App only")}{" "}
                            · {b.Platform} · {b.Date}
                          </b>
                          <p>{b.Description}</p>
                          <small>
                            {b.File.split("/").pop()} · {size(b.Size)}
                          </small>
                        </div>
                        {action(b)}
                      </div>
                    ))}
                </>
              )}
            </>
          )}
        </section>
      )}
      {kits.length > 0 && (
        <details class="mobile-apps wada" open={!!kit}>
          <summary>{uiText("Command-line tools · Meshtastic + MeshCore")}</summary>
          <p>{uiText("Meshtastic 2.7.11 · meshcore-cli 1.6.18 · Python 3.12.16")}</p>
          <label>
            {t("Systeem en processor", "System and processor")}
            <select
              value={kit?.ID || ""}
              onChange={(e) => setRuntime(e.currentTarget.value)}
            >
              <option value="">
                {t("Kies een systeem", "Choose a system")}
              </option>
              {kits.map((b) => (
                <option key={b.ID} value={b.ID}>
                  {b.Platform} · {b.Name.split("-").pop()}
                </option>
              ))}
            </select>
          </label>
          {kit && (
            <div class="radio-row" id={"library-" + kit.ID} tabIndex={-1}>
              <p>
                {kit.Description} · {size(kit.Size)}
                {catalog && !saved.has(kit.ID) && !queued.has(kit.ID) && browserBytes > 0 &&
                  <small>+ {size(browserBytes)} · {t("gedeelde installers voor Chrome en Brave", "shared Chrome and Brave installers")}</small>}
              </p>
              {action(kit)}
            </div>
          )}
        </details>
      )}
    </>
  );
}
