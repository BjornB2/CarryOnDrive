// Browser storage is isolated by exact origin, including the launcher's port.
// This short resume cache survives a closed tab/browser without placing a
// credential in the printed URL. The server token is still process-local;
// a restarted launcher never accepts a previous process's token.
export const browserSessionKey = "carryon.browser-session";
export const browserSessionTTL = 5 * 60 * 1000;
export function rememberedBrowserSession(now = Date.now()): string {
  try { const session = sessionStorage.getItem("session"); if (session) return session; } catch {}
  try {
    const cached = JSON.parse(localStorage.getItem(browserSessionKey) || "null");
    if (cached && typeof cached.token === "string" && cached.token.length > 0 && cached.token.length <= 256 &&
        Number.isFinite(cached.expires) && cached.expires > now && cached.expires <= now + browserSessionTTL) return cached.token;
    localStorage.removeItem(browserSessionKey);
  } catch {}
  return "";
}
export function rememberBrowserSession(token: string, now = Date.now()) {
  if (!token || token.length > 256) return;
  try { sessionStorage.setItem("session", token); } catch {}
  try { localStorage.setItem(browserSessionKey, JSON.stringify({token, expires: now + browserSessionTTL})); } catch {}
}
export function forgetBrowserSession() {
  try { sessionStorage.removeItem("session"); } catch {}
  try { localStorage.removeItem(browserSessionKey); } catch {}
}
