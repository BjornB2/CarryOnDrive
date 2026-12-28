package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// Use a new profile for every launch so the browser cannot pass the URL to
// an already running instance or use its cookies, settings and extensions.
func appArgs(profile, url string, offline bool) []string {
	args := []string{
		"--user-data-dir=" + profile,
		"--no-first-run", "--no-default-browser-check",
		"--disable-background-mode", "--disable-background-networking",
		"--disable-component-update", "--disable-sync", "--disable-extensions",
		"--disable-default-apps", "--disable-breakpad", "--disable-crash-reporter",
		"--disable-search-engine-choice-screen", "--metrics-recording-only",
		"--disable-features=MediaRouter,OptimizationHints,Translate",
		"--use-mock-keychain",
		"--app=" + url,
	}
	if offline {
		// Allow local web apps and readers. Block external HTTP(S) and name resolution
		// in this isolated browser session without changing system proxy settings.
		args = append(args, "--proxy-server=http://127.0.0.1:1", "--proxy-bypass-list=127.0.0.1;localhost;[::1]", "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1, EXCLUDE localhost", "--disable-quic", "--force-webrtc-ip-handling-policy=disable_non_proxied_udp")
	}
	return args
}

func launchBrowser(exe, url string, ready, done <-chan struct{}, stop func(), offline bool) (func(), error) {
	if exe != "" {
		if cleanup, ok := startApp(exe, url, ready, done, stop, 30*time.Second, offline); ok {
			return cleanup, nil
		}
	}
	cmd := exec.Command("xdg-open", url)
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	}
	if cmd.Run() != nil {
		return nil, errors.New("Browser niet beschikbaar. Open START-HERE.html")
	}
	// Never terminate or change the user's default browser.
	return func() {}, nil
}

// Opening a process alone does not establish that the browser works on
// this host. Wait until the UI redeems its single-use local session key.
func startApp(exe, url string, ready, done <-chan struct{}, stop func(), timeout time.Duration, offline bool) (func(), bool) {
	if !filepath.IsAbs(exe) {
		return nil, false
	}
	profile, err := os.MkdirTemp("", "carryondrive-browser-")
	if err != nil {
		return nil, false
	}
	cleanup := func() { removeBrowserTemp(profile) }
	// Do not invite the user to save passwords in a disposable profile.
	prefs := filepath.Join(profile, "Default")
	if os.Mkdir(prefs, 0700) != nil || os.WriteFile(filepath.Join(prefs, "Preferences"), []byte(`{"credentials_enable_service":false,"profile":{"password_manager_enabled":false},"browser":{"check_default_browser":false}}`), 0600) != nil {
		cleanup()
		return nil, false
	}
	cmd := exec.Command(exe, appArgs(profile, url, offline)...)
	cmd.Dir = filepath.Dir(exe)
	if cmd.Start() != nil {
		cleanup()
		return nil, false
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	closeApp := sync.OnceFunc(func() {
		select {
		case <-exited:
		default:
			if runtime.GOOS == "windows" {
				_ = cmd.Process.Kill()
			} else {
				_ = cmd.Process.Signal(syscall.SIGTERM)
			}
			select {
			case <-exited:
			case <-time.After(4 * time.Second):
				_ = cmd.Process.Kill()
				<-exited
			}
		}
		cleanup()
	})
	select {
	case <-ready:
		go func() {
			select {
			case <-exited:
				stop()
			case <-done:
			}
		}()
		return closeApp, true
	case <-done:
		closeApp()
		return func() {}, true
	case <-exited:
	case <-time.After(timeout):
	}
	// A user may close immediately after signing in. Never send an
	// already-consumed key on to a second browser.
	closeApp()
	select {
	case <-ready:
		stop()
		return func() {}, true
	default:
	}
	return nil, false
}

func removeBrowserTemp(dir string) {
	// Windows may keep a handle open briefly while browser helpers leave.
	for i := 0; i < 20; i++ {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
