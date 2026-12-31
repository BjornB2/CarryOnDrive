import {useRef, useState} from "preact/hooks";
import {translatePair, type Locale} from "./i18n.ts";
import "./reader-prerequisite.css";

export type ReaderPrerequisiteState = {
  Required:boolean;
  Ready:boolean;
  Running:boolean;
  RestartRequired:boolean; OfflineReady?:boolean;
  Error:string;
};
export function ReaderPrerequisite({state,locale,offline,writable,busy,install,product="Kiwix"}:{
  state?:ReaderPrerequisiteState;
  locale:Locale;
  offline:boolean;
  writable:boolean;
  busy:boolean;
  install:()=>Promise<void>;
  product?:"Kiwix"|"E5-small";
}) {
  const [pending,setPending]=useState(false);
  const [failed,setFailed]=useState(false);
  const inFlight=useRef(false);
  const t=(nl:string,en:string)=>translatePair(locale,nl,en);
  if(!state?.Required || state.Ready && !state.Running && !state.RestartRequired) return null;
  const running=state.Running || pending;
  const blocked=offline && !state.OfflineReady || !writable || busy || running || state.RestartRequired;
  async function begin() {
    if(blocked || inFlight.current) return;
    inFlight.current=true;
    setPending(true);setFailed(false);
    try { await install(); }
    catch { setFailed(true); }
    finally { inFlight.current=false;setPending(false); }
  }
  return <section class="reader-prerequisite" data-testid="reader-prerequisite" aria-label="Microsoft Visual C++">
    <div>
      <strong>{product === "E5-small" ? t("E5-small heeft Microsoft Visual C++ nodig.","E5-small needs Microsoft Visual C++.") : t("Kiwix heeft Microsoft Visual C++ nodig.","Kiwix needs Microsoft Visual C++.")}</strong>
      <p>{state.OfflineReady ? t("De Microsoft-installatie staat al op deze drive. Installeren kan zonder internet; Windows vraagt om toestemming.","The Microsoft installer is already on this drive. Installation works without internet; Windows asks for permission.") : t("Wordt rechtstreeks bij Microsoft opgehaald. Windows kan om toestemming vragen.","Downloaded directly from Microsoft. Windows may ask for permission.")}</p>
      {running ? <p role="status">{t("Installatie bezig…","Installation in progress…")}</p>
        : state.RestartRequired ? <p role="status">{product === "E5-small" ? t("Start Windows opnieuw op en probeer E5-small daarna opnieuw.","Restart Windows, then try E5-small again.") : t("Start Windows opnieuw op en probeer Kiwix daarna opnieuw.","Restart Windows, then try Kiwix again.")}</p>
        : state.Error || failed ? <p role="alert">{state.Error === "cancelled"
          ? t("Installatie geannuleerd.","Installation cancelled.")
          : t("Microsoft Visual C++ kon niet worden geïnstalleerd. Probeer het opnieuw.","Microsoft Visual C++ could not be installed. Try again.")}</p>
        : null}
      {offline && !state.OfflineReady && !running && !state.RestartRequired && <p role="status">{t("Maak verbinding met internet om dit te installeren.","Connect to the internet to install this.")}</p>}
    </div>
    {!state.RestartRequired && <button type="button" disabled={blocked} aria-busy={running} onClick={()=>void begin()}>
      {t("Microsoft Visual C++ installeren","Install Microsoft Visual C++")}
    </button>}
  </section>;
}
