import {translatePair as uiPair, uiText} from "./i18n.ts";
import qrcode from "qrcode-generator";
import { useEffect, useState } from "preact/hooks";
import "./radio.css";

// Keep one active hardware window per running app. Never close an ongoing flash.
let activeDevice: Window | null = null;
export function openDevice(url: string, blocked: string) {
  if (activeDevice && !activeDevice.closed) {
    activeDevice.focus();
    window.alert(blocked);
    return;
  }
  const tab = window.open("about:blank", "_blank");
  if (tab) {
    tab.opener = null;
    activeDevice = tab;
    tab.location.replace(url);
  }
}
// Match the serial transport used by the bundled flashers.
function flasherSupport(meshCore: boolean) {
  const device = navigator as Navigator & {
    serial?: {requestPort?: unknown};
    usb?: {requestDevice?: unknown};
  };
  const polyfill = meshCore && /Android/i.test(navigator.userAgent) && "usb" in device;
  return {
    api: polyfill ? "WebUSB" : "Web Serial",
    supported: window.isSecureContext && (polyfill
      ? typeof device.usb?.requestDevice === "function"
      : typeof device.serial?.requestPort === "function"),
  };
}

export function Radio({
  offline,
  savedBrowsers,
  browsers,
  session,
  locale,
  catalog,
  disabled,
  budget,
  size,
}: {
  offline: boolean;
  savedBrowsers: string[];
  browsers: () => void;
  session: string;
  locale: string;
  catalog: boolean;
  disabled: boolean;
  budget: number;
  size: (bytes: number) => string;
}) {
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  return (
    <div class="radio-library">
      <div class="radio-title">
        <h2>{uiText("LoRa")}</h2>
        <a
          href={"/radio.html#" + locale}
          target="_blank"
          rel="noopener noreferrer"
        >
          {t("Radiohandleiding", "Radio guide")}
        </a>
      </div>
      <details class="mobile-apps">
        <summary>
          {t("Browser voor de flashers", "Browser for flashing")}
        </summary>
        <p>
          {t(
            "Deze browser meldt ondersteuning voor",
            "This browser reports support for",
          )}{" "}
          {[
            "serial" in navigator && "Web Serial",
            "usb" in navigator && "WebUSB",
            "bluetooth" in navigator && "Web Bluetooth",
          ]
            .filter(Boolean)
            .join(" · ") ||
            t("geen van de apparaatfuncties", "none of the device APIs")}
          .
        </p>
        <p>
          {t(
            "Controleer ook de USB-kabel, het stuurprogramma en de poorttoegang. Een zichtbare functie garandeert geen verbinding.",
            "Also check your USB cable, driver and port permissions. API availability does not guarantee a connection.",
          )}
        </p>
        {!offline && <p>{t("CarryOnDrive opent in je standaardbrowser. Ontbreekt Web Serial? Kopieer de lokale link naar Chrome of Brave. De offline-installers staan bij het pakket zodra ze zijn gedownload.", "CarryOnDrive opens in your default browser. If Web Serial is unavailable, copy the local link into Chrome or Brave. Offline installers appear with the pack once downloaded.")}</p>}
        {!catalog && savedBrowsers.length > 0 && (
          <p>{t("Installatiepakketten op de schijf", "Installers on this drive")} · {savedBrowsers.join(" · ")}</p>
        )}
        {((catalog && !offline) || savedBrowsers.length > 0) && (
          <button onClick={browsers}>
            {catalog
              ? t("Brave en Chrome bekijken", "Browse Brave and Chrome")
              : t("Opgeslagen software", "Saved software")}
          </button>
        )}
      </details>
      <Packs {...{ session, catalog, disabled, budget, size, t }} />
    </div>
  );
}
type Pack = {
  BrowserBytes: number;
  BrowserInstallers?: {ID:string;Title:string}[];
  Chromium: boolean;
  ChromiumBusy: boolean;
  APKURL: string;
  Store: string;
  AndroidVersion: string;
  APKSize: number;
  ClientURL: string;
  Firmware: string;
  ClientVersion: string;
  Present: boolean;
  Alternative?: string;
  Revision: string;
  Action: string;
  Total: number;
  Done: number;
  Busy: boolean;
  Ready: boolean;
  Failed: boolean;
  URL: string;
};
function RadioLink({url, label, t}: {
  url:string;
  label:string;
  t:(nl:string,en:string)=>string;
}) {
  const [message,setMessage] = useState("");
  return <div class="radio-copy">
    <input aria-label={label} readOnly value={url} onFocus={e=>e.currentTarget.select()}/>
    <button type="button" onClick={async e=>{
      const field = e.currentTarget.previousElementSibling as HTMLInputElement;
      try {
        await navigator.clipboard.writeText(url);
        setMessage(t("Link gekopieerd", "Link copied"));
      } catch {
        field.focus();
        field.select();
        setMessage(t("Kopieer de geselecteerde link handmatig.", "Copy the selected link manually."));
      }
    }}>{t("Link kopiëren","Copy link")}</button>
    <small role="status">{message}</small>
  </div>;
}

