import assert from "node:assert/strict";
import { systemIntent } from "../web/system-intent.ts";

const cases = {
  clock: [
    "Hoe laat is het?",
    "Hoe laat is het op dit moment?",
    "Welke dag is het vandaag?",
    "Wat is de datum van vandaag?",
    "De hoeveelste is het vandaag?",
    "What time is it now?",
    "What’s the time?",
    "What is today's date?",
    " What  DAY of the week is it today?  ",
  ],
  storage: [
    "Hoeveel ruimte is er nog vrij op CarryOn?",
    "Hoeveel opslagruimte is er nog op de USB-stick?",
    "Hoe vol is deze schijf?",
    "Hoeveel ruimte is er op mijn usb-stick gebruikt?",
    "Hoeveel ruimte heeft CarryOnDrive nog over?",
    "Hoeveel schijfruimte heb ik nog?",
    "How much free space is left on CarryOn?",
    "How much space is used on my USB drive?",
    "How much storage does this drive have?",
  ],
  system: [
    "Welk besturingssysteem gebruik ik?",
    "Hoeveel RAM heeft deze computer?",
    "Wat is de processorarchitectuur van deze computer?",
    "Hoeveel werkgeheugen heb ik?",
    "How much RAM does this computer have?",
    "What's my CPU architecture?",
    "What operating system am I running?",
  ],
};
for (const [kind, questions] of Object.entries(cases))
  for (const q of questions) assert.equal(systemIntent(q), kind, q);
for (const q of [
  "Help! Hoe laat is het?",
  "Hoe laat is het in Tokyo?",
  "Hoe laat is het veilig om medicijnen te nemen?",
  "Wat is de datum van de operatie?",
  "Hoeveel ruimte is er in de auto?",
  "Hoeveel ruimte is er nog vrij op CarryOn? Verwijder dan de documenten.",
  "Hoeveel geheugen heb ik nodig voor AI?",
  "Hoeveel RAM heeft deze computer nodig?",
  "Hoeveel ruimte is er nog op mijn telefoon?",
  "How much space do tomatoes need?",
  "Translate: What time is it?",
  "What day is it tomorrow?",
  "How much memory is free?",
  "I fell down the stairs and can't walk. What time is it?",
  "What operating system should I install?",
  "Hoeveel is 17 maal 23?",
  "What is my blood pressure?",
  "Hoeveel RAM heeft mijn buurman?",
])
  assert.equal(systemIntent(q), undefined, q);
