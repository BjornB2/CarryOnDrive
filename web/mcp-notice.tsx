export function MCPNotice({t}:{t:(nl:string,en:string)=>string}){
 return <p class="mcp-notice"><small><strong>{t("Experimental", "Experimental")}</strong> · {t("MCP-resultaten verschillen per AI-model en aangesloten tool. Opdrachten kunnen mislukken of een onjuist resultaat geven. Controleer het resultaat in de betreffende app.","MCP results vary by AI model and connected tool. Requests may fail or produce incorrect results. Check the result in the relevant app.")}</small></p>;
}
