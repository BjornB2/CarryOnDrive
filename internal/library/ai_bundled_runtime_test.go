package library

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"testing"

	"carryondrive/internal/transfer"
)

func TestBundledRuntimeInstallsWithoutNetworkAndReusesVerifiedFiles(t *testing.T) {
	l, p, d, data, _ := setupRuntimeFixture(t)
	setupTransport(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("embedded runtime used network")
		return nil, fs.ErrPermission
	})
	if err := l.installBundledRuntime(t.Context(), p, d, data); err != nil {
		t.Fatal(err)
	}
	if err := l.aiSetupStatus(p); err != nil {
		t.Fatal(err)
	}
	target := p.runtimeDirectory() + "/runtime-manifest.json"
	before, err := l.root.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.installBundledRuntime(t.Context(), p, d, []byte("unused: installed valid tree")); err != nil {
		t.Fatal(err)
	}
	after, err := l.root.Lstat(target)
	if err != nil || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("verified runtime replaced", err)
	}
}

func TestBundledRuntimeRejectsCorruptInputAndCancellation(t *testing.T) {
	l, p, d, data, _ := setupRuntimeFixture(t)
	changed := append([]byte(nil), data...)
	changed[len(changed)/2] ^= 1
	if err := l.installBundledRuntime(t.Context(), p, d, changed); !errors.Is(err, transfer.BadDigest) {
		t.Fatal(err)
	}
	if _, err := l.root.Lstat(p.runtimeDirectory()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("corruption activated", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := l.installBundledRuntime(ctx, p, d, data); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := l.root.Lstat(p.runtimeDirectory()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("cancelled activated", err)
	}
}
