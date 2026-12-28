export type ReaderHit = { ID: string; Path: string; Title: string; Text: string };
export type ReaderKind = "search" | "catalog" | "read" | "auto";
type Command = {
  action: "list" | "open" | "read";
  kind: ReaderKind;
  query: string;
  number?: number;
  topic?: string;
};

// Only the user's latest explicit request can cause a reader to open.
// Neither model responses nor retrieved passages are parsed as commands.
export function readerIntent(question: string): Command | undefined {
  const s = question.trim().replace(/[?!.]+$/, "").replace(/\s+/gu, " ");
  if (!s || s.length > 420 || /[\r\n]/.test(question)) return;
  const text = s.replace(/^(?:(?:kun|kan) (?:je|jij)|(?:can|could) you|please) /i, "");
  const search = text.match(/^(?:zoek (?:in (?:de |mijn )?bibliotheek|in (?:de |mijn )?collectie)(?: naar| op)?|doorzoek (?:de |mijn )?bibliotheek (?:naar|op)|search (?:the |my )?library(?: for)?|find in (?:the |my )?library) (.+)$/i);
  if (search) return { action: "list", kind: "search", query: title(search[1]) };
  const catalog = text.match(/^(?:zoek (?:boeken|documenten|bronnen)(?: over| met de titel)?|find (?:books|documents|sources)(?: about| titled)?) (.+)$/i);
  if (catalog) return { action: "list", kind: "catalog", query: title(catalog[1]) };
  if (/^(?:kun je|kan je|could you|can you|please) /i.test(s) &&
      /\b(?:bibliotheek|library)\b/i.test(s) &&
      /\b(?:zoeken|opzoeken|vinden|find|search|look up)\b/i.test(s))
    return { action: "list", kind: "auto", query: s };

  const follow = text.match(/^(?:wat (?:staat er in|zegt)|what does) (?:deze bron|die bron|dit artikel|dit document|(?:bron|source) \[?(\d+)\]?|(?:that|this|the) (?:source|article|document)) (?:over|say about) (.+)$/i);
  if (follow) return {action:"read",kind:"read",query:"",number:follow[1] ? Number(follow[1]) : undefined, topic:follow[2]};
  const open = text.match(/^(?:open|toon|show) (.+)$/i);
  const read = text.match(/^vat (.+) samen$/i) || text.match(/^(?:summari[sz]e|lees|read|geef een samenvatting van) (.+)$/i);
  if (!open && !read) return;
  const action = open ? "open" : "read";
  const target = (open || read)![1];
  const number = target.match(/^(?:(?:bron|source|resultaat|result) (?:nummer |number )?\[?(\d+)\]?|\[(\d+)\])$/i);
  if (number) return {action,kind:"read",query:"",number:Number(number[1]||number[2])};
  if (/^(?:(?:deze|die) bron|dit (?:artikel|document|boek)|(?:this|that|the) (?:source|article|document|book))$/i.test(target))
    return {action,kind:"read",query:""};
  const named = target.match(/^(?:(?:de|het|the) )?(?:(?:bibliotheek|library)[ -]?)?(artikel|article|document|boek|book|pdf|bron|source)(?: over| about)? (.+)$/i);
  if (named) return {action,kind:/^(?:boek|book|document|pdf)$/i.test(named[1])?"catalog":"search",query:title(named[2])};
  if (/^["“].+["”]$/.test(target) && /^(?:open|vat|summari[sz]e) /i.test(text))
    return {action,kind:"catalog",query:title(target)};
}

function title(s:string) {return s.trim().replace(/^["“](.+)["”]$/, "$1");}
function normalized(s:string){return s.replace(/_/g," ").replace(/\s+/g," ").trim().toLowerCase();}

export function exactReaderHit<T extends ReaderHit>(hits:T[],query:string) {
  const desired=normalized(query);
  if (!desired) return;
  const matching=hits.filter(h => [h.Title, h.Title.split(" · ").slice(1).join(" · ")].some(s=>normalized(s)===desired));
  if (matching.length===1)return matching[0];
}

export function uniqueReaderHits<T extends ReaderHit>(hits:T[]) {
  return hits.filter((h,i)=>h.ID && h.Title && hits.findIndex(other=>other.ID===h.ID && other.Path===h.Path)===i).slice(0,6);
}
