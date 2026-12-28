import {intlLocales} from "./intl.ts";
import {translatePair as uiPair, formatLocale} from "./i18n.ts";
// Treat expressions as arithmetic only. Never evaluate model output as code.
type Ratio = [bigint, bigint];
const decimalMark = (nl:boolean) => new Intl.NumberFormat(intlLocales(formatLocale(nl))).formatToParts(1.1).find(p => p.type === "decimal")?.value || ".";
function numberParts(s: string, nl: boolean): Ratio {
  const decimal = nl ? "," : ".",
    sep = nl ? "." : ",";
  const [whole, fraction = ""] = s.split(decimal);
  if (s.split(decimal).length > 2 || fraction.includes(sep)) throw Error();
  const groups = whole.split(sep);
  if (
    groups.length > 1 &&
    (groups[0].length > 3 || groups.slice(1).some((x) => x.length !== 3))
  )
    throw Error();
  return [BigInt(groups.join("") + fraction), 10n ** BigInt(fraction.length)];
}
export function calculate(input: string, nl: boolean): string | undefined {
  const s = input
    .trim()
    .replace(
      /^(?:bereken|reken uit|hoeveel is|wat is|calculate|what is)\s+/i,
      "",
    )
    .replace(/[?=]$/, "")
    .replace(/−/g, "-")
    .replace(/[×x]/gi, "*")
    .replace(/÷/g, "/");
  if (/^\d{4}-\d{2}-\d{2}$/.test(s)) return;
  if (s.length > 512 || !/[+*/-]/.test(s) || !/^[\d\s.,()+*/-]+$/.test(s))
    return;
  const tokens = s.match(/\d+(?:[.,]\d+)*|[^\s]/g) || [];
  let i = 0;
  function atom(): Ratio {
    const v = tokens[i++];
    if (v === "-" || v === "+") {
      const [a, b] = atom();
      return [v === "-" ? -a : a, b];
    }
    if (v === "(") {
      const r = sum();
      if (tokens[i++] !== ")") throw Error();
      return r;
    }
    if (!v || !/^\d/.test(v)) throw Error();
    return numberParts(v, nl);
  }
  function product(): Ratio {
    let [a, b] = atom();
    while (tokens[i] === "*" || tokens[i] === "/") {
      const divide = tokens[i++] === "/";
      const [c, d] = atom();
      if (divide && !c) throw new RangeError();
      a *= divide ? d : c;
      b *= divide ? c : d;
    }
    return [a, b];
  }
  function sum(): Ratio {
    let [a, b] = product();
    while (tokens[i] === "+" || tokens[i] === "-") {
      const plus = tokens[i++] === "+";
      const [c, d] = product();
      a = a * d + (plus ? c : -c) * b;
      b *= d;
    }
    return [a, b];
  }
  try {
    let [a, b] = sum();
    if (i !== tokens.length) return;
    const sign = a < 0n !== b < 0n && a !== 0n ? "-" : "";
    if (a < 0n) a = -a;
    if (b < 0n) b = -b;
    let result = sign + (a / b).toLocaleString(intlLocales(formatLocale(nl)));
    a %= b;
    if (a) result += decimalMark(nl);
    for (let j = 0; j < 12 && a; j++) {
      a *= 10n;
      result += String(a / b);
      a %= b;
    }
    return result + (a ? "…" : "");
  } catch (e) {
    if (e instanceof RangeError)
      return uiPair(nl, "Delen door nul kan niet.", "Cannot divide by zero.");
    return;
  }
}

function cents(s: string) {
  const [a, b] = numberParts(s, s.at(-3) === ",");
  return (a * 100n) / b;
}
const amounts = /(?:\d{1,3}(?:[.,]\d{3})+|\d+)[.,]\d{2}(?!\d)/g;
const normalize = (s: string) =>
  s.toLowerCase().replace(/\b(?:voordrager|voorrekje)\b/g, "voorrek");
