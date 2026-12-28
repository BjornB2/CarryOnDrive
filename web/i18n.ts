import languageNames from "../internal/uilocale/languages.json" with {type:"json"};
import aliases from "./ui-dutch-aliases.json" with {type:"json"};
export type Locale = keyof typeof languageNames;
type Dictionary = Record<string,string>;
const loaders = typeof window === "undefined" ? {} : import.meta.glob<{default:Dictionary}>("./locales/*.json");
const dictionaries:Partial<Record<Locale,Dictionary>> = {};
const pending:Partial<Record<Locale,Promise<void>>> = {};
let activeLocale:Locale = "en";
export const languages:Partial<Record<Locale,string>> = Object.fromEntries(Object.entries(languageNames).filter(([code]) => code === "nl" || code === "en" || Object.hasOwn(loaders, `./locales/${code}.json`)));
export function normalizeLocale(value:string):Locale {
  const code=value.toLowerCase().split(/[-_]/)[0];
  const normalized=code === "no" ? "nb" : code;
  return Object.hasOwn(languages,normalized) ? normalized as Locale : "en";
}
export function setUILocale(locale:Locale) { activeLocale=locale; }
export async function loadLocale(locale:Locale) {
  if(locale === "nl" || locale === "en" || dictionaries[locale]) return;
  if(pending[locale]) return pending[locale];
  const load=loaders[`./locales/${locale}.json`];
  if(!load) return;
  const request=load().then(module => {
    const dictionary=module.default;
    if(!dictionary || typeof dictionary !== "object" || Array.isArray(dictionary) ||
       Object.values(dictionary).some(value => typeof value !== "string")) throw new Error("Invalid interface dictionary");
    dictionaries[locale]=dictionary;
  }).finally(() => { delete pending[locale]; });
  pending[locale]=request;
  return request;
}
const surrounding=(source:string,value:string)=>(source.match(/^\s*/)?.[0] || "") + value.trim() + (source.match(/\s*$/)?.[0] || "");
const ownValue=(dictionary:Dictionary | undefined,key:string)=>dictionary && Object.hasOwn(dictionary,key) ? dictionary[key] : undefined;
const englishFor=(text:string)=>surrounding(text,ownValue(aliases as Dictionary,text.trim()) || text.trim());
function localized(locale:Locale,key:string,fallback:string) {
  const value=ownValue(dictionaries[locale],key.trim());
  if(!value) return fallback;
  return surrounding(fallback,value);
}
export function formatLocale(locale:string|boolean):string {
  return typeof locale === "boolean" ? locale ? "nl" : activeLocale === "nl" ? "en" : activeLocale : locale;
}
export function translatePair(locale:string|boolean,nl:string,en:string):string {
  const code=formatLocale(locale);
  if(code === "nl") return nl;
  if(code === "en") return en;
  return localized(code as Locale,en.trim(),en);
}
export function uiText(text:string):string {
  if(activeLocale === "nl") return text;
  const english=englishFor(text);
  return activeLocale === "en" ? english : localized(activeLocale,english,english);
}
export function translate(locale:Locale,dictionary:Dictionary,text:string):string {
  if(locale === "nl") return text;
  const english=ownValue(dictionary,text) ?? englishFor(text);
  return locale === "en" ? english : localized(locale,english,english);
}
export function editionLabel(locale:Locale,flavour:string) {
  switch(flavour) {
    case "mini":return translatePair(locale,"Alleen inleidingen","Introductions only");
    case "nopic":return translatePair(locale,"Zonder afbeeldingen","Without images");
    case "maxi":return translatePair(locale,"Met afbeeldingen","With images");
    case "full":return translatePair(locale,"Volledige editie","Full edition");
    default:return flavour;
  }
}
