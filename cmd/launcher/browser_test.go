package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestChromiumAppArguments(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "with spaces")
	url := "http://127.0.0.1:38765/#one-time"
	args := appArgs(profile, url, true)
	for _, want := range []string{"--app=" + url, "--user-data-dir=" + profile, "--no-default-browser-check", "--disable-background-networking", "--disable-sync"} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing %s", want)
		}
	}
	for _, a := range args {
		if strings.Contains(a, "no-sandbox") || strings.Contains(a, "disable-web-security") || strings.Contains(a, "remote-debugging") {
			t.Fatal(a)
		}
	}
}

func TestChromiumAppLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX fixture")
	}
	for _, tc := range []struct {
		name, action string
		login        bool
	}{
		{"shutdown", "exec /bin/sleep 8", true},
		{"window-close", "exit 0", true},
		{"process-failed", "exit 1", false},
		{"no-session", "exec /bin/sleep 8", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			exe := filepath.Join(dir, "browser")
			code := "#!/bin/sh\nprofile=${1#--user-data-dir=}\ntest -f \"$profile/Default/Preferences\" || exit 3\necho \"$profile\" > profile\n" + tc.action + "\n"
			if err := os.WriteFile(exe, []byte(code), 0700); err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			stop := sync.OnceFunc(func() { close(done) })
			defer stop()
			ready := make(chan struct{})
			if tc.login {
				close(ready)
			}
			cleanup, ok := startApp(exe, "http://127.0.0.1:12345/#secret", ready, done, stop, 600*time.Millisecond, true)
			if ok {
				defer cleanup()
			}
			if ok != tc.login {
				t.Fatalf("launched = %v", ok)
			}
			var profile string
			for i := 0; i < 100; i++ {
				data, _ := os.ReadFile(filepath.Join(dir, "profile"))
				profile = strings.TrimSpace(string(data))
				if profile != "" {
					break
				}
				time.Sleep(time.Millisecond * 10)
			}
			if filepath.Dir(profile) != dir || !strings.HasPrefix(filepath.Base(profile), "carryondrive-browser-") {
				t.Fatal("unexpected profile", profile)
			}
			if tc.name == "window-close" {
				select {
				case <-done:
				case <-time.After(time.Second):
					t.Fatal("browser exit ignored")
				}
			}
			if ok {
				stop()
				cleanup()
			}
			if _, err := os.Stat(profile); !os.IsNotExist(err) {
				t.Fatal("temporary profile retained")
			}
		})
	}
}

func TestChromiumSystemFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX fixture")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	called := filepath.Join(dir, "called")
	t.Setenv("BROWSER_TEST_OUT", called)
	if err := os.WriteFile(filepath.Join(dir, opener), []byte("#!/bin/sh\nprintf '%s' \"$1\" > \"$BROWSER_TEST_OUT\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, exe := range []string{"", filepath.Join(dir, "missing")} {
		url := "http://127.0.0.1:12345/#example"
		cleanup, err := launchBrowser(exe, url, nil, nil, func() { t.Error("owned system browser") }, true)
		if err != nil {
			t.Fatal(err)
		}
		cleanup()
		data, err := os.ReadFile(called)
		if err != nil || string(data) != url {
			t.Fatalf("system fallback failed %s %v", data, err)
		}
		if err := os.Remove(called); err != nil {
			t.Fatal(err)
		}
	}
}
