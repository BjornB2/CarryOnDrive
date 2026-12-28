package library

import (
	"carryondrive/internal/transfer"
	"carryondrive/internal/wiki"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestSpaceDecisions(t *testing.T) {
	const gb = 1_000_000_000
	if p := transfer.Plan(125*gb, 0, 60*gb, 0); p.Shortage != 65*gb {
		t.Fatal(p)
	}
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	old, next := seedOld(t, l)
	w := NewKiwix(l)
	defer w.Close()
	w.state.Books = []wiki.Book{next}
	if w.SpaceChoice("erase-first", next.ID, "", "") == nil {
		t.Fatal("unconfirmed deletion")
	}
	x := External{Old: old, New: next}
	x.New.Size = l.Status().Free + gb
	if w.ensureSpace(&x, old.File) == nil {
		t.Fatal("too small")
	}
	if _, err := l.root.Lstat(bookPath(old)); err != nil {
		t.Fatal(err)
	}
}
func TestRealTransfer(t *testing.T) {
	volume := os.Getenv("COD_STAGE_TEST")
	if volume == "" {
		t.Skip("requires second volume")
	}
	dir := fixture(t)
	l := open(t, dir)
	defer l.Close()
	base := os.Getenv("COD_STAGE_SOURCE")
	data, err := os.ReadFile(filepath.Join(base, "Apps/kiwix-serve"))
	if err != nil {
		t.Fatal(err)
	}
	if err = l.save("Apps/kiwix-serve", data); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(filepath.Join(dir, "Apps/kiwix-serve"), 0700); err != nil {
		t.Fatal(err)
	}
	old, next := seedOld(t, l)
	files, _ := filepath.Glob(filepath.Join(base, "Library/wikivoyage/*.zim"))
	if len(files) == 0 {
		t.Fatal("missing test archive")
	}
	data, err = os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	next.Size = int64(len(data))
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	folder, err := os.MkdirTemp(volume, "cod-transfer-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(folder)
	f, err := transfer.OpenStage(dir, folder, l.state.ID, digest, next.Size, true)
	if err != nil {
		t.Fatal(err)
	}
	bind, err := transfer.StageBinding(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Write(data); err != nil {
		t.Fatal(err)
	}
	f.Sync()
	if err = bind(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	x := External{Old: old, New: next, Path: folder, Digest: digest, Ready: true}
	raw, _ := json.Marshal(x)
	if err = l.save(externalFile, raw); err != nil {
		t.Fatal(err)
	}
	w := NewKiwix(l)
	defer w.Close()
	// A truncated destination must not replace the live edition or consume the verified stage.
	if err = l.save(bookPath(next), data[:1024]); err != nil {
		t.Fatal(err)
	}
	if err = w.SpaceChoice("transfer", next.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	w.wg.Wait()
	if w.external == nil || w.external.Error == "" || len(w.State().Installed) != 1 {
		t.Fatal("accepted incomplete copy")
	}
	if _, err = l.root.Lstat(bookPath(old)); err != nil {
		t.Fatal(err)
	}
	if err = l.root.Remove(bookPath(next)); err != nil {
		t.Fatal(err)
	}
	if err = w.SpaceChoice("transfer", next.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	w.wg.Wait()
	if w.external != nil {
		t.Fatal(w.external.Error)
	}
	if len(w.State().Installed) != 2 {
		t.Fatal(w.State().Installed)
	}
	if _, err = l.root.Lstat(bookPath(old)); err != nil {
		t.Fatal(err)
	}
}
