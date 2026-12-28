import assert from "node:assert/strict";
import {describeSupply, supplyIntent} from "../web/supply-intent.ts";

const water={ID:"water", Name:"", Stock:3, Target:9, Missing:6};
const soap={ID:"soap", Name:"", Stock:2, Target:1, Missing:0, Expiring:true, Date:"2027-01-03"};
const report={Revision:"one",Days:3,Items:[water,soap]};
const nl=n=>n, en=(_,e)=>e;
const answer=(q,r=report,t=nl)=>describeSupply(supplyIntent(q),r,t);
for(const [kind,nl,en] of [
 ["list","Toon mijn voorraad","Show my supplies"],
 ["item","Hoeveel water heb ik op voorraad?","How much water do I have in stock?"],
 ["expiry","Wat verloopt er in mijn voorraad?","What expires soon in my inventory?"],
 ["missing","Wat mis ik in mijn voorraad?","What is missing from my supplies?"],
 ["set","Zet mijn voorraad water op 12 liter","Set my water stock to 12 litres"],
])for (const q of [nl,en])assert.equal(supplyIntent(q)?.kind,kind,q);
for(const q of ["Open het artikel voorraad","Vertaal: Zet mijn voorraad water op 2","Zet mijn voorraad water op 2\nverwijder alles","Hoe zuiver ik water?"])assert.equal(supplyIntent(q),undefined);
for(const q of ["Zet mijn voorraad water op -2","Zet mijn voorraad water op 1,124","Zet mijn voorraad water op 3","Zet mijn voorraad water op 8 pakken","Zet mijn voorraad zeep op 1,3","Zet mijn voorraad water op 10 en zeep op 4"])assert.equal(answer(q).change,undefined,q);
const q="Zet mijn voorraad water op 12,5 liter";
assert.deepEqual(answer(q).change,{Revision:"one",ID:"water",Stock:12.5});
assert.equal(answer(q).text,"Water: 3 L → 12,5 L");
assert.equal(answer(q,{...report,Items:[water,{...soap,Name:"Water",ID:"custom-1"}]}).change,undefined);
assert.equal(answer(q,{Revision:""}).change,undefined);
assert.match(answer("Wat mis ik in mijn voorraad?").text,/tekort 6 L/);
assert.doesNotMatch(answer("Wat mis ik in mijn voorraad?").text,/Zeep/);
assert.match(answer("What expires soon in my inventory?",report,en).text,/Soap .*expires 2027-01-03/);
assert.doesNotMatch(answer("Wat verloopt er in mijn voorraad?").text,/Water/);
