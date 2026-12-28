import storedNames from "./locale-display-names.json" with {type:"json"};
import {formatLocale} from "./i18n.ts";

type NameMaps = Record<string,Partial<Record<Intl.DisplayNamesOptions["type"],Record<string,string>>>>;
const localNames = storedNames as NameMaps;

// Explicit English fallback prevents browsers with reduced ICU data from
// silently using the computer's unrelated UI language for dates and numbers.
export function intlLocales(locale:string|boolean):string[] {
  return [formatLocale(locale),"en"];
}

export function displayNames(locale:string|boolean,options:Intl.DisplayNamesOptions):Intl.DisplayNames {
  const code=formatLocale(locale);
  const names=new Intl.DisplayNames(intlLocales(code),options);
  const stored=localNames[code.split(/[-_]/)[0]]?.[options.type];
  if(!stored || Intl.DisplayNames.supportedLocalesOf([code]).length) return names;
  // Node's full CLDR data supplies names missing from some browser builds.
  // This is local UI metadata, not content downloaded into the library.
  return {
    of(value:string) { return Object.hasOwn(stored,value) ? stored[value] : names.of(value); },
    resolvedOptions() { return {...names.resolvedOptions(),locale:code}; },
  };
}
