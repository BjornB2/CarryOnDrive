import { useEffect, useState } from "preact/hooks";
import { pagePreview } from "./document-search";
type T = (nl: string, en: string) => string;
type Pic = { Image: string; Alt: string };
export function capability(q: string, vision: boolean, t: T) {
  if (/^(wat (kan|kun) (je|jij)|what can you do)[?!. ]*$/i.test(q))
    return t(
      "Ik kan vragen beantwoorden, teksten samenvatten of vertalen en in je lokale bibliotheek zoeken.",
      "I can answer questions, summarize or translate texts and search your local library.",
    );
  const generate =
    /\b(genereren|generate|maken|create|draw|tekenen|make)\b/i.test(q);
  if (
    !/^(kun je|kan je|kun jij|kan jij|ben je in staat|can you|are you able)\b/i.test(
      q,
    ) ||
    !/\b(afbeelding(en)?|plaatje[s]?|foto['’]?s?|illustraties?|images?|pictures?|photos?)\b/i.test(
      q,
    )
  )
    return "";
  if (
    !generate &&
    !/\b(analyseer|analyseren|bekijken|herkennen|beschrijven|analyse|analyze|describe|recognize)\b/i.test(
      q,
    )
  )
    return "";
  if (generate)
    return t(
      "Ik kan geen afbeeldingen maken. Ik kan wel een foto uit je bibliotheek opzoeken.",
      "I cannot generate images. I can look up photos in your library.",
    );
  return vision
    ? t(
        "Ja. Sleep een foto naar het invoerveld of plak hem en stel je vraag.",
        "Yes. Drop or paste a photo and ask your question.",
      )
    : t(
        "Fotoanalyse vereist een Qwen-model met beeldondersteuning. Voeg die toe via Losse content → AI.",
        "Photo analysis requires Qwen with vision support. Add it under Individual content → AI.",
      );
}
export async function photoData(file: File) {
  if (
    file.size > 20 * 1024 * 1024 ||
    !["image/png", "image/jpeg", "image/webp"].includes(file.type)
  )
    throw Error();
  const img = await createImageBitmap(file);
  try {
    const scale = Math.min(1, 1024 / Math.max(img.width, img.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.max(1, img.width * scale);
    canvas.height = Math.max(1, img.height * scale);
    canvas.getContext("2d")!.drawImage(img, 0, 0, canvas.width, canvas.height);
    return canvas.toDataURL("image/jpeg", 0.9);
  } finally {
    img.close();
  }
}
export function SourceImages({
  session,
  source,
  auto,
  pdf,
  t,
  open,
}: {
  session: string;
  source: { ID: string; Path: string; Title: string };
  auto: boolean;
  pdf: boolean;
  t: T;
  open: () => void;
}) {
  const [pics, set] = useState<Pic[]>(),
    [busy, wait] = useState(false),
    [error, fail] = useState(false);
  const [abort] = useState(() => new AbortController());
  useEffect(() => {
    if (auto) void load();
    return () => abort.abort();
  }, []);
  async function load() {
    wait(true);
    fail(false);
    try {
      if (pdf)
        set([
          {
            Image: await pagePreview(
              session,
              source.ID,
              Number(source.Path),
              abort.signal,
            ),
            Alt: source.Title,
          },
        ]);
      else {
        const r = await fetch("/api/wiki/pictures", {
          method: "POST",
          headers: { "X-Session": session },
          body: JSON.stringify({ ID: source.ID, Path: source.Path }),
          signal: abort.signal,
        });
        if (!r.ok) throw Error();
        set((await r.json()) || []);
      }
    } catch {
      fail(true);
    } finally {
      wait(false);
    }
  }
  return (
    <div class="source-media">
      {!pics ? (
        <button
          type="button"
          class="library-link"
          disabled={busy}
          onClick={load}
        >
          {busy
            ? t("Laden…", "Loading…")
            : error
              ? t("Opnieuw proberen", "Retry")
              : pdf
                ? t("Bekijk PDF-pagina", "Preview PDF page")
                : t("Afbeeldingen uit de bron", "Images from source")}{" "}
          · {source.Title}
        </button>
      ) : pics.length ? (
        pics.map((pic) => (
          <button type="button" onClick={open} title={source.Title}>
            <img src={pic.Image} alt={pic.Alt || source.Title} />
            <small>{pic.Alt || source.Title}</small>
          </button>
        ))
      ) : (
        <small>
          {t("Geen afbeelding gevonden in ", "No image found in ")}
          {source.Title}
        </small>
      )}
    </div>
  );
}

// Route explicit creation requests before text retrieval or conversation history.
export function creationPrompt(question: string) {
  const match =
    question.match(
      /^(?:(?:kun|kan|wil) (?:je|jij) |(?:can|could|would) you |please )?(?:maak|genereer|teken|schilder|draw|paint|generate|create|make)\s+(?:(?:voor mij|me)\s+)?(?:(?:een|an?|the)\s+)?(?:afbeelding|plaatje|illustratie|tekening|foto|image|picture|illustration|drawing|photo)\s*(?:van\b|of\b|:)?\s*(.+)$/i,
    ) ??
    question.match(
      /^(?:(?:kun|kan|wil) (?:je|jij) )?(?:een )?(?:afbeelding|plaatje|illustratie|foto) van (.+?) (?:maken|genereren|tekenen)[?.!]*$/i,
    );
  return match && /[\p{L}\p{N}]/u.test(match[1]) ? match[1].trim() : "";
}
