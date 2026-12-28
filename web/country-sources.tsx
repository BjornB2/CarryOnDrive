import {displayNames, intlLocales} from "./intl.ts";
import {translatePair as uiPair} from "./i18n.ts";
import {useState} from "preact/hooks";
import sources from "./eu-country-sources.json";
import type {Book} from "./wiki";

export function CountrySources({locale,countries,books,selected,disabled,select}:{locale:string;countries:string[];books:Book[];selected:string[];disabled:boolean;select:(book:Book)=>void}) {
  const t=(nl:string,en:string)=>uiPair(locale, nl, en);
  const [country,choose]=useState(countries.find(code=>sources.some(s=>s.country===code))||"");
  const names=displayNames(locale,{type:"region"});
  const languages=displayNames(locale,{type:"language"});
  const languageLabel=(codes:string)=>codes.split(",").map(code=>{try{return languages.of(code.trim())||code;}catch{return code;}}).join(", ");
  const ordered=[...sources].sort((a,b)=>(names.of(a.country)||a.country).localeCompare(names.of(b.country)||b.country,locale));
  return <details class="country-sources">
    <summary>{t("Officiële noodbronnen per EU-land","Official emergency sources by EU country")} · {sources.length}</summary>
    <p>{t("Officiële informatie blijft in de oorspronkelijke taal. Een website is alleen online bereikbaar; alleen gecontroleerde documenten hebben een downloadkeuze.","Official information remains in its original language. Websites require internet; only verified documents have a download option.")}</p>
    <label>{t("Land","Country")}<select aria-label={t("Land","Country")} value={country} onChange={e=>choose(e.currentTarget.value)}><option value="">{t("Alle EU-landen","All EU countries")}</option>{ordered.map(s=><option key={s.country} value={s.country}>{names.of(s.country)}</option>)}</select></label>
    {ordered.filter(s=>!country||s.country===country).map(s=>{
      const docs=books.filter(b=>s.downloads.includes(b.Name));
      return <section class="country-source-entry" key={s.country} data-country-source={s.country}>
        <h3>{names.of(s.country)}</h3><small>{s.publisher}</small>
        <a href={s.url} target="_blank" rel="noopener noreferrer">{t("Officiële website openen (online)","Open official website (online)")}</a>
        {docs.length>0?<ul>{docs.map(b=><li key={b.ID}><span>{b.Title}<small>{languageLabel(b.Language)} · {(b.Size/1e6).toLocaleString(intlLocales(locale),{maximumFractionDigits:2})} MB</small></span><button type="button" disabled={disabled||selected.includes(b.ID)} onClick={()=>select(b)}>{selected.includes(b.ID)?t("Geselecteerd","Selected"):t("Selecteren","Select")}</button></li>)}</ul>:<p>{t("In deze versie is voor dit land nog geen gecontroleerd offline document opgenomen. De officiële website is wel beschikbaar.","This version does not yet include a verified offline document for this country. Its official website is available.")}</p>}
        {s.pdfVerificationPending&&<small>{t("Aanvullende PDF-bronnen zijn gevonden; downloadverificatie staat nog open.","Additional PDF sources were found; download verification is still pending.")}</small>}
      </section>;
    })}
  </details>;
}
