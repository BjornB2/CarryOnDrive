package main

import (
	"encoding/json"
	"net/http"
	"sync"
)

// The loading page and the application share one listener and one login URL.
// Opening the page never redeems the application's single-use session key.
type startupPage struct {
	mu                   sync.RWMutex
	host, stage, failure string
	handler              http.Handler
}

func (s *startupPage) update(stage string)    { s.mu.Lock(); s.stage = stage; s.mu.Unlock() }
func (s *startupPage) fail(err error)         { s.mu.Lock(); s.failure = err.Error(); s.mu.Unlock() }
func (s *startupPage) install(h http.Handler) { s.mu.Lock(); s.handler = h; s.mu.Unlock() }
func (s *startupPage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Host != s.host {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	s.mu.RLock()
	h, stage, failure := s.handler, s.stage, s.failure
	s.mu.RUnlock()
	if r.URL.Path != "/api/startup" && h != nil {
		h.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == "/api/startup" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Ready        bool
			Stage, Error string
		}{h != nil, stage, failure})
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(startupHTML))
}

const startupHTML = `<!doctype html><html lang="nl"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>CarryOnDrive · Opstarten</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f8faf9;color:#243f4e;font:16px system-ui,sans-serif}.card{margin:24px;padding:36px;max-width:440px;background:white;border:1px solid #d5e1e6;border-radius:20px;box-shadow:0 12px 40px #223d4c0a}h1{font-size:24px;margin:20px 0 12px}p{line-height:1.55}small{color:#607582}.spinner{width:26px;height:26px;border:3px solid #dce8ed;border-top-color:#355c70;border-radius:50%;animation:spin 1s linear infinite}@keyframes spin{to{transform:rotate(360deg)}}@media(prefers-reduced-motion:reduce){.spinner{animation:none}}</style>
<main class="card"><div class="spinner" aria-hidden="true"></div><h1>CarryOnDrive wordt gestart</h1><p id="stage" role="status">Bibliotheek openen…</p><small id="elapsed">Een ogenblik geduld.</small></main>
<script>const started=Date.now();let finished=false;async function poll(){try{const r=await fetch('/api/startup',{cache:'no-store'});if(!r.ok)throw Error();const s=await r.json();if(s.Error){document.querySelector('h1').textContent='Opstarten is niet gelukt';document.querySelector('#stage').textContent=s.Error;document.querySelector('#elapsed').textContent='Sluit dit venster en start de launcher opnieuw.';document.querySelector('.spinner').hidden=true;finished=true;return}if(s.Ready){location.reload();return}document.querySelector('#stage').textContent=s.Stage;document.querySelector('#elapsed').textContent=Math.floor((Date.now()-started)/1000)+' seconden · Je kunt dit venster open laten.'}catch(e){document.querySelector('#stage').textContent='Wachten op de lokale launcher…'}if(!finished)setTimeout(poll,500)}poll();</script></html>`
