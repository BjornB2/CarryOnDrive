import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale} from "./i18n.ts";
type TimedSource = {
  State:string; Scope?:string; Model?:string; WorkChunks?:number; Chunks:number;
  Indexed:number; Total:number; EstimateSeconds?:number;
  Calibrated?:boolean; EstimateLowSeconds?:number; EstimateHighSeconds?:number;
};
const positive=(value:number|undefined)=>typeof value==="number"&&Number.isFinite(value)&&value>0?Math.min(value,Number.MAX_SAFE_INTEGER):0;
export function summarizeIndex(rows:TimedSource[]) {
  let total=0, done=0, seconds=0, missing=0, complete=0, provisional=0, lowSeconds=0, highSeconds=0;
  const baselines=new Map<string,{seconds:number;work:number}>();
  const unknown:{remaining:number; transferable:boolean; model:string}[]=[];
  for(const row of rows) {
    const finished=row.State==="complete";
    const weight=Math.max(1,positive(row.WorkChunks)||positive(row.Chunks)||positive(row.Total)||1);
    total+=weight;
    if(finished){complete++;done+=weight;continue}
    // A standalone topic subset is not a checkpoint in the full index.
    const fraction=row.Scope==="topic"?0:positive(row.Total)?positive(row.Indexed)/positive(row.Total):positive(row.Chunks)/weight;
    const progress=Math.max(0,Math.min(.9999,fraction));
    const remaining=Math.max(1,weight*(1-progress));
    done+=weight*progress;
    const estimate=positive(row.EstimateSeconds);
    if(estimate) {
      seconds+=estimate;const key=row.Model||"",basis=baselines.get(key)||{seconds:0,work:0};basis.seconds+=estimate;basis.work+=remaining;baselines.set(key,basis);
      const low=positive(row.EstimateLowSeconds),high=positive(row.EstimateHighSeconds);
      lowSeconds+=low?Math.min(estimate,low):estimate;
      highSeconds+=high?Math.max(estimate,high):estimate;
      if(row.Calibrated===false)provisional++;
    }
    else unknown.push({remaining,model:row.Model||"",transferable:!["unsupported","no-text"].includes(row.State)});
  }
  // WorkChunks uses the backend's pipeline weights. Once any remaining work
  // has an ETA, use that real baseline for a rough total rather than let one
  // unsampled source hide the whole queue. Never invent throughput from zero.
  for(const row of unknown){
    const basis=baselines.get(row.model);
    const estimate=basis?row.remaining*basis.seconds/basis.work:0;
    if(row.transferable&&Number.isFinite(estimate)&&estimate>0){seconds+=estimate;lowSeconds+=estimate*.25;highSeconds+=estimate*4;provisional++;}
    else missing++;
  }
  const percentage=complete===rows.length && total?100:Math.min(99,Math.floor(100*done/(total||1)));
  return {percentage,seconds,missing,complete,provisional,lowSeconds,highSeconds};
}
export function timeLeft(seconds:number,nl:boolean){
  if(!Number.isFinite(seconds)||seconds<=0)return "0 min";
  if(seconds<60)return "< 1 min";
  const minutes=Math.ceil(seconds/60), hours=Math.floor(minutes/60), rest=minutes%60;
  if(!hours)return minutes+" min";
  const h=uiPair(nl, " u", " h");
  if(hours<24)return hours+h+(rest?" "+rest+" min":"");
  const days=Math.floor(hours/24);
  return days+" d"+(hours%24?" "+hours%24+h:"");
}
export function finishTime(seconds:number,nl:boolean,now=new Date()){
  if(!Number.isFinite(seconds)||seconds<0)return "";
  const end=new Date(now.getTime()+seconds*1000);
  if(!Number.isFinite(end.getTime()))return "";
  const same=now.toDateString()===end.toDateString();
  return end.toLocaleString(intlLocales(formatLocale(nl)),{hour:"2-digit",minute:"2-digit",hour12:false,
    ...(same?{}:{day:"numeric",month:"short",...(end.getFullYear()===now.getFullYear()?{}:{year:"numeric"})})});
}

export function roughIndexTime(seconds:number,nl:boolean,minimum=false) {
  if(!Number.isFinite(seconds)||seconds<=0)return "0 min";
  if(minimum){
    const unit=seconds>=86400?"day":seconds>=3600?"hour":seconds>=60?"minute":"second";
    const divisor=unit==="day"?86400:unit==="hour"?3600:unit==="minute"?60:1;
    return new Intl.NumberFormat(intlLocales(formatLocale(nl)),{style:"unit",unit,unitDisplay:"long",maximumFractionDigits:0}).format(Math.max(1,Math.floor(seconds/divisor)));
  }
  if(seconds<60)return "< 1 min";
  let value:number,unit:"minute"|"hour"|"day";
  if(seconds<3600){unit="minute";value=seconds<300?Math.ceil(seconds/60):Math.ceil(seconds/300)*5;}
  else if(seconds<86400){unit="hour";value=Math.ceil(seconds/3600);}
  else {unit="day";value=Math.ceil(seconds/86400);}
  return new Intl.NumberFormat(intlLocales(formatLocale(nl)),{style:"unit",unit,unitDisplay:"long",maximumFractionDigits:0}).format(value);
}
export function indexTimeSummary(summary:ReturnType<typeof summarizeIndex>,nl:boolean) {
  return {label:summary.seconds>0?(summary.missing?"≥ ":"± ")+roughIndexTime(summary.seconds,nl,!!summary.missing):summary.missing?uiPair(nl,"Snelheid meten…","Measuring speed…"):roughIndexTime(0,nl)};
}
export function indexFinishTime(seconds:number,nl:boolean,now=new Date()) {
  if(!Number.isFinite(seconds)||seconds<=0)return "";
  const end=new Date(now.getTime()+seconds*1000);
  if(!Number.isFinite(end.getTime()))return "";
  if(seconds>=86400)return end.toLocaleDateString(intlLocales(formatLocale(nl)),{day:"numeric",month:"short",...(end.getFullYear()===now.getFullYear()?{}:{year:"numeric"})});
  if(seconds>=3600){if(end.getMinutes()||end.getSeconds()||end.getMilliseconds())end.setHours(end.getHours()+1,0,0,0);}
  else end.setMinutes(Math.ceil((end.getMinutes()+end.getSeconds()/60+end.getMilliseconds()/60000)/5)*5,0,0);
  return finishTime((end.getTime()-now.getTime())/1000,nl,now);
}