export function splitBill(
  text: string,
  questions: string[],
  nl: boolean,
): string | undefined {
  const q = normalize(questions.at(-1) || "");
  if (
    !/\b(?:verdeel|verdelen|verdeling|kostenverdeling|split|share|gelijk|equally|totaalbedragen|bedragen|amounts|per persoon)\b/.test(
      q,
    )
  )
    return;
  const request = normalize(questions.join(" "));
  if (!/\b(verdeel|verdelen|split|share|kostenverdeling)\b/.test(request))
    return;
  const counts = [
    ...request.matchAll(
      /\b(twee|two|drie|three|vier|four|\d{1,2})\s+(?:dochters?|zoons?|kinderen|personen|mensen|vrienden|delen|daughters?|sons?|children|people|friends|ways?)\b/g,
    ),
  ];
  const nums: Record<string, number> = {
    twee: 2,
    two: 2,
    drie: 3,
    three: 3,
    vier: 4,
    four: 4,
  };
  const n = counts.at(-1)?.[1] || "";
  const count = nums[n] ?? Number(n);
  if (count < 2 || count > 50 || !Number.isInteger(count)) return;
  // Only apply a simple split when there are no other allocation rules.
  if (
    /%|\b(?:ongelijk|dubbel|unequal|double|ratio|betaald|paid|restbedrag)\b/.test(
      request,
    )
  )
    return;
  if (
    /\b(?:aanbetaling|deposit)\b/.test(request) &&
    !/(?:aanbetaling|deposit).{0,30}(?:niet relevant|irrelevant|not relevant)|(?:negeer|zonder|ignore|excluding).{0,15}(?:aanbetaling|deposit)/.test(
      request,
    )
  )
    return;
  if (
    /\b(?:niet gelijk|niet meer|in plaats van|andersom|instead|uneven|twice)\b/.test(
      request,
    ) ||
    /[€$]|\d+[.,]\d+/.test(request)
  )
    return;
  const lines = text.split(/\r?\n/).map((x) => normalize(x.trim()));
  const totals = lines.filter(
    (x) =>
      /^(?:totaal incl(?:usief|\.)?|factuurtotaal|eindtotaal|grand total|total incl|totaal\s*€|total\s*€)/.test(
        x,
      ) && x.includes("€"),
  );
  if (totals.length !== 1) return;
  const values = totals[0].match(amounts);
  if (values?.length !== 1 || totals[0].includes("-")) return;
  const total = cents(values[0]);
  if (!total) return;
  const named = [
    ...request.matchAll(
      /\b(?:met|with)\s+(?:(?:een|de|het|a|the)\s+)?([\p{L}-]{3,})\b/gu,
    ),
  ].map((x) => x[1]);
  const label = named.at(-1);
  let extra = 0n;
  if (label) {
    if (
      new Set(named).size !== 1 ||
      !/(?:\bzonder\b|\bwithout\b)/.test(request)
    )
      return;
    const rows = lines.filter(
      (l) => l.split(/[^\p{L}-]+/u).includes(label) && amountsIn(l).length,
    );
    if (rows.length !== 1 || rows[0].includes("-€")) return;
    const row = rows[0];
    const price = amountsIn(row).at(-1)!;
    if (/-\s*€?\s*$/.test(row.slice(0, row.lastIndexOf(price)))) return;
    extra = cents(price);
    if (extra > total || count !== 2) return;
  } else if (
    /\b(?:zonder|without|met|with|alleen|only|extra)\b/.test(request) ||
    !/\b(?:gelijk|eerlijk|evenly|equally|ieder)\b/.test(request)
  )
    return;
  const money = (v: bigint) =>
    "€ " +
    (v / 100n).toLocaleString(intlLocales(formatLocale(nl))) +
    decimalMark(nl) +
    String(v % 100n).padStart(2, "0");
  const shared = total - extra,
    each = shared / BigInt(count),
    remainder = Number(shared % BigInt(count));
  const shares = Array.from(
    { length: count },
    (_, i) => each + (i < remainder ? 1n : 0n) + (i === 0 ? extra : 0n),
  );
  if (shares.reduce((a, b) => a + b, 0n) !== total) return;
  const output = shares
    .map((v, i) => {
      const who = label
        ? (nl ? (i ? "Zonder" : "Met") : i ? "Without" : "With") + " " + label
        : (uiPair(nl, "Persoon ", "Person ")) + (i + 1);
      return "**" + who + "** · " + money(v);
    })
    .join("\n\n");
  if (/\b(?:kort|alleen|enkel|only|brief|just)\b/.test(q)) return output;
  const detail = label
    ? nl
      ? "We verdelen " +
        money(shared) +
        " gelijk. Alleen bij de eerste komt " +
        money(extra) +
        " voor het " +
        label +
        " erbij."
      : "After setting aside " +
        money(extra) +
        " for " +
        label +
        ", split " +
        money(shared) +
        " equally."
    : "";
  return (
    output +
    "\n\n" +
    detail +
    " " +
    (uiPair(nl, "Samen ", "Total ")) +
    money(total) +
    "." +
    (remainder
      ? uiPair(nl, " Het afrondingsverschil is in de bedragen verwerkt.", " The amounts include cent rounding.")
      : "")
  );
}
function amountsIn(s: string) {
  return s.match(amounts) || [];
}

// A model can propose the operations, but cannot supply new amounts or run code.
export function checkedExpression(
  question: string,
  proposal: string,
  nl: boolean,
) {
  const expr = proposal.trim();
  if (!/^[\d\s.,()+*/-]+$/.test(expr) || expr.length > 512) return;
  const numbers = (s: string) =>
    (s.match(/\d+(?:[.,]\d+)*/g) || []).sort().join("|");
  if (numbers(question) !== numbers(expr)) return;
  const value = calculate(expr, nl);
  if (value) return "`" + expr + "` = **" + value + "**";
}
