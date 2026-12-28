import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale} from "./i18n.ts";
type TimedSource = {
  State:string; Scope?:string; WorkChunks?:number; Chunks:number;
  Indexed:number; Total:number; EstimateSeconds?:number;
};
export function summarizeIndex(rows:TimedSource[]) {
  let total=0, done=0, seconds=0, missing=0, complete=0;
  for(const row of rows) {
    const finished=row.State==="complete";
    const weight=Math.max(1,row.WorkChunks||row.Chunks||row.Total||1);
    total+=weight;
    if(finished){complete++;done+=weight;continue}
    // A standalone topic subset is not a checkpoint in the full index.
    const fraction=row.Scope==="topic"?0:row.Total>0?row.Indexed/row.Total:row.Chunks/weight;
    done+=weight*Math.max(0,Math.min(.9999,fraction));
    if(row.EstimateSeconds && row.EstimateSeconds>0)seconds+=row.EstimateSeconds;
    else missing++;
  }
  const percentage=complete===rows.length && total?100:Math.min(99,Math.floor(100*done/(total||1)));
  return {percentage,seconds,missing,complete};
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
