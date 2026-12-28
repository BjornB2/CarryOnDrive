import { marked, type Token, type MarkedToken } from "marked";
import type { ComponentChildren } from "preact";

// Generated bibliographies are model prose, never verified source metadata.
export function answerContent(text: string) {
  const lines = text.split("\n");
  const start = lines.findIndex(line => /^(?:bronnen|sources|references|bibliography|referenties|bibliografie|geraadpleegde bronnen|gebruikte bronnen|bronnen en referenties|sources and references)$/i.test(
    line.replace(/^\s{0,3}#{1,6}\s*/, "").replace(/[*_:]/g, "").trim(),
  ));
  return { text: start < 0 ? text : lines.slice(0, start).join("\n").trimEnd(), hadBibliography: start >= 0 };
}

// Render a fixed set of elements. Model output never becomes raw HTML.
export function Answer({
  text,
  cite,
}: {
  text: string;
  cite?: (id: number) => ComponentChildren;
}) {
  function nodes(tokens: Token[]): ComponentChildren {
    return tokens.map((token): ComponentChildren => {
      const x = token as MarkedToken;
      switch (x.type) {
        case "space":
          return null;
        case "heading":
          return <h3>{nodes(x.tokens)}</h3>;
        case "paragraph":
          return <p>{nodes(x.tokens)}</p>;
        case "strong":
          return <strong>{nodes(x.tokens)}</strong>;
        case "em":
          return <em>{nodes(x.tokens)}</em>;
        case "del":
          return <del>{nodes(x.tokens)}</del>;
        case "br":
          return <br />;
        case "hr":
          return <hr />;
        case "blockquote":
          return <blockquote>{nodes(x.tokens)}</blockquote>;
        case "code":
          return (
            <pre>
              <code>{x.text}</code>
            </pre>
          );
        case "codespan":
          return <code>{x.text}</code>;
        case "list": {
          const items = x.items.map((i) => (
            <li>
              {i.task ? (i.checked ? "☑ " : "☐ ") : null}
              {nodes(i.tokens)}
            </li>
          ));
          return x.ordered ? (
            <ol start={Number(x.start)}>{items}</ol>
          ) : (
            <ul>{items}</ul>
          );
        }
        case "table":
          return (
            <div class="ai-table">
              <table>
                <thead>
                  <tr>
                    {x.header.map((c) => (
                      <th>{nodes(c.tokens)}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {x.rows.map((row) => (
                    <tr>
                      {row.map((c) => (
                        <td>{nodes(c.tokens)}</td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          );
        case "link":
          return /^https?:\/\//i.test(x.href) ? (
            <a href={x.href} target="_blank" rel="noopener noreferrer">
              {nodes(x.tokens)}
            </a>
          ) : (
            nodes(x.tokens)
          );
        case "image":
          return x.text;
        case "text":
          if (x.tokens) return nodes(x.tokens);
          return cite
            ? x.text
                .split(/(\[\d+\])/)
                .map((s) =>
                  /^\[\d+\]$/.test(s) ? cite(Number(s.slice(1, -1))) : s,
                )
            : x.text;
        default:
          return x.raw;
      }
    });
  }
  try {
    return (
      <div class="ai-answer">
        {nodes(marked.lexer(answerContent(text).text, { gfm: true, breaks: true }))}
      </div>
    );
  } catch {
    return <div class="ai-answer">{answerContent(text).text}</div>;
  }
}
