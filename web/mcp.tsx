import {translatePair as uiPair, uiText} from "./i18n.ts";
import { MCPNotice } from "./mcp-notice";
import { useEffect, useRef, useState } from "preact/hooks";
import "./mcp.css";

type Props = { session: string; locale: string };
type Server = { ID: string; Name: string; URL: string; Enabled: boolean };
type Tool = {
  Name: string;
  Description: string;
  InputSchema: { properties?: Record<string, { type?: string }> };
};
type Reply = {
  Server?: Server;
  Servers?: Server[];
  Tools?: Tool[];
  Review?: unknown;
  Result?: string;
};
type Pending = {
  review: unknown;
  server: Server;
  tool: string;
  args: string;
  file: string;
};
const blank: Server = { ID: "", Name: "", URL: "", Enabled: true };
const portOf = (url:string) => url.match(/:(\d+)(?:\/|$)/)?.[1] || "";
const validPort = (port:string) => /^[1-9]\d{0,4}$/.test(port) && Number(port)<=65535;
const limit = 32 * 1024;
const visible = (s: string) =>
  s.replace(
    /[\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]/g,
    (c) => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0"),
  );

function useMCP({ session, locale }: Props) {
  const t = (nl: string, en: string) => (uiPair(locale, nl, en));
  const [busy, working] = useState(false);
  const [error, warn] = useState("");
  const [servers, set] = useState<Server[]>([]);
  const lock = useRef(false);
  async function send(body: object): Promise<Reply> {
    const res = await fetch("/api/mcp", {
      method: "POST",
      headers: { "X-Session": session, "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    if (res.status===502) throw Error(t("Verbinding mislukt. Controleer of de server draait en de poort klopt.", "Connection failed. Check the port and server."));
    if (!res.ok)
      throw Error(
        (await res.text()).trim() ||
          t("MCP-verzoek mislukt.", "MCP request failed."),
      );
    return res.json();
  }
  async function run(task: () => Promise<void>) {
    if (lock.current) return;
    lock.current = true;
    working(true);
    warn("");
    try {
      await task();
    } catch (e) {
      warn(e instanceof Error ? e.message : String(e));
    } finally {
      lock.current = false;
      working(false);
    }
  }
  async function update(body: object = { Action: "list" }) {
    set((await send(body)).Servers || []);
  }
  const status = error ? (
    <p role="alert">{visible(error)}</p>
  ) : busy ? (
    <p role="status">{t("Bezig…", "Working…")}</p>
  ) : null;
  return { servers, busy, run, send, update, status, t };
}

export function MCPSettings(props: Props) {
  const { servers, busy, run, send, update, status, t } = useMCP(props);
  const [draft, edit] = useState(blank);
  const [tools, show] = useState<{ id: string; list: Tool[] }>();
  useEffect(() => {
    void run(() => update());
  }, [props.session]);
  function save(remove?: Server) {
    if (
      remove &&
      !window.confirm(
        t(
          "Deze server verwijderen uit CarryOnDrive?",
          "Remove this server from CarryOnDrive?",
        ) +
          "\n" +
          remove.Name +
          "\n" +
          remove.URL,
      )
    )
      return;
    void run(async () => {
      await update(
        remove
          ? { Action: "remove", ID: remove.ID }
          : {
              Action: "save",
              Server: {
                ...draft,
                Name: draft.Name.trim() || "MCP · " + portOf(draft.URL),
                URL: draft.URL.trim(),
              },
            },
      );
      show(undefined);
      if (!remove || draft.ID === remove.ID) edit(blank);
    });
  }
  return (
    <section class="mcp mcp-settings">
      <h2>{t("MCP-servers", "MCP servers")}</h2>
      <MCPNotice t={t}/>
      <p>
        {t(
          "Koppel een vertrouwde server die al op deze computer draait. Vul de poort in. De naam is optioneel. Je bevestigt iedere opdracht voordat die wordt uitgevoerd.",
          "Connect a trusted server already running on this computer by entering its port. The name is optional. Approve each request before execution.",
        )}
      </p>
      <fieldset disabled={busy}>
        {servers.map((s) => (
          <div key={s.ID} class="mcp-entry">
            <b>{visible(s.Name)}</b> ·{" "}
            {s.Enabled
              ? t("Ingeschakeld", "Enabled")
              : t("Uitgeschakeld", "Disabled")}
            <small>{t("Poort ", "Port ")}{portOf(s.URL)}</small>
            <div class="mcp-actions">
              <button
                type="button"
                data-mcp="tools"
                disabled={!s.Enabled}
                onClick={() =>
                  run(async () => {
                    show(undefined);
                    show({
                      id: s.ID,
                      list:
                        (await send({ Action: "tools", ID: s.ID })).Tools || [],
                    });
                  })
                }
              >
                {t("Tools ophalen", "Load tools")}
              </button>
              <button type="button" data-mcp="edit" onClick={() => edit(s)}>
                {t("Bewerken", "Edit")}
              </button>
              <button type="button" data-mcp="remove" onClick={() => save(s)}>
                {t("Verwijderen", "Remove")}
              </button>
            </div>
            {tools?.id === s.ID &&
              (tools.list.length ? (
                tools.list.map((tool) => (
                  <details key={tool.Name}>
                    <summary>{visible(tool.Name)}</summary>
                    <p>{visible(tool.Description || "")}</p>
                    <pre>
                      {visible(JSON.stringify(tool.InputSchema || {}, null, 2))}
                    </pre>
                  </details>
                ))
              ) : (
                <p>
                  {t(
                    "Deze server biedt geen tools aan.",
                    "This server offers no tools.",
                  )}
                </p>
              ))}
          </div>
        ))}
        <b>
          {draft.ID
            ? t("Server bewerken", "Edit server")
            : t("Server toevoegen", "Add server")}
        </b>
        <div class="mcp-fields">
          <label>
            {t("Naam", "Name")}
            <input
              name="name"
              value={draft.Name}
              onInput={(e) => edit({ ...draft, Name: e.currentTarget.value })}
            />
          </label>
          <label>
            {t("Poort", "Port")}
            <input name="port" inputMode="numeric" maxLength={5} placeholder="27878"
              value={portOf(draft.URL)}
              onInput={e=>{
                const port=e.currentTarget.value.replace(/[^0-9]/g,"");
                e.currentTarget.value=port;
                edit({...draft,URL:port ? "http://127.0.0.1:"+port : ""});
              }} />
          </label>
        </div>
        <div class="mcp-actions">
          <label>
            <input
              type="checkbox" role="switch"
              name="enabled"
              checked={draft.Enabled}
              onChange={(e) =>
                edit({ ...draft, Enabled: e.currentTarget.checked })
              }
            />{" "}
            {t("Inschakelen", "Enable")}
          </label>
          <button
            type="button"
            data-mcp="save"
            class="mcp-primary"
            disabled={!validPort(portOf(draft.URL))}
            onClick={() => save()}
          >
            {t("Server opslaan", "Save server")}
          </button>
          {draft.ID && (
            <button type="button" onClick={() => edit(blank)}>
              {t("Annuleren", "Cancel")}
            </button>
          )}
        </div>
      </fieldset>
      {status}
    </section>
  );
}

export function MCPChat(props: Props) {
  const { servers, busy, run, send, update, status, t } = useMCP(props);
  const [id, choose] = useState("");
  const [tools, show] = useState<Tool[]>();
  const [name, select] = useState("");
  const [args, write] = useState("{}");
  const [field, bind] = useState("");
  const [file, attach] = useState<File>();
  const [pending, review] = useState<Pending>();
  const [result, display] = useState<string>();
  const active = servers.filter((s) => s.Enabled);
  const server = active.find((s) => s.ID === id) || active[0];
  const tool = tools?.find((tool) => tool.Name === name) || tools?.[0];
  const fields = Object.entries(tool?.InputSchema?.properties || {})
    .filter(([, v]) => v?.type === "string")
    .map(([k]) => k);
  const key = field || fields[0];
  function reset(next = "") {
    select(next);
    write("{}");
    bind("");
    attach(undefined);
    display(undefined);
  }
  async function prepare() {
    if (!server || !tool) return;
    display(undefined);
    let obj;
    try {
      obj = JSON.parse(args);
    } catch {}
    if (!obj || typeof obj !== "object" || Array.isArray(obj))
      throw Error(
        t("Vul een geldig JSON-object in.", "Enter a valid JSON object."),
      );
    const tooBig = t(
      "De invoer inclusief bestand mag maximaal 32 KiB zijn.",
      "Input including the file must fit within 32 KiB.",
    );
    if (file && key) {
      if (file.size > limit) throw Error(tooBig);
      let text: string;
      try {
        text = new TextDecoder("utf-8", {
          fatal: true,
          ignoreBOM: true,
        }).decode(await file.arrayBuffer());
        if (text.includes("\0")) throw Error();
      } catch {
        throw Error(
          t(
            "Selecteer een leesbaar UTF-8-tekstbestand.",
            "Choose a readable UTF-8 text file.",
          ),
        );
      }
      Object.defineProperty(obj, key, {
        value: text,
        enumerable: true,
        configurable: true,
      });
    }
    const encoded = JSON.stringify(obj);
    if (new TextEncoder().encode(encoded).length > limit) throw Error(tooBig);
    const r = await send({
      Action: "prepare",
      ID: server.ID,
      Name: tool.Name,
      Arguments: obj,
    });
    if (!r.Review)
      throw Error(t("Geen bevestiging ontvangen.", "Missing review."));
    if (
      r.Server?.ID !== server.ID ||
      r.Server.Name !== server.Name ||
      r.Server.URL !== server.URL ||
      !r.Server.Enabled
    )
      throw Error(
        t(
          "De server is gewijzigd. Sluit MCP-tools en open het opnieuw.",
          "Server changed. Close and reopen MCP tools.",
        ),
      );
    review({
      review: r.Review,
      server,
      tool: tool.Name,
      args: JSON.stringify(obj, null, 2),
      file: file ? file.name + " → " + key : "",
    });
  }
  function resolve(Approved: boolean) {
    if (!pending) return;
    void run(async () => {
      review(undefined);
      const r = await send({
        Action: "resolve",
        Review: pending.review,
        Approved,
      });
      display(
        Approved
          ? r.Result || t("Afgerond zonder tekst.", "Completed without text.")
          : t("Geannuleerd.", "Cancelled."),
      );
    });
  }
  return (
    <details
      class="mcp mcp-chat"
      onToggle={(e) => {
        if (e.currentTarget.open && !pending)
          void run(async () => {
            show(undefined);
            reset();
            choose("");
            await update();
          });
      }}
    >
      <summary>{t("Geavanceerd · handmatig testen", "Advanced · manual testing")}</summary>
      {!active.length && !busy ? (
        <p>
          {t(
            "Voeg een lokale server toe en schakel die in via Instellingen → MCP-servers.",
            "Add and enable a local server under Settings → MCP servers.",
          )}
        </p>
      ) : null}
      {server && !pending && (
        <fieldset disabled={busy}>
          <div class="mcp-actions">
            <label>{" "}{uiText("Server")}{" "}<select
                name="server"
                value={server.ID}
                onChange={(e) => {
                  choose(e.currentTarget.value);
                  show(undefined);
                  reset();
                }}
              >
                {active.map((s) => (
                  <option key={s.ID} value={s.ID}>
                    {visible(s.Name)}
                  </option>
                ))}
              </select>
            </label>
            <button
              type="button"
              data-mcp="tools"
              onClick={() =>
                run(async () => {
                  show(undefined);
                  reset();
                  show(
                    (await send({ Action: "tools", ID: server.ID })).Tools ||
                      [],
                  );
                })
              }
            >
              {t("Tools ophalen", "Load tools")}
            </button>
          </div>
          <small>{visible(server.URL)}</small>
          {tools && !tools.length && (
            <p>{t("Geen tools beschikbaar.", "No tools available.")}</p>
          )}
          {tool && (
            <div key={tool.Name}>
              <label>{" "}{uiText("Tool")}{" "}<select
                  name="tool"
                  value={tool.Name}
                  onChange={(e) => reset(e.currentTarget.value)}
                >
                  {tools?.map((v) => (
                    <option key={v.Name} value={v.Name}>
                      {visible(v.Name)}
                    </option>
                  ))}
                </select>
              </label>
              <small>{visible(tool.Description || "")}</small>
              <details>
                <summary>{t("Invoerschema", "Input schema")}</summary>
                <pre>
                  {visible(JSON.stringify(tool.InputSchema || {}, null, 2))}
                </pre>
              </details>
              <label>
                {t("Invoer (JSON)", "Input (JSON)")}
                <textarea
                  name="args"
                  rows={4}
                  spellcheck={false}
                  value={args}
                  onInput={(e) => write(e.currentTarget.value)}
                />
              </label>
              {!!fields.length && (
                <details>
                  <summary>
                    {t("Tekstbestand toevoegen", "Attach text file")}
                  </summary>
                  <p>
                    {t(
                      "De tekst vervangt de waarde van het gekozen veld. Maximaal 32 KiB inclusief de overige invoer.",
                      "The text replaces the selected field. Maximum 32 KiB including all other input.",
                    )}
                  </p>
                  <label>
                    {t("Veld", "Field")}
                    <select
                      name="field"
                      value={key}
                      onChange={(e) => bind(e.currentTarget.value)}
                    >
                      {fields.map((f) => (
                        <option value={f}>{visible(f)}</option>
                      ))}
                    </select>
                  </label>
                  <input
                    key={file ? "selected" : "empty"}
                    type="file"
                    accept="text/*,.json,.csv,.md"
                    onChange={(e) => attach(e.currentTarget.files?.[0])}
                  />
                </details>
              )}
              {file && (
                <div class="mcp-actions">
                  <span>
                    {visible(file.name)} → {visible(key)}
                  </span>
                  <button type="button" onClick={() => attach(undefined)}>
                    {t("Loskoppelen", "Detach")}
                  </button>
                </div>
              )}
              <button
                type="button"
                class="mcp-primary"
                data-mcp="prepare"
                onClick={() => run(prepare)}
              >
                {t("Opdracht controleren", "Review request")}
              </button>
            </div>
          )}
        </fieldset>
      )}
      {pending && (
        <div class="mcp-review">
          <b>{t("Eenmalig toestemming geven?", "Allow once?")}</b>
          <p>
            {t(
              "Deze tool kan bestanden of instellingen wijzigen. Controleer de bestemming en alle gegevens voordat je ze deelt.",
              "This tool may modify files or settings. Check the destination and all data before sharing.",
            )}
          </p>
          <b>
            {visible(pending.server.Name)} · {visible(pending.tool)}
          </b>
          <small>{visible(pending.server.URL)}</small>
          {pending.file && <p>{visible(pending.file)}</p>}
          <pre dir="ltr">{visible(pending.args)}</pre>
          <div class="mcp-actions">
            <button
              type="button"
              disabled={busy}
              data-mcp="reject"
              onClick={() => resolve(false)}
            >
              {t("Weigeren", "Reject")}
            </button>
            <button
              type="button"
              class="mcp-primary"
              disabled={busy}
              data-mcp="approve"
              onClick={() => resolve(true)}
            >
              {t("Delen en uitvoeren", "Share and run")}
            </button>
          </div>
        </div>
      )}
      {status}
      {result !== undefined && (
        <pre role="status" data-mcp="result">
          {visible(result)}
        </pre>
      )}
    </details>
  );
}
