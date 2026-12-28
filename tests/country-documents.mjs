import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {iso6393To1} from "iso-639-3";
import {groupsFor, compose, levels} from "../web/composition.ts";

const guides=JSON.parse(readFileSync("internal/library/guides.json","utf8"));
const iso3=new Map(Object.entries(iso6393To1).map(([three,two])=>[two,three]));
// Match PackageState.entry(): document language tags become canonical ISO 639-3.
const books=guides.map(p=>({
  ID:`document:${p.ID}:${p.Digest}`,Name:p.ID,Title:p.EN,Country:p.Country,
  Category:"emergency-plans",Format:"PDF",Language:iso3.get(p.Language)||p.Language,
  Profiles:p.Profiles||"",Publisher:p.Publisher,Size:p.Size,Date:p.Version,File:"",Flavour:"",
}));
const catalog={Books:books,Installed:[],Queue:[],Pending:[],Job:{},Writable:true,Reader:true};
const overview={Coverage:{}};
const grouped=(countries,languages,level="compact",manual={})=>groupsFor(books,{prefs:{Countries:countries,Preferred:languages,Language:"en"},regions:{}},overview,languages,level,manual);
const byName=(groups,name)=>groups.find(g=>g.books[0].Name===name);
const selected=(groups,profile,manual={})=>compose(groups,{Profiles:[profile],Level:"compact",Languages:null,Manual:manual},catalog).orders.map(row=>row.book.Name);
const eligible=books.filter(b=>b.Country && b.Profiles.split(",").includes("Preparedness") && b.Profiles.split(",").includes("Essential"));
assert(eligible.length>0,"country emergency fixtures missing");

for(const guide of eligible){
  for(const level of levels){
    const groups=grouped([guide.Country],[guide.Language],level);
    const row=byName(groups,guide.Name);
    for(const profile of ["Preparedness","Essential","Starter"]){
      assert(row.profiles.includes(profile),`${guide.Name}: missing ${profile} for saved country ${guide.Country} at ${level}`);
      assert(selected(groups,profile).includes(guide.Name),`${guide.Name}: not selected by ${profile}`);
    }
  }
  const foreign=grouped([guide.Country==="NL"?"BE":"NL"],[guide.Language]);
  assert.equal(byName(foreign,guide.Name).profiles.length,0,`${guide.Name}: suggested outside saved country`);
  const excluded=grouped([guide.Country],[guide.Language==="eng"?"nld":"eng"]);
  assert.equal(byName(excluded,guide.Name).profiles.length,0,`${guide.Name}: content-language preference ignored`);
}

for(const [country,expected]of [["NL",["nl-denk-vooruit"]],["BE",["be-noodplan","be-first-aid"]]]){
  assert.deepEqual(selected(grouped([country],["nld"]),"Starter").sort(),expected.sort());
}
const french=grouped(["FR"],["fra"]);
assert(selected(french,"Starter").includes("fr-72-hour-kit"));
assert(!selected(grouped(["FR"],["eng"]),"Starter").includes("fr-72-hour-kit"));
assert(selected(grouped(["CZ"],["ces"]),"Starter").includes("cz-72-hours-cs"));
assert(!selected(grouped(["CZ"],["ces"]),"Starter").includes("cz-72-hours-en"));
assert(selected(grouped(["CZ"],["eng"]),"Starter").includes("cz-72-hours-en"));

const historical=["it-civil-protection-families","lu-nuclear-alert-fr","hu-emergency-knowledge"];
const allLanguages=[...new Set(books.map(b=>b.Language))];
const allCountries=[...new Set(books.map(b=>b.Country).filter(Boolean))];
const all=grouped(allCountries,allLanguages);
for(const name of historical){
  const row=byName(all,name);assert(row,`${name}: historical document removed`);
  assert.equal(row.profiles.length,0,`${name}: historical document automatically suggested`);
}

// Profile filtering must never remove other countries or historical documents.
assert.equal(french.length,books.length);
for(const guide of books)assert(byName(french,guide.Name),`${guide.Name}: no longer available for manual selection`);
const dutch=byName(french,"nl-denk-vooruit");
const manual={[dutch.key]:{Selected:true,Variant:"default"}};
assert(selected(french,"Starter",manual).includes("nl-denk-vooruit"),"manual choice outside saved country was lost");
assert.deepEqual(selected(grouped([],allLanguages),"Preparedness"),[],"country documents selected without a country");

console.log(`PASS country documents: ${eligible.length} current country guides, saved-country profiles including Starter at all three levels, ISO 639-3 content languages, NL/BE defaults, historical opt-outs, all-country manual availability, no downloads`);
