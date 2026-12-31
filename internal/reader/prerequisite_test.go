package reader

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPrerequisitePayload(t *testing.T) {
	good := []byte("official fixture bytes")
	digest := fmt.Sprintf("%x", sha256.Sum256(good))
	for _, tc := range []struct {
		name string
		body []byte
		size int64
		hash string
		ok   bool
	}{
		{"verified", good, int64(len(good)), digest, true}, {"truncated", good[:3], int64(len(good)), digest, false}, {"excess", append(append([]byte{}, good...), 0), int64(len(good)), digest, false}, {"changed", bytes.Repeat([]byte("x"), len(good)), int64(len(good)), digest, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			e := prerequisitePayload(bytes.NewReader(tc.body), &out, tc.size, tc.hash)
			if (e == nil) != tc.ok {
				t.Fatal(e)
			}
		})
	}
}
func TestPrerequisiteExplicitDownloadRunAndCleanup(t *testing.T) {
	var file string
	calls := 0
	download := func(_ context.Context, path string) error {
		file = path
		return os.WriteFile(path, []byte("synthetic installer"), 0600)
	}
	run := func(_ context.Context, path string, _ func()) (bool, error) {
		calls++
		if path != file {
			t.Fatal("wrong file")
		}
		return true, nil
	}
	restart, e := installPrerequisite(context.Background(), download, run)
	if e != nil || !restart || calls != 1 {
		t.Fatal(restart, e, calls)
	}
	if _, e = os.Stat(filepath.Dir(file)); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("temporary installer retained")
	}
}
func TestPrerequisiteDownloadFailureNeverRuns(t *testing.T) {
	var dir string
	_, e := installPrerequisite(context.Background(), func(_ context.Context, path string) error { dir = filepath.Dir(path); return ErrPrerequisiteDownload }, func(context.Context, string, func()) (bool, error) {
		t.Fatal("executed failed download")
		return false, nil
	})
	if !errors.Is(e, ErrPrerequisiteDownload) {
		t.Fatal(e)
	}
	if _, e = os.Stat(dir); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("failed download retained")
	}
}
func TestPrerequisiteCancelledBeforeExecution(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_, e := installPrerequisite(ctx, func(_ context.Context, path string) error {
		cancel()
		return os.WriteFile(path, []byte("fixture"), 0600)
	}, func(context.Context, string, func()) (bool, error) {
		t.Fatal("execution after cancellation")
		return false, nil
	})
	if !errors.Is(e, ErrPrerequisiteCancelled) {
		t.Fatal(e)
	}
}

func TestPreparedPrerequisiteRejectsUnpinnedPayloadBeforeRunner(t *testing.T) {
	ran := false
	_, err := installPreparedPrerequisite(context.Background(), bytes.NewBufferString("not the official Microsoft installer"), func(context.Context, string, func()) (bool, error) { ran = true; return false, nil })
	if !errors.Is(err, ErrPrerequisiteDownload) || ran {
		t.Fatal("unpinned offline payload reached native runner", err)
	}
}
func TestPreparedPrerequisiteActualOfficialBytesCopiedBeforeRunner(t *testing.T) {
	path := os.Getenv("COD_VCREDIST_FIXTURE")
	if path == "" {
		t.Skip("official installer fixture not supplied")
	}
	source, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	ran := false
	var temporary string
	_, err = installPreparedPrerequisite(context.Background(), source, func(ctx context.Context, p string, _ func()) (bool, error) {
		ran = true
		temporary = p
		if p == path {
			t.Fatal("installer source executed in place")
		}
		return false, verifyPrerequisiteFile(p)
	})
	if err != nil || !ran {
		t.Fatal("verified offline bytes not passed to native runner", err)
	}
	if _, err = os.Stat(temporary); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("copied installer not cleaned after runner")
	}
}
