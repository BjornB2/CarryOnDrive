package main

import (
	"carryondrive/internal/catalog"
	"carryondrive/internal/library"
	"carryondrive/internal/transfer"
	"carryondrive/web"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

func main() {
	if err := start(); err != nil {
		log.Fatal(err)
	}
}
func start() (startErr error) {
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	binary, err = filepath.EvalSymlinks(binary)
	if err != nil {
		return err
	}
	native := len(os.Args) == 2 && os.Args[1] == "--native"
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	host := listener.Addr().String()
	secret := rand.Text()
	done := make(chan struct{})
	stop := sync.OnceFunc(func() { close(done) })
	ready := make(chan struct{})
	url := "http://" + host + "/#" + secret
	startup := &startupPage{host: host, stage: "Bibliotheek openen…"}
	server := http.Server{Handler: startup, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 135 * time.Second}
	result := make(chan error, 1)
	early := len(os.Args) == 1
	browserResult := make(chan error, 1)
	if early {
		log.Print("CarryOnDrive wordt gestart…")
		go func() { result <- server.Serve(listener) }()
		go func() { _, e := launchBrowser("", url, ready, done, stop, false); browserResult <- e }()
	}
	defer func() {
		if early && startErr != nil {
			startup.fail(startErr)
			// Give the already opened loading page time to display the error.
			time.Sleep(2 * time.Second)
		}
		server.Close()
	}()
	root, err := launcherRoot(binary, native)
	if err != nil {
		return err
	}
	l, err := library.Open(root)
	if err != nil {
		return err
	}
	defer l.Close()
	defer func() {
		if startErr != nil {
			l.LogDiagnostic("launcher.error", startErr.Error())
		}
	}()
	if len(os.Args) == 2 && os.Args[1] == "--inspect" {
		return json.NewEncoder(os.Stdout).Encode(l.Status())
	}
	startup.update("Ingebouwde AI-runtime voorbereiden…")
	if err := l.EnsureBundledIndexRuntime(context.Background()); err != nil {
		return fmt.Errorf("ingebouwde AI-runtime voorbereiden: %w", err)
	}
	if len(os.Args) == 2 && os.Args[1] == "--prepare-ai-runtime" {
		return json.NewEncoder(os.Stdout).Encode(l.Status())
	}
	l.LogHardware()
	// Do not consume the one-time login or idle timeout while verifying
	// and unpacking a runtime from removable media.
	var browser string
	if !native && len(os.Args) == 2 && os.Args[1] == "--chromium" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		exe, cleanup, err := prepareChromium(ctx, root)
		cancel()
		if err == nil && exe != "" {
			browser = exe
			defer cleanup()
		} else {
			cleanup()
		}
	}
	startup.update("Lokale toepassingen voorbereiden…")
	packsForDrive := radioVersions(l)
	l.Radio = packsForDrive
	defer packsForDrive.closeFlashBrowser()
	startup.update("Bibliotheek en zoekfunctie voorbereiden…")
	wiki := library.NewKiwix(l)
	defer wiki.Close()
	wiki.Schedule()
	timer := time.AfterFunc(2*time.Minute, stop)
	defer timer.Stop()
	handler := routesWithReady(l, wiki, host, secret, func() {
		if !native {
			timer.Reset(2 * time.Minute)
		}
	}, stop, func() {
		if native {
			timer.Stop()
		}
		close(ready)
	})
	l.LogDiagnostic("launcher.ready", "")
	startup.install(diagnosticHandler(l, handler))
	if !early {
		go func() { result <- server.Serve(listener) }()
	}
	if !native {
		browserAddressNotice(os.Stderr, host, l.Preferences().Language)
	}
	closeBrowser := func() {}
	if native {
		err = nativeSession(os.Stdin, os.Stdout, url, l.Preferences().Connection == "offline", stop)
	} else if !early {
		closeBrowser, err = launchBrowser(browser, url, ready, done, stop, l.Preferences().Connection == "offline")
	}
	if err != nil {
		server.Close()
		return err
	}
	defer closeBrowser()
	for {
		select {
		case e := <-browserResult:
			if e != nil {
				return e
			}
		case <-done:
			return server.Shutdown(context.Background())
		case err := <-result:
			return err
		}
	}
}
func routes(l *library.Library, wiki *library.Kiwix, host, secret string, ping, stop func()) http.Handler {
	return routesWithReady(l, wiki, host, secret, ping, stop, func() {})
}
func routesWithReady(l *library.Library, wiki *library.Kiwix, host, secret string, ping, stop, ready func()) http.Handler {
	files, _ := fs.Sub(web.Assets, "dist")
	static := http.FileServerFS(files)
	var mu sync.Mutex
	var supplyMu, journeyMu sync.Mutex
	var mcp library.MCPManager
	var radios radioServers
	flash, ok := l.Radio.(*packs)
	if !ok {
		flash = newPacks()
	}
	token := rand.Text()
	deadline := time.Now().Add(2 * time.Minute)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; worker-src 'self' blob:; img-src 'self' data: blob:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != host {
			w.WriteHeader(403)
			return
		}
		if (r.URL.Path == "/usb.html" || r.URL.Path == "/radio.html") && r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
			if r.URL.Path == "/radio.html" {
				w.Write(library.RadioGuide)
			} else {
				w.Write(library.USBGuide)
			}
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			static.ServeHTTP(w, r)
			return
		}
		if r.Method != "POST" || r.Header.Get("Origin") != "http://"+host {
			w.WriteHeader(403)
			return
		}
		key := r.Header.Get("X-Session")
		// Native form downloads stream directly to the browser without a large JS blob.
		if r.URL.Path == "/api/software-copy" || r.URL.Path == "/api/radio" || r.URL.Path == "/api/pack-apk" {
			r.Body = http.MaxBytesReader(w, r.Body, 2048)
			if r.ParseForm() != nil {
				w.WriteHeader(400)
				return
			}
			key = r.PostForm.Get("session")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/session" {
			mu.Lock()
			defer mu.Unlock()
			if secret == "" || key != secret || time.Now().After(deadline) {
				w.WriteHeader(403)
				return
			}
			secret = ""
			ready()
			json.NewEncoder(w).Encode(token)
			return
		}
		if key != token {
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/api/cad-edit", "/api/ask", "/api/search-terms", "/api/answer-policy", "/api/passage-relevance", "/api/rerank", "/api/similarity":
			if err := wiki.PauseAIIndex(r.Context()); err != nil {
				http.Error(w, "Indexering kon niet veilig worden gepauzeerd", http.StatusServiceUnavailable)
				return
			}
		}
		switch r.URL.Path {
		case "/api/ai-library":
			var req library.AIRequest
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
				w.WriteHeader(400)
				return
			}
			result, err := wiki.AILibrary(r.Context(), req)
			if err != nil {
				http.Error(w, err.Error(), 422)
				return
			}
			json.NewEncoder(w).Encode(result)
		case "/api/reader-tools":
			var req library.ReaderRequest
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
				w.WriteHeader(400)
				return
			}
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
			hits, route, err := wiki.ReaderAction(r.Context(), req)
			if err != nil {
				w.WriteHeader(422)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Tool-Route", route)
			json.NewEncoder(w).Encode(struct{ Hits []library.AIIndexHit }{hits})
		case "/api/system-facts":
			var req library.SystemRequest
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
				w.WriteHeader(400)
				return
			}
			text, route, err := wiki.ReadSystem(r.Context(), req)
			if err != nil {
				w.WriteHeader(422)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Tool-Route", route)
			json.NewEncoder(w).Encode(text)
		case "/api/ai-index/status":
			json.NewEncoder(w).Encode(wiki.AIIndexStatus())
		case "/api/ai-index/settings":
			var q library.AIIndexSettingsRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<10)).Decode(&q) != nil || wiki.SetAIIndexSettings(q) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			json.NewEncoder(w).Encode(wiki.AIIndexStatus())
		case "/api/ai-index/notice-dismiss":
			var q library.AIIndexNoticeDismissRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q) != nil {
				http.Error(w, "Invalid dismissal", http.StatusBadRequest)
				return
			}
			if err := wiki.DismissAIIndexNotice(q); err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			json.NewEncoder(w).Encode(wiki.AIIndexStatus())
		case "/api/ai-index/upgrade":
			var q library.AIIndexUpgradeRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<10)).Decode(&q) != nil {
				http.Error(w, "Invalid upgrade request", http.StatusBadRequest)
				return
			}
			if err := wiki.UpgradeAIIndex(q); err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			json.NewEncoder(w).Encode(wiki.AIIndexStatus())
		case "/api/ai-index/start":
			var q library.AIIndexStartRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<10)).Decode(&q) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if err := wiki.StartAIIndex(q); err != nil {
				l.LogDiagnostic("index.start_failed", err.Error())
				http.Error(w, err.Error(), http.StatusUnprocessableEntity)
				return
			}
			json.NewEncoder(w).Encode(wiki.AIIndexStatus())
		case "/api/ai-index/stop":
			wiki.StopAIIndex()
			json.NewEncoder(w).Encode(wiki.AIIndexStatus())
		case "/api/ai-index/search":
			var q library.AIIndexSearchRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<10)).Decode(&q) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(3 * time.Minute))
			result, err := wiki.SearchAIIndex(r.Context(), q)
			if err != nil {
				http.Error(w, err.Error(), http.StatusUnprocessableEntity)
				return
			}
			json.NewEncoder(w).Encode(result)
		case "/api/ai-cancel":
			cancelAIRequest(w, r, wiki.CancelAI)
		case "/api/ai-progress":
			json.NewEncoder(w).Encode(wiki.AIProgress())
		case "/api/ai":
			json.NewEncoder(w).Encode(wiki.AIPageInfo(r.Context()))
		case "/api/ai/hardware-warning":
			if err := l.DismissAIHardwareWarning(); err != nil {
				http.Error(w, "Waarschuwing sluiten niet opgeslagen", http.StatusConflict)
				return
			}
			json.NewEncoder(w).Encode(true)
		case "/api/ai-settings":
			var opts library.AISettingsRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&opts) != nil || l.SetAISettings(opts) != nil {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(wiki.AIInfo())
		case "/api/wiki/pictures":
			var req struct{ ID, Path string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
				w.WriteHeader(400)
				return
			}
			pics, err := wiki.Pictures(r.Context(), req.ID, req.Path)
			if err != nil {
				w.WriteHeader(503)
				return
			}
			json.NewEncoder(w).Encode(pics)
		case "/api/attachment/docx":
			data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 20<<20))
			if err != nil {
				w.WriteHeader(413)
				return
			}
			text, err := wordText(data)
			if err != nil {
				w.WriteHeader(422)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(text)
		case "/api/chats":
			var c library.ChatAction
			w.Header().Set("Cache-Control", "no-store")
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&c) != nil {
				w.WriteHeader(400)
				return
			}
			rows, e := l.Conversations(c)
			if e != nil {
				w.WriteHeader(422)
				return
			}
			json.NewEncoder(w).Encode(rows)
		case "/api/wiki/links":
			var arg struct{ ID, Path string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&arg) != nil {
				w.WriteHeader(400)
				return
			}
			links, err := wiki.ArticleLinks(r.Context(), arg.ID, arg.Path)
			if err != nil {
				w.WriteHeader(422)
				return
			}
			json.NewEncoder(w).Encode(links)
		case "/api/wiki/text":
			var arg struct{ ID, Path string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&arg) != nil {
				w.WriteHeader(400)
				return
			}
			text, e := wiki.ArticleText(r.Context(), arg.ID, arg.Path)
			if e != nil {
				w.WriteHeader(422)
				return
			}
			json.NewEncoder(w).Encode(text)
		case "/api/rerank":
			var q library.RerankRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q) != nil {
				w.WriteHeader(400)
				return
			}
			result, e := l.Rerank(r.Context(), q)
			if e != nil {
				w.WriteHeader(422)
				return
			}
			json.NewEncoder(w).Encode(result)
		case "/api/similarity":
			var q library.SemanticRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 200<<10)).Decode(&q) != nil {
				w.WriteHeader(400)
				return
			}
			scores, e := l.Similarity(r.Context(), q)
			if e != nil {
				w.WriteHeader(422)
				return
			}
			json.NewEncoder(w).Encode(scores)
		case "/api/search-terms":
			var query library.SearchTermsRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<10)).Decode(&query) != nil {
				w.WriteHeader(400)
				return
			}
			result, err := wiki.SearchTerms(r.Context(), query)
			if err != nil {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(result)
		case "/api/answer-policy":
			var query library.AnswerPolicyRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 40<<10)).Decode(&query) != nil {
				w.WriteHeader(400)
				return
			}
			result, err := wiki.AnswerPolicy(r.Context(), query)
			if err != nil {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(result)
		case "/api/passage-relevance":
			var query library.PassageRelevanceRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 80<<10)).Decode(&query) != nil {
				w.WriteHeader(400)
				return
			}
			result, err := wiki.PassageRelevance(r.Context(), query)
			if err != nil {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(result)
		case "/api/ask":
			var query library.Question
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 5<<20)).Decode(&query) != nil {
				w.WriteHeader(400)
				return
			}
			if err := wiki.CheckAnswerPolicy(r.Context(), query); err != nil {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(18 * time.Minute))
			if r.Header.Get("Accept") == "application/x-ndjson" {
				w.Header().Set("Content-Type", "application/x-ndjson")
				w.Header().Set("Cache-Control", "no-store")
				enc := json.NewEncoder(w)
				controller := http.NewResponseController(w)
				var usage library.ToolUse
				answer, err := wiki.AskWithTools(r.Context(), query, func(delta string) error {
					if err := enc.Encode(map[string]string{"delta": delta}); err != nil {
						return err
					}
					return controller.Flush()
				}, &usage)
				if err != nil {
					code := "failed"
					if err.Error() == "memory" {
						code = "memory"
					}
					enc.Encode(map[string]string{"error": code})
				} else {
					enc.Encode(struct {
						Answer string `json:"answer"`
						library.ToolUse
					}{answer, usage})
				}
				return
			}
			answer, err := wiki.Ask(r.Context(), query)
			if err != nil {
				if err.Error() == "memory" {
					http.Error(w, "memory", 503)
				} else {
					w.WriteHeader(422)
				}
				return
			}
			json.NewEncoder(w).Encode(answer)
		case "/api/packs":
			flash.api(l, w, r, ping, wiki)
		case "/api/streets":
			var id string
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&id) != nil {
				w.WriteHeader(400)
				return
			}
			f, state := l.StreetIndex(id)
			if state == "loading" {
				w.WriteHeader(202)
				return
			}
			if f == nil {
				w.WriteHeader(404)
				return
			}
			defer f.Close()
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Encoding", "gzip")
			io.Copy(w, f)
		case "/api/map-range":
			var req struct {
				ID             string
				Offset, Length int64
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil {
				w.WriteHeader(400)
				return
			}
			data, err := l.MapBytes(req.ID, req.Offset, req.Length)
			if err != nil {
				w.WriteHeader(404)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write(data)
		case "/api/journeys":
			var req struct{ Save *library.Journeys }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, library.JourneyLimit+128)).Decode(&req) != nil {
				w.WriteHeader(400)
				return
			}
			journeyMu.Lock()
			data, e := l.Journeys(req.Save)
			journeyMu.Unlock()
			if e != nil {
				w.WriteHeader(409)
				return
			}
			json.NewEncoder(w).Encode(data)
		case "/api/cad-edit":
			var req library.CADEditRequest
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req) != nil || !req.Inspect {
				w.WriteHeader(400)
				return
			}
			result, err := wiki.CADEdit(r.Context(), req)
			if err != nil {
				http.Error(w, "CAD edit unavailable", 422)
				return
			}
			json.NewEncoder(w).Encode(result)
		case "/api/mcp-plan":
			serveMCPPlan(w, r, wiki, &mcp, token)
		case "/api/mcp":
			var req library.MCPRequest
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 48<<10))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
				http.Error(w, "Invalid MCP request", 400)
				return
			}
			result, err := mcp.Handle(r.Context(), l, token, req)
			if err != nil {
				switch {
				case errors.Is(err, os.ErrPermission):
					http.Error(w, "MCP permission denied or expired", 403)
				case errors.Is(err, os.ErrInvalid):
					http.Error(w, "Invalid MCP settings or arguments", 400)
				default:
					http.Error(w, "MCP request failed", 502)
				}
				return
			}
			json.NewEncoder(w).Encode(result)
		case "/api/supply-tools":
			var req library.SupplyRequest
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
				http.Error(w, "Ongeldig verzoek", 400)
				return
			}
			supplyMu.Lock()
			defer supplyMu.Unlock()
			result, err := l.SupplyChat(token, req)
			if err != nil {
				if errors.Is(err, os.ErrPermission) {
					http.Error(w, "Geen toestemming of bevestiging verlopen", 403)
					return
				}
				http.Error(w, "Controleer de actuele voorraad en probeer opnieuw", 409)
				return
			}
			json.NewEncoder(w).Encode(result)
		case "/api/supply":
			var req struct {
				Action string
				Plan   library.SupplyPlan
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 70000)).Decode(&req) != nil {
				w.WriteHeader(400)
				return
			}
			supplyMu.Lock()
			defer supplyMu.Unlock()
			plan, err := l.Supply(req.Action, req.Plan)
			if err != nil {
				w.WriteHeader(409)
				return
			}
			json.NewEncoder(w).Encode(plan)
		case "/api/pack-apk":
			flash.apk(w, r, l.Status().Path)
		case "/api/radio":
			rows, f, err := wiki.Packages(r.Context(), "copy", r.PostForm.Get("id"))
			if err != nil || f == nil {
				w.WriteHeader(409)
				return
			}
			defer f.Close()
			url, err := radios.start(rows[0].ID, f, rows[0].Size)
			if err != nil {
				http.Error(w, "Radio client unavailable", 409)
				return
			}
			http.Redirect(w, r, url, http.StatusSeeOther)
		case "/api/local-check":
			var file struct {
				Name string
				Size int64
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&file) != nil {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(wiki.CheckImport(file.Name, file.Size))
		case "/api/local-upload":
			// Large local copies can take minutes on removable storage.
			rc := http.NewResponseController(w)
			deadline := time.Now().Add(2 * time.Hour)
			_ = rc.SetReadDeadline(deadline)
			_ = rc.SetWriteDeadline(deadline)
			name, e := url.PathUnescape(r.Header.Get("X-File"))
			if e != nil {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(wiki.Import(name, r.ContentLength, r.Body))
		case "/api/local-meta":
			var m library.LocalInfo
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&m) != nil || l.SaveLocal(m) != nil {
				w.WriteHeader(400)
				return
			}
			w.WriteHeader(204)
		case "/api/software-copy":
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Hour))
			if id := r.PostForm.Get("id"); strings.HasPrefix(id, "app:") {
				f, name, e := l.AppCopy(id)
				if e != nil {
					w.WriteHeader(404)
					return
				}
				defer f.Close()
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
				io.Copy(w, f)
				return
			}
			rows, f, err := wiki.Packages(r.Context(), "copy", r.PostForm.Get("id"))
			if err != nil || f == nil {
				msg := "Cannot save a copy. Check the drive and try again."
				if l.Preferences().Language == "nl" {
					msg = "Kopie opslaan mislukt. Controleer de schijf en probeer het opnieuw."
				}
				http.Error(w, msg, http.StatusConflict)
				return
			}
			defer f.Close()
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(rows[0].Path())))
			w.Header().Set("Content-Length", fmt.Sprint(rows[0].Size))
			io.Copy(w, f)
		case "/api/packages":
			var req struct {
				Action, ID string
				Confirm    bool
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil || (req.Action == "remove" && !req.Confirm) {
				w.WriteHeader(400)
				return
			}
			if req.Action != "open" && req.Action != "remove" && req.Action != "prefer" {
				w.WriteHeader(400)
				return
			}
			rows, f, e := wiki.Packages(r.Context(), req.Action, req.ID)
			if e != nil && len(rows) == 0 {
				w.WriteHeader(409)
				return
			}
			if f != nil {
				defer f.Close()
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				if rows[0].Kind == "pdf" {
					w.Header().Set("Content-Type", "application/pdf")
				}
				io.Copy(w, f)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"Rows": rows, "Warning": e != nil})
		case "/api/composition":
			if r.ContentLength != 0 {
				var c library.Composition
				if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&c) != nil || l.SaveComposition(c) != nil {
					w.WriteHeader(400)
					return
				}
				json.NewEncoder(w).Encode(true)
				return
			}
			c, e := l.Composition()
			if e != nil {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(c)
		case "/api/wiki/batch":
			var ids []string
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&ids) != nil {
				w.WriteHeader(400)
				return
			}
			if e := wiki.StartBatch(ids); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(true)
		case "/api/library":
			json.NewEncoder(w).Encode(wiki.Overview())
		case "/api/connection", "/api/connection/check":
			json.NewEncoder(w).Encode(wiki.Connection(r.URL.Path == "/api/connection/check"))
		case "/api/app-update/skip":
			var req struct{ Version string }
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			dec.DisallowUnknownFields()
			if dec.Decode(&req) != nil || dec.Decode(new(any)) != io.EOF {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if err := wiki.SkipAppUpdate(req.Version); err != nil {
				http.Error(w, "App update skip unavailable", http.StatusConflict)
				return
			}
			json.NewEncoder(w).Encode(true)
		case "/api/preferences":
			if r.ContentLength != 0 {
				var req library.Preferences
				if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&req) != nil || wiki.SaveSettings(req) != nil {
					w.WriteHeader(400)
					return
				}
			}
			prefs, configured := l.LanguageSettings()
			json.NewEncoder(w).Encode(struct {
				library.Preferences
				Regions  map[string]string
				FirstRun bool
			}{prefs, catalog.GeographicRegions(), !configured})
		case "/api/languages":
			available := map[string]bool{}
			for _, b := range wiki.LibraryState().Books {
				for _, v := range strings.Split(b.Language, ",") {
					available[strings.TrimSpace(v)] = true
				}
			}
			json.NewEncoder(w).Encode(available)
		case "/api/wiki/reader-prerequisite":
			if e := wiki.StartReaderPrerequisite(); e != nil {
				http.Error(w, e.Error(), http.StatusConflict)
				return
			}
			json.NewEncoder(w).Encode(wiki.LibraryState())
		case "/api/wiki/reader":
			if e := wiki.InstallReader(r.Context()); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(true)
		case "/api/wiki/activity":
			s := wiki.Snapshot()
			json.NewEncoder(w).Encode(map[string]any{"Audit": s.Audit, "External": s.External})
		case "/api/wiki/progress":
			json.NewEncoder(w).Encode(wiki.State().Job)
		case "/api/doc-search-batch":
			var ids []string
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&ids) != nil || len(ids) > 64 {
				w.WriteHeader(400)
				return
			}
			data := map[string]string{}
			for _, id := range ids {
				if r.Context().Err() != nil {
					return
				}
				if !strings.HasPrefix(id, "loose:") {
					continue
				}
				f, format, e := l.SearchFile(id)
				if e != nil {
					continue
				}
				if format == "TXT" {
					raw, err := io.ReadAll(io.LimitReader(f, 65537))
					if err == nil && len(raw) <= 65536 && utf8.Valid(raw) {
						data[id] = strings.TrimPrefix(string(raw), "\ufeff")
					}
				}
				f.Close()
			}
			json.NewEncoder(w).Encode(data)
		case "/api/search-file":
			f, format, e := l.SearchFile(r.Header.Get("X-Document"))
			if e != nil {
				w.WriteHeader(404)
				return
			}
			defer f.Close()
			if format == "PDF" {
				w.Header().Set("Content-Type", "application/pdf")
				io.Copy(w, f)
				return
			}
			parts, e := library.DocumentText(f, format)
			if e != nil {
				w.WriteHeader(422)
				return
			}
			json.NewEncoder(w).Encode(parts)
		case "/api/pdf-pages":
			var data []byte
			if r.ContentLength != 0 {
				var e error
				data, e = io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
				if e != nil {
					w.WriteHeader(413)
					return
				}
			}
			pages, e := l.PDFPages(r.Header.Get("X-Document"), data)
			if e != nil {
				if data == nil {
					w.WriteHeader(204)
				} else {
					w.WriteHeader(409)
				}
				return
			}
			if data != nil {
				w.WriteHeader(204)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write(pages)
		case "/api/wiki/search":
			var req struct {
				ID, Query string
				Start     int
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil || strings.TrimSpace(req.Query) == "" || req.Start < 0 || req.Start > 100000000 || len(req.Query) > 1024 {
				w.WriteHeader(400)
				return
			}
			hits, err := wiki.SearchPage(r.Context(), req.ID, strings.TrimSpace(req.Query), req.Start)
			if err != nil {
				w.WriteHeader(503)
				return
			}
			json.NewEncoder(w).Encode(hits)
		case "/api/wiki/activate-edition":
			var req struct{ ID string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil || wiki.RestoreEdition(r.Context(), req.ID) != nil {
				http.Error(w, "Versieherstel mislukt.", 409)
				return
			}
			json.NewEncoder(w).Encode(true)
		case "/api/wiki/state":
			json.NewEncoder(w).Encode(wiki.LibraryState())
		case "/api/wiki/setup-catalogue":
			if e := wiki.SetupCatalogue(r.Context()); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(wiki.LibraryState())
		case "/api/wiki/refresh":
			if e := wiki.Refresh(r.Context()); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(wiki.LibraryState())
		case "/api/wiki/stage", "/api/wiki/erase-first", "/api/wiki/transfer", "/api/wiki/discard-stage":
			var req struct{ ID, Path, ConfirmFile string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil {
				w.WriteHeader(400)
				return
			}
			if e := wiki.SpaceChoice(strings.TrimPrefix(r.URL.Path, "/api/wiki/"), req.ID, req.Path, req.ConfirmFile); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(true)
		case "/api/wiki/audit", "/api/wiki/restore", "/api/wiki/repair":
			var req struct{ ID string }
			if r.URL.Path != "/api/wiki/audit" && json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil {
				w.WriteHeader(400)
				return
			}
			if e := wiki.AuditAction(strings.TrimPrefix(r.URL.Path, "/api/wiki/"), req.ID); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(true)
		case "/api/wiki/policy":
			var p transfer.Policy
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&p) != nil || wiki.SetPolicy(p) != nil {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(true)
		case "/api/wiki/update-all":
			if e := wiki.UpdateAll(); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(true)
		case "/api/wiki/pause":
			wiki.Pause()
			json.NewEncoder(w).Encode(true)
		case "/api/wiki/cancel", "/api/wiki/up", "/api/wiki/down", "/api/wiki/delete", "/api/wiki/remove", "/api/wiki/download", "/api/wiki/open":
			var req struct{ ID, ConfirmFile string }
			if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req); e != nil {
				w.WriteHeader(400)
				return
			}
			actionName := strings.TrimPrefix(r.URL.Path, "/api/wiki/")
			if actionName == "cancel" || actionName == "up" || actionName == "down" {
				if e := wiki.ChangeQueue(actionName, req.ID, req.ConfirmFile); e != nil {
					http.Error(w, e.Error(), 400)
					return
				}
				snapshot := wiki.State()
				json.NewEncoder(w).Encode(map[string]any{"Queue": snapshot.Queue, "Failures": snapshot.Failures, "Job": snapshot.Job})
			} else if r.URL.Path == "/api/wiki/delete" {
				if e := wiki.DeleteInstalled(req.ID, req.ConfirmFile); e != nil {
					http.Error(w, e.Error(), 400)
					return
				}
				json.NewEncoder(w).Encode(true)
			} else if r.URL.Path == "/api/wiki/open" {
				addr, e := wiki.Open(req.ID)
				if e != nil {
					http.Error(w, e.Error(), 400)
					return
				}
				json.NewEncoder(w).Encode(map[string]string{"URL": addr})
			} else {
				action := wiki.Start
				if r.URL.Path == "/api/wiki/remove" {
					action = wiki.RemoveQueued
				}
				if e := action(req.ID); e != nil {
					http.Error(w, e.Error(), 400)
					return
				}
				json.NewEncoder(w).Encode(true)
			}
		case "/api/status":
			ping()
			json.NewEncoder(w).Encode(l.Status())
		case "/api/stop":
			w.WriteHeader(204)
			stop()
		default:
			w.WriteHeader(404)
		}
	})
}
