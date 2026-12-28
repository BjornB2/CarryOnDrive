import assert from "node:assert/strict";
import { calculate, checkedExpression, splitBill } from "../web/calculator.ts";
assert.equal(calculate("0,1 + 0,2", true), "0,3");
assert.equal(calculate("2+3*4", true), "14");
assert.equal(calculate("1,000.50 / 2", false), "500.25");
assert.equal(calculate("42/(2-2)", true), "Delen door nul kan niet.");
assert.equal(
  checkedExpression("Bereken 8 keer 12 plus 5", "8*12+5", true),
  "`8*12+5` = **101**",
);
assert.equal(checkedExpression("8 en 12", "8+15", true), undefined);
assert.equal(checkedExpression("8 en 12", "alert(8+12)", true), undefined);
const bill = "1,00 Extra tas 25,00 10,00\nTotaal inclusief BTW € 120,01";
const question = "Verdeel over twee personen. Een met tas en een zonder.";
const answer = splitBill(bill, [question], true);
assert.match(answer, /65,01/);
assert.match(answer, /55,00/);
assert.equal(
  splitBill(bill, [question, "Verdeel ongelijk 60% en 40%"], true),
  undefined,
);
assert.equal(
  splitBill(bill + "\nTotaal inclusief BTW € 1,00", [question], true),
  undefined,
);
assert.equal(
  splitBill(bill, [question, "Verdeel na de aanbetaling"], true),
  undefined,
);
assert.match(
  splitBill(bill, ["Verdeel gelijk over drie personen"], true),
  /40,01[\s\S]*40,00[\s\S]*40,00/,
);
assert.match(
  splitBill("Grand total € 15.10", ["Split equally between two people"], false),
  /7.55/,
);
