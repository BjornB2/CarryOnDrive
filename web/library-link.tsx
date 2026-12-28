import {translatePair as uiPair} from "./i18n.ts";
export type Destination = {
  ID: string;
  Category: string;
  Name: string;
  Title: string;
  Format?: string;
  Purpose?: string;
};
export function visitLibrary(book: Destination) {
  window.dispatchEvent(new CustomEvent("library-item", { detail: book }));
}
export function LibraryLink({
  book,
  locale,
  children,
}: {
  book: Destination;
  locale: string;
  children?: import("preact").ComponentChildren;
}) {
  const title = uiPair(locale, "In bibliotheek", "In library");
  return (
    <button
      type="button"
      class="library-link"
      title={title + " · " + book.Title}
      onClick={(e) => {
        e.preventDefault();
        e.stopPropagation();
        visitLibrary(book);
      }}
    >
      {children || title}
    </button>
  );
}
