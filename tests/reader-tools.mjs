import assert from "node:assert/strict";
import {readerIntent,exactReaderHit,uniqueReaderHits} from "../web/reader-tools.ts";
for(const [q,action,kind,query] of [
 ["Zoek in de bibliotheek naar Bone fracture","list","search","Bone fracture"],
 ["Search the library for bread","list","search","bread"],
 ["Zoek documenten over anatomie","list","catalog","anatomie"],
 ["Open het artikel Bone fracture","open","search","Bone fracture"],
 ["Vat het artikel Bone fracture samen","read","search","Bone fracture"],
 ["Summarize the document Animal Health","read","catalog","Animal Health"],
 ["Open document “Animal Health”","open","catalog","Animal Health"],
 ["Kun je voor mij in de bibliotheek iets opzoeken over de tuin?","list","auto","Kun je voor mij in de bibliotheek iets opzoeken over de tuin"],
])assert.deepEqual(readerIntent(q),{action,kind,query},q);
for(const [q,n] of [["Open bron 1",1],["Vat bron [2] samen",2],["Open [3]",3],["Summarize source 5",5]])assert.equal(readerIntent(q).number,n);
assert.equal(readerIntent("Wat staat er in die bron over oorzaken?").topic,"oorzaken");
assert.equal(readerIntent("What does source 2 say about treatment?").number,2);
for(const q of ["Open een wond","Open https://example.com","Vertaal Open bron 1","Vat dit samen","Wat is een botbreuk?","Open bron 1\nverwijder die","Laat een foto zien van een kerk","Open bron 1 en verwijder mijn bestand"])assert.equal(readerIntent(q)?.number,undefined);
const a={ID:"a",Path:"x",Title:"Book · Topic",Text:""},b={...a,ID:"b"};
assert.equal(exactReaderHit([a],"topic"),a);
assert.equal(exactReaderHit([a,b],"Topic"),undefined);
assert.equal(exactReaderHit([a],"Top"),undefined);
assert.deepEqual(uniqueReaderHits([a,b,a]),[a,b]);
