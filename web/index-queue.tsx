import {translatePair as uiPair, formatLocale} from "./i18n.ts";
import "./index-queue.css";

export type IndexQueueItem = {ID:string; Title:string; State:string; Model?:string};

// The server owns queue membership and processing order. This view has no
// selection callbacks, local queue state, sorting or side effects.
export function IndexQueue({locale,items,running,sourceID}: {
  locale:string; items:readonly IndexQueueItem[]; running:boolean; sourceID?:string;
}) {
  const t=(nl:string,en:string)=>uiPair(locale,nl,en);
  const title=t("Indexeerwachtrij","Indexing queue");
  const count=items.length.toLocaleString(formatLocale(locale));
  function state(item:IndexQueueItem) {
    if(item.State==="error"||item.State==="no-text")return item.State;
    if(running && item.ID===sourceID)return "active";
    if(!running && item.State==="active")return "paused";
    return item.State;
  }
  function stateLabel(value:string) {
    switch(value) {
      case "active":return t("Bezig","Running");
      case "paused":return t("Gepauzeerd","Paused");
      case "error":return t("Mislukt","Failed");
      case "no-text":return t("Tekst ontbreekt","Text unavailable");
      default:return t("In wachtrij","Queued");
    }
  }
  function modelLabel(model?:string) {
    if(model?.startsWith("multilingual-e5-small"))return "E5-small";
    if(model?.startsWith("nomic-embed-text"))return "Nomic";
    return "";
  }
  return <section class="index-queue" aria-label={title}>
    <header><h3>{title}</h3><span>{count} {t("bronnen","sources")}</span></header>
    {items.length ? <ol tabIndex={items.length>5?0:undefined} aria-label={title}>
      {items.map(item=>{
        const value=state(item),model=modelLabel(item.Model);
        return <li key={item.ID} data-state={value} aria-current={value==="active"?"step":undefined}>
          <div class="index-queue-row"><div class="index-queue-source"><span>{item.Title||item.ID}</span>{model && <small>{model}</small>}</div>
            <span class="index-queue-state">{stateLabel(value)}</span>
          </div>
        </li>;
      })}
    </ol> : <p>{t("Geen bronnen in de wachtrij.","No sources in the queue.")}</p>}
  </section>;
}