export function Packs({
  local = false,
  session,
  catalog,
  disabled,
  budget,
  size,
  t,
}: {
  session: string;
  catalog: boolean;
  disabled: boolean;
  budget: number;
  size: (n: number) => string;
  local?: boolean;
  t: (nl: string, en: string) => string;
}) {
  const [rows, set] = useState<Pack[]>([]);
  const [error, fail] = useState(false);
  const [opening, setOpening] = useState<number | null>(null);
  const chromiumBusy = rows.some(row => row.ChromiumBusy);
  const locked = opening !== null || chromiumBusy;
  const request = async (id = 0, action = "") => {
    const r = await fetch("/api/packs?id=" + id + "&action=" + action, {
      method: "POST",
      headers: { "X-Session": session },
    });
    if (!r.ok) throw Error(String(r.status));
    const data: Pack[] = await r.json();
    set(data);
    fail(false);
    return data;
  };
  useEffect(() => {
    let live = true,
      timer: number;
    async function poll() {
      try {
        const data = await request();
        if (live && data.some((s) => s.Busy))
          timer = window.setTimeout(poll, 1200);
      } catch {
        fail(true);
      }
    }
    void (async () => {
      try {
        for (const i of [0, 1]) if (live) await request(i, "check");
        if (live) await poll();
      } catch {
        fail(true);
      }
    })();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [session]);
  const [notice, announce] = useState("");
  const [browserError, setBrowserError] = useState("");
  useEffect(() => {
    if (!chromiumBusy) return;
    let live = true;
    let timer: number;
    async function refresh() {
      try {
        await request();
      } catch {
        if (live) fail(true);
      }
      if (live) timer = window.setTimeout(refresh, 2000);
    }
    timer = window.setTimeout(refresh, 2000);
    return () => { live = false; clearTimeout(timer); };
  }, [session, chromiumBusy]);
  const finishFirst = t(
    "Sluit eerst het andere radiovenster nadat de bewerking klaar is.",
    "Finish the operation and close the other radio window first.",
  );
  async function launch(i: number) {
    if (locked) return;
    if (activeDevice && !activeDevice.closed) {
      activeDevice.focus();
      setBrowserError(finishFirst);
      return;
    }
    setBrowserError("");
    setOpening(i);
    try {
      await request(i, "chromium");
    } catch (e) {
      setBrowserError(e instanceof Error && e.message === "409" ? finishFirst :
        t("Chromium kon niet starten. Controleer het browserpakket op de schijf en probeer opnieuw.",
          "Chromium could not start. Check the browser package on the drive and try again."));
      await request().catch(() => fail(true));
    } finally {
      setOpening(null);
    }
  }
  async function change(i: number, action: string) {
    const name = i ? "MeshCore" : "Meshtastic";
    if (action === "remove") {
      if (
        !window.confirm(
          t(
            "Webclient, Android-app, firmware en webflasher van " +
              name +
              " van deze schijf verwijderen?",
            "Remove the " +
              name +
              " web client, Android app, firmware and web flasher from this drive?",
          ),
        )
      )
        return;
      action += "&confirm=" + rows[i].Revision;
    }
    announce("");
    try {
      let data = await request(i, action);
      while (data[i].Busy) {
        await new Promise((r) => setTimeout(r, 1500));
        data = await request();
      }
      if (!data[i].Failed && (action.startsWith("remove") || data[i].Ready))
        announce(
          name +
            " " +
            (action.startsWith("remove")
              ? t("verwijderd", "removed")
              : t("is bijgewerkt", "is up to date")),
        );
    } catch {
      fail(true);
    }
  }
  if (!catalog && !rows.some((s) => s.Present || s.Busy) && !notice && !error)
    return !rows.length ? null : local ? <p>{t("Geen complete LoRa-pakketten geïnstalleerd.","No complete LoRa packs installed.")}</p> : (
      <p>
        {t(
          "Voeg een pakket toe via Content beheren → Losse content → LoRa.",
          "Add a pack via Manage content → Individual items → LoRa.",
        )}
      </p>
    );
  return (
    <div class="radio-group radio-library">
      <h3>{t("Complete LoRa-pakketten", "Complete LoRa packs")}</h3>
      {notice && <p role="status">{notice}</p>}
      {browserError && <p role="alert">{browserError}</p>}
      {chromiumBusy && <p role="status">{t(
        "Laat CarryOnDrive open. Sluit Chromium pas als het flashen klaar is.",
        "Keep CarryOnDrive open. Close Chromium only after flashing finishes.",
      )}</p>}
      {!local && (
        <p>
          {t(
            "Elk pakket bevat de webclient, de Android-app, de officiële webflasher en twee firmwareversies. Houd CarryOnDrive open en controleer de browserfuncties.",
            "Each pack includes the web client, Android app, official web flasher and two firmware releases. Keep CarryOnDrive open and check browser capabilities.",
          )}
        </p>
      )}
      {catalog && rows[0] && <p>
        {t("Chrome en Brave worden eenmalig als offline-installers voor macOS, Windows en Linux (DEB) meegeleverd. Voor Windows en Linux op ARM64 is alleen Brave beschikbaar. Installeer zelf de gewenste browser. Linux kan extra systeempakketten vereisen.",
           "Chrome and Brave offline installers for macOS, Windows and Linux (DEB) are downloaded once. Only Brave is included for ARM64 Windows and Linux. Install your preferred browser manually. Linux may require extra system packages.")}
        {" "}{t("Extra download", "Additional download")} · {size(rows[0].BrowserBytes)}
      </p>}
      {error && (
        <p role="alert">
          {t(
            "Actie mislukt. Open LoRa opnieuw.",
            "Action failed. Reopen LoRa.",
          )}
        </p>
      )}
      {rows.map(
        (s, i) => {
          const {api, supported} = flasherSupport(i === 1);
          return (catalog || s.Present || s.Busy) && (
            <div class="radio-row" key={i} data-pack={i}>
              <div>
                <strong>{i ? "MeshCore" : "Meshtastic"}</strong>
                <small>
                  {t("Webclient", "Web client")} {s.ClientVersion}{" "}{uiText("· Firmware")}{" "}
                  {s.Firmware}
                  {i ? " · Companion, Repeater, Room Server" : ""} ·{" "}
                  {size(s.Total)}
                </small>
                {!local && s.Ready && !s.Busy && (
                  <small>
                    {api} · {supported ? t("beschikbaar in dit venster", "available in this window")
                      : t("ontbreekt in dit venster. ", "unavailable in this window. ") +
                        (s.Chromium
                          ? t("Gebruik Chromium voor de verbinding met je radio.", "Use Chromium to connect to your radio.")
                          : t("Hier kun je de flasher alleen bekijken.", "You can only view the flasher here."))}
                    {!i && !("usb" in navigator) && t(" Voor sommige apparaten is ook WebUSB nodig.", " Some devices also require WebUSB.")}
                  </small>
                )}
                {s.Ready && !local && !locked && !s.Busy && (!supported || (!i && !("usb" in navigator))) && (
                  <div class="radio-alternatives">
                    <p>{t("Laat CarryOnDrive open. Plak de lokale link in Chrome of Brave op deze computer.", "Keep CarryOnDrive open. Paste the local link into Chrome or Brave on this computer.")}</p>
                    {s.URL && <><strong>{t("Flasher","Flasher")}</strong><RadioLink key={s.URL} url={s.URL} label="Flasher" t={t}/></>}
                    {s.ClientURL && <><strong>{t("Webclient","Web client")}</strong><RadioLink key={s.ClientURL} url={s.ClientURL} label="Webclient" t={t}/></>}
                    {s.BrowserInstallers?.map(b=>
                      <form key={b.ID} method="post" action="/api/software-copy" target="_blank" rel="noopener">
                        <input type="hidden" name="session" value={session}/>
                        <input type="hidden" name="id" value={b.ID}/>
                        <button type="submit">{t("Installer opslaan", "Save installer")} · {b.Title}</button>
                      </form>)}
                    <button type="button" onClick={()=>request().catch(()=>fail(true))}>{t("Installers op schijf opnieuw controleren", "Refresh installers on drive")}</button>
                  </div>
                )}
                {s.Busy && s.Action !== "remove" && (
                  <progress value={s.Done} max={s.Total} />
                )}
                {s.Failed && (
                  <p role="alert">
                    {t(
                      "Actie mislukt. Probeer opnieuw.",
                      "Action failed. Try again.",
                    )}
                  </p>
                )}
              </div>
              {s.Busy ? (
                <span>
                  {s.Action === "remove"
                    ? t("Verwijderen…", "Removing…")
                    : s.Action === "queued"
                      ? t("In wachtrij", "Queued")
                      : s.Action === "check"
                        ? t("Controleren…", "Checking…")
                        : size(s.Done) + " / " + size(s.Total)}
                </span>
              ) : (
                <div class="pack-actions">
                  {s.Ready && !local && !locked && (
                    <a
                      class="switch client-open"
                      target="_blank"
                      rel="noopener noreferrer"
                      href={s.ClientURL}
                      onClick={(e) => {
                        e.preventDefault();
                        openDevice(
                          s.ClientURL,
                          t(
                            "Sluit eerst het andere radiovenster nadat de bewerking klaar is.",
                            "Finish the operation and close the other radio window first.",
                          ),
                        );
                      }}
                    >
                      {t("Webclient openen", "Open web client")}
                    </a>
                  )}
                  {s.Ready && !local && !locked && (
                    <a
                      class="switch pack-open"
                      target="_blank"
                      rel="noopener noreferrer"
                      href={s.URL}
                      onClick={(e) => {
                        e.preventDefault();
                        openDevice(
                          s.URL,
                          t(
                            "Sluit eerst het andere radiovenster nadat de bewerking klaar is.",
                            "Finish the operation and close the other radio window first.",
                          ),
                        );
                      }}
                    >
                      {supported ? t("Flasher openen", "Open flasher") : t("Flasher bekijken", "View flasher")}
                    </a>
                  )}
                  {s.Ready && !local && s.Chromium && (
                    <button type="button" class="switch pack-chromium" disabled={locked}
                      onClick={() => launch(i)}>
                      {opening === i ? t("Chromium starten…", "Starting Chromium…") : t("Openen in Chromium", "Open in Chromium")}
                    </button>
                  )}
                  {catalog && (
                    <button
                      class={s.Ready ? "" : "switch"}
                      disabled={
                        disabled || locked ||
                        rows.some((x) => x.Busy) ||
                        s.Total - s.Done + s.BrowserBytes > budget
                      }
                      onClick={() =>
                        change(i, s.Present ? "update" : "install")
                      }
                    >
                      {s.Present
                        ? s.Ready
                          ? t("Controleren en bijwerken", "Check and update")
                          : t("Pakket bijwerken", "Update pack")
                        : t("Pakket downloaden", "Download pack")}
                    </button>
                  )}
                  {!s.Ready && !catalog && (
                    <small>
                      {t(
                        "Bijwerken via Losse content",
                        "Update via Individual items",
                      )}
                    </small>
                  )}
                  {(catalog || local) && s.Alternative && (
                    <button
                      disabled={disabled || locked || rows.some((x) => x.Busy)}
                      onClick={() =>
                        change(i, "switch&confirm=" + s.Alternative)
                      }
                    >
                      {t("Andere versie gebruiken", "Use other version")} ·{" "}
                      {s.Alternative}
                    </button>
                  )}
                  {(catalog || local) && s.Present && (
                    <button
                      class="danger"
                      disabled={disabled || locked || rows.some((x) => x.Busy)}
                      onClick={() => change(i, "remove")}
                    >
                      {t("Verwijderen", "Remove")}
                    </button>
                  )}
                </div>
              )}
              {!local && (catalog || s.Ready) && (
                <details class="mobile-apps">
                  <summary>{uiText("Android & iOS")}</summary>
                  <p>
                    {t(
                      "Scan met een telefoon met internet. Zonder internet kun je de APK via USB naar Android kopiëren.",
                      "Scan with an internet-connected phone. Offline, transfer the APK to Android via USB.",
                    )}
                  </p>
                  <section>
                    <PhoneLink
                      url={s.APKURL}
                      label={"Android · APK " + s.AndroidVersion}
                    />
                    <PhoneLink url={s.Store} label="iOS · App Store" />
                  </section>
                  {s.Ready && !s.Busy && (
                    <form action="/api/pack-apk" method="post">
                      <input type="hidden" name="session" value={session} />
                      <input type="hidden" name="id" value={i} />
                      <button type="submit">
                        {t("APK van schijf opslaan", "Save APK from drive")} ·{" "}
                        {size(s.APKSize)}
                      </button>
                    </form>
                  )}
                </details>
              )}
            </div>
          );
        }
      )}
    </div>
  );
}

function PhoneLink({ url, label }: { url: string; label: string }) {
  const qr = qrcode(0, "M");
  qr.addData(url);
  qr.make();
  return (
    <a href={url} target="_blank" rel="noopener noreferrer">
      <img src={qr.createDataURL(4, 16)} alt={"QR · " + label} />
      {label}
    </a>
  );
}
