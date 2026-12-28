import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale} from "./i18n.ts";
type TimedSource = {
  State:string; Scope?:string; WorkChunks?:number; Chunks:number;
  Indexed:number; Total:number; EstimateSeconds?:number;
  Calibrated?:boolean; EstimateLowSeconds?:number; EstimateHighSeconds?:number;
};
export function summarizeIndex(rows:TimedSource[]) {
  let total=0, done=0, seconds=0, missing=0, complete=0, provisional=0, lowSeconds=0, highSeconds=0;
  for(const row of rows) {
    const finished=row.State==="complete";
    const weight=Math.max(1,row.WorkChunks||row.Chunks||row.Total||1);
    total+=weight;
    if(finished){complete++;done+=weight;continue}
    // A standalone topic subset is not a checkpoint in the full index.
    const fraction=row.Scope==="topic"?0:row.Total>0?row.Indexed/row.Total:row.Chunks/weight;
    done+=weight*Math.max(0,Math.min(.9999,fraction));
    if(row.EstimateSeconds && Number.isFinite(row.EstimateSeconds) && row.EstimateSeconds>0) {
      seconds+=row.EstimateSeconds;
      lowSeconds+=row.EstimateLowSeconds && row.EstimateLowSeconds>0 && Number.isFinite(row.EstimateLowSeconds) ? Math.min(row.EstimateSeconds,row.EstimateLowSeconds):row.EstimateSeconds;
      highSeconds+=row.EstimateHighSeconds && row.EstimateHighSeconds>0 && Number.isFinite(row.EstimateHighSeconds) ? Math.max(row.EstimateSeconds,row.EstimateHighSeconds):row.EstimateSeconds;
      if(row.Calibrated===false)provisional++;
    }
    else missing++;
  }
  const percentage=complete===rows.length && total?100:Math.min(99,Math.floor(100*done/(total||1)));
  return {percentage,seconds,missing,complete,provisional,lowSeconds,highSeconds};
}
export function timeLeft(seconds:number,nl:boolean){
  if(seconds<=0)return "0 min";
  if(seconds<60)return "< 1 min";
  const minutes=Math.ceil(seconds/60), hours=Math.floor(minutes/60), rest=minutes%60;
  if(!hours)return minutes+" min";
  const h=uiPair(nl, " u", " h");
  if(hours<24)return hours+h+(rest?" "+rest+" min":"");
  const days=Math.floor(hours/24);
  return days+" d"+(hours%24?" "+hours%24+h:"");
}
export function finishTime(seconds:number,nl:boolean,now=new Date()){
  const end=new Date(now.getTime()+seconds*1000);
  const same=now.toDateString()===end.toDateString();
  return end.toLocaleString(intlLocales(formatLocale(nl)),{hour:"2-digit",minute:"2-digit",hour12:false,
    ...(same?{}:{day:"numeric",month:"short",...(end.getFullYear()===now.getFullYear()?{}:{year:"numeric"})})});
}

export function roughIndexTime(seconds:number,nl:boolean) {
  if(!Number.isFinite(seconds)||seconds<=0)return "0 min";
  if(seconds<60)return "< 1 min";
  let value:number,unit:"minute"|"hour"|"day";
  if(seconds<3600){unit="minute";value=seconds<300?Math.ceil(seconds/60):Math.ceil(seconds/300)*5;}
  else if(seconds<86400){unit="hour";value=Math.ceil(seconds/3600);}
  else {unit="day";value=Math.ceil(seconds/86400);}
  return new Intl.NumberFormat(intlLocales(formatLocale(nl)),{style:"unit",unit,unitDisplay:"long",maximumFractionDigits:0}).format(value);
}
export function indexTimeSummary(summary:ReturnType<typeof summarizeIndex>,nl:boolean) {
  return {label:summary.missing?uiPair(nl,"Snelheid meten…","Measuring speed…"):(summary.seconds>0?"± ":"")+roughIndexTime(summary.seconds,nl)};
}
export function indexFinishTime(seconds:number,nl:boolean,now=new Date()) {
  if(!Number.isFinite(seconds)||seconds<=0)return "";
  const end=new Date(now.getTime()+seconds*1000);
  if(seconds>=86400)return end.toLocaleDateString(intlLocales(formatLocale(nl)),{day:"numeric",month:"short",...(end.getFullYear()===now.getFullYear()?{}:{year:"numeric"})});
  if(seconds>=3600){if(end.getMinutes()||end.getSeconds()||end.getMilliseconds())end.setHours(end.getHours()+1,0,0,0);}
  else end.setMinutes(Math.ceil((end.getMinutes()+end.getSeconds()/60+end.getMilliseconds()/60000)/5)*5,0,0);
  return finishTime((end.getTime()-now.getTime())/1000,nl,now);
}
