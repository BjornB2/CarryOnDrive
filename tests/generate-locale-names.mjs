// Generate UI display-name metadata from the installed Node runtime's CLDR data.
// No network requests, translation services, or generative models are involved.
import {iso6393,iso6393To1} from 'iso-639-3';
import {writeFileSync} from 'node:fs';
const codes=new Set(['mul','und','zxx','mis','en-simple']);
for(const language of iso6393){codes.add(language.iso6393);if(language.iso6391)codes.add(language.iso6391)}
for(const [a,b]of Object.entries(iso6393To1)){codes.add(a);codes.add(b)}
const regions=[];
for(let a=65;a<=90;a++)for(let b=65;b<=90;b++)regions.push(String.fromCharCode(a,b));
for(let n=1;n<1000;n++)regions.push(String(n).padStart(3,'0'));
const result={};
for(const locale of ['ga','mt','is']){
 if(!Intl.DisplayNames.supportedLocalesOf([locale]).length)throw Error('Node needs full ICU data for '+locale);
 const names={language:{},region:{}};
 for(const [type,values]of [['language',codes],['region',regions]]){
  const display=new Intl.DisplayNames(locale,{type});
  for(const code of values)try{const name=display.of(code);if(name&&name!==code)names[type][code]=name}catch{}
 }
 result[locale]=names;
}
writeFileSync('web/locale-display-names.json',JSON.stringify(result,null,2)+'\n');
console.log(Object.fromEntries(Object.entries(result).map(([code,names])=>[code,Object.fromEntries(Object.entries(names).map(([type,values])=>[type,Object.keys(values).length]))])));
