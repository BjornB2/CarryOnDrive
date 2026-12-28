(() => {
  'use strict';
  const data = window.COD_SITE_TRANSLATIONS || {};
  const names = window.COD_SITE_LANGUAGES || {en:'English'};
  const english = data.en || {};
  const normalizeText = value => String(value).replace(/\s+/g,' ').trim();
  const ids = new Map(Object.entries(english).map(([id,text])=>[normalizeText(text),id]));
  const supported = value => {
    if(typeof value !== 'string') return null;
    const base=value.toLowerCase().split(/[-_]/)[0];
    const code=base==='no'?'nb':base;
    return Object.hasOwn(names,code)&&Object.hasOwn(data,code)?code:null;
  };
  let locale='en';
  const storageKey='cod.site.language';
  let urlChoice=null,saved=null;
  try {urlChoice=supported(new URL(location.href).searchParams.get('lang'));} catch {}
  try {saved=supported(localStorage.getItem(storageKey));} catch {}
  const browserChoices=Array.isArray(navigator.languages)?navigator.languages:[navigator.language];
  const detected=browserChoices.map(supported).find(Boolean)||'en';
  locale=urlChoice||saved||detected;
  function t(source,values={}) {
    const key=ids.get(normalizeText(source));
    const result=key?(data[locale]?.[key]||english[key]):source;
    return String(result).replace(/\{(\w+)\}/g,(all,name)=>Object.hasOwn(values,name)?String(values[name]):all);
  }
  // Retain original text nodes: no translated HTML insertion, rebuilt DOM or
  // event-handler loss. Dynamic widgets refresh separately on language change.
  const textBindings=[],attributeBindings=[];
  const keyedBindings=[...document.querySelectorAll('[data-i18n]')].map(element=>({element,id:element.dataset.i18n}));
  const ignored='.brand, .language-ribbon, #site-language, #country-select, #country-name, #country-documents, .country-chips';
  const walker=document.createTreeWalker(document.body,NodeFilter.SHOW_TEXT);
  for(let node;node=walker.nextNode();) {
    if(node.parentElement?.closest('script,style,noscript,[data-i18n],'+ignored))continue;
    const original=node.textContent,id=ids.get(normalizeText(original));
    if(id)textBindings.push({node,original,id});
  }
  for(const element of document.querySelectorAll('[alt],[aria-label],[title],[data-caption]')) {
    for(const attr of ['alt','aria-label','title','data-caption']) {
      const original=element.getAttribute(attr);if(original&&ids.has(normalizeText(original)))attributeBindings.push({element,attr,original});
    }
  }
  for(const element of document.querySelectorAll('meta[name=description],meta[property="og:title"],meta[property="og:description"],meta[property="og:image:alt"]'))attributeBindings.push({element,attr:'content',original:element.content});
  const title=document.title;
  const select=document.getElementById('site-language');
  if(select) {
    select.replaceChildren(...Object.entries(names).map(([code,name])=>{
      const option=document.createElement('option');option.value=code;option.lang=code;option.textContent=name;return option;
    }));
    select.addEventListener('change',()=>setLocale(select.value,true));
  }
  function setLocale(value,explicit=false) {
    locale=supported(value)||'en';
    document.documentElement.lang=locale;
    document.documentElement.dir='ltr';
    for(const {element,id} of keyedBindings) {
      const value=data[locale]?.[id]||english[id];
      if(typeof value==='string')element.textContent=value;
    }
    for(const {node,original}of textBindings)if(node.isConnected)node.textContent=original.match(/^\s*/)[0]+t(normalizeText(original))+original.match(/\s*$/)[0];
    for(const {element,attr,original}of attributeBindings)element.setAttribute(attr,t(original));
    document.title=t(title);
    if(select) {
      const collator=new Intl.Collator(locale,{usage:'sort',sensitivity:'base'});
      select.append(...[...select.options].sort((a,b)=>collator.compare(a.text,b.text)||a.value.localeCompare(b.value)));
      select.value=locale;
    }
    if(explicit) {
      try {localStorage.setItem(storageKey,locale);}catch{}
      try {const url=new URL(location.href);url.searchParams.set('lang',locale);history.replaceState(null,'',url);}catch{}
    }
    window.dispatchEvent(new CustomEvent('cod:languagechange',{detail:{locale}}));
  }
  window.COD_I18N={t,setLocale,get locale(){return locale;},languages:names,supported};
  setLocale(locale);
})();
