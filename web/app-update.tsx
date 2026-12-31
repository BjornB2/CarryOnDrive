import {useState} from "preact/hooks";
import {translatePair, type Locale} from "./i18n.ts";
import "./app-update.css";

export type AppUpdateNotice = {Current:string; Latest:string; URL:string; Checking?:boolean; Failed?:boolean; Skipped?:boolean};
function parts(version:string):number[] | null {
  const match=/^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/.exec(version);
  if(!match) return null;
  const values=match.slice(1).map(Number);
  return values.every(Number.isSafeInteger) ? values : null;
}
function available(notice:AppUpdateNotice | null | undefined):notice is AppUpdateNotice {
  if(!notice) return false;
  const current=parts(notice.Current), latest=parts(notice.Latest);
  if(!current || !latest || notice.URL !== "https://github.com/BjornB2/CarryOnDrive/releases/tag/v"+latest.join(".")) return false;
  for(let i=0;i<3;i++) {
    if(latest[i] !== current[i]) return latest[i]>current[i];
  }
  return false;
}
export function AppUpdate({notice,locale,dismissible=false,session,writable=false}:{notice?:AppUpdateNotice | null;locale:Locale;dismissible?:boolean;session?:string;writable?:boolean}) {
  const [dismissed,setDismissed]=useState("");
  const [skipped,setSkipped]=useState("");
  const [pending,setPending]=useState("");
  const [failed,setFailed]=useState("");
  async function skip(version:string) {
    if(!session || !writable || pending) return;
    setPending(version);setFailed("");
    try {
      const response=await fetch("/api/app-update/skip",{method:"POST",headers:{"X-Session":session,"Content-Type":"application/json"},signal:AbortSignal.timeout(10000),body:JSON.stringify({Version:version})});
      if(!response.ok) throw Error();
      setSkipped(version);
    } catch {setFailed(version)} finally {setPending("")}
  }
  const t=(nl:string,en:string)=>translatePair(locale,nl,en);
  if(!available(notice) || dismissible && (notice.Skipped || dismissed===notice.Latest || skipped===notice.Latest)) return null;
  return <div class="app-update-notice" role="status" data-testid="app-update-notice">
    <div><strong>{t("Nieuwe versie van CarryOnDrive beschikbaar","A new version of CarryOnDrive is available")}</strong><span class="app-update-version">{notice.Current} → {notice.Latest}</span>
      <p>{t("Vervang de launchers en behoud de map CarryOnData.","Replace the launchers and keep the CarryOnData folder.")}</p></div>
    <div class="app-update-actions">
      <a class="app-update-download" href={notice.URL} target="_blank" rel="noopener noreferrer">{t("Update downloaden","Download update")} ↗</a>
      {dismissible && writable && session && <button class="app-update-skip" type="button" disabled={!!pending} onClick={()=>void skip(notice.Latest)}>{t("Deze versie overslaan","Skip this version")}</button>}
      {failed===notice.Latest && <small role="alert">{t("Versie overslaan is niet gelukt. Probeer het opnieuw.","Could not skip this version. Please try again.")}</small>}
    </div>
    {dismissible && <button class="app-update-dismiss" type="button" aria-label={t("Melding sluiten","Dismiss notification")} onClick={()=>setDismissed(notice.Latest)}>×</button>}
  </div>;
}
