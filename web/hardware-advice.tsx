import {useState} from "preact/hooks";
import {hardwareAdvice,type Hardware} from "./model-advice";

// The backend records dismissal for this computer. Optimistic state is only a
// temporary UI response; failed or invalid acknowledgements restore the warning.
export function HardwareAdvice({cfg,t,session,save}:{cfg:Hardware & {HardwareWarningDismissed?:boolean};t:(nl:string,en:string)=>string;session:string;save:()=>Promise<boolean>}) {
 const nl=t("nl","en")==="nl";
 const message=hardwareAdvice(cfg,nl);
 const [dismissed,dismiss]=useState("");
 const [pending,wait]=useState("");
 if(!message || cfg.HardwareWarningDismissed || dismissed===session || pending===session) return null;
 const close=async()=>{
  const current=session;
  wait(current);
  try {
   if(await save()!==true) throw Error("failed");
   dismiss(current);
  } catch {
   // Keep the existing warning visible so dismissal can be retried.
  } finally {
   wait(value=>value===current?"":value);
  }
 };
 return <aside class="hardware-advice" role="note">
 <div class="hardware-advice-heading"><strong>{t("Let op bij lokale AI","Local AI warning")}</strong><button type="button" class="hardware-advice-close" aria-label={t("Waarschuwing sluiten","Dismiss warning")} title={t("Waarschuwing sluiten","Dismiss warning")} onClick={close}>×</button></div>
 <p>{message}</p><small>{t("Inschatting op basis van hardware en beschikbaar geheugen; geen snelheidstest.","Estimate based on hardware and available memory; not a speed test.")}</small>
 </aside>;
}
