package reader

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// The installer is fetched directly from Microsoft after an explicit choice.
// A user-owned portable cache can prepare other computers without redistribution.
const PrerequisiteVersion = "14.52.37025.0"
const PrerequisiteURL = "https://download.visualstudio.microsoft.com/download/pr/c5d455ba-0384-409f-a5c4-c8faba4b0205/7ACA0477C32519E54D888102ECF02495C8C05F83D61858A73BF75958DDC29835/VC_redist.x64.exe"
const PrerequisiteSize int64 = 18863152
const PrerequisiteSHA256 = "7aca0477c32519e54d888102ecf02495c8c05f83d61858a73bf75958ddc29835"

var ErrPrerequisiteMissing = errors.New("Microsoft Visual C++ ontbreekt. Installeer dit via de knop bij de Kiwix-lezer.")
var ErrPrerequisiteDownload = errors.New("Microsoft Visual C++ kon niet veilig worden opgehaald.")
var ErrPrerequisiteSignature = errors.New("De Microsoft-handtekening kon niet worden gecontroleerd.")
var ErrPrerequisiteCancelled = errors.New("Installatie van Microsoft Visual C++ is geannuleerd.")
var ErrPrerequisiteBusy = errors.New("De Microsoft-installatie is al bezig.")
var ErrPrerequisiteContinuing = errors.New("De Microsoft-installatie loopt nog. Rond die af en probeer Kiwix opnieuw.")
var ErrPrerequisiteInstall = errors.New("Microsoft Visual C++ kon niet worden geïnstalleerd.")
var ErrPrerequisiteUnsupported = errors.New("Deze installatie is alleen beschikbaar voor Windows x64.")

type PrerequisiteStatus struct {
	Required, Ready, Running, RestartRequired, OfflineReady bool
	Error                                                   string
}

// CheckPrerequisite has no network or installation side effects.
func CheckPrerequisite() PrerequisiteStatus { return platformPrerequisite() }

func prerequisitePayload(src io.Reader, dst io.Writer, size int64, digest string) error {
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(dst, h), io.LimitReader(src, size+1))
	if e != nil || n != size || fmt.Sprintf("%x", h.Sum(nil)) != digest {
		return ErrPrerequisiteDownload
	}
	return nil
}
func verifyPrerequisiteFile(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return ErrPrerequisiteDownload
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() != PrerequisiteSize {
		return ErrPrerequisiteDownload
	}
	return prerequisitePayload(f, io.Discard, PrerequisiteSize, PrerequisiteSHA256)
}
func downloadPrerequisite(ctx context.Context, path string) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, PrerequisiteURL, nil)
	if e != nil {
		return ErrPrerequisiteDownload
	}
	req.Header.Set("Accept-Encoding", "identity")
	client := http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	res, e := client.Do(req)
	if e != nil {
		return ErrPrerequisiteDownload
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > 0 && res.ContentLength != PrerequisiteSize {
		return ErrPrerequisiteDownload
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return ErrPrerequisiteDownload
	}
	err := prerequisitePayload(res.Body, f, PrerequisiteSize, PrerequisiteSHA256)
	syncErr, closeErr := f.Sync(), f.Close()
	if err != nil || syncErr != nil || closeErr != nil {
		return ErrPrerequisiteDownload
	}
	return nil
}

// InstallPrerequisite displays Microsoft's normal EULA and elevation UI. A
// cancelled request never kills an installer after Windows has accepted it.
func InstallPrerequisite(ctx context.Context) (bool, error) {
	if !CheckPrerequisite().Required {
		return false, ErrPrerequisiteUnsupported
	}
	return installPrerequisite(ctx, downloadPrerequisite, runPrerequisiteInstaller)
}

// InstallPrerequisiteFrom installs a previously prepared Microsoft payload.
// It copies/hash-checks the supplied bytes before invoking the same native
// signature, EULA and elevation flow; no network downloader is used.
func InstallPrerequisiteFrom(ctx context.Context, source io.Reader) (bool, error) {
	if !CheckPrerequisite().Required {
		return false, ErrPrerequisiteUnsupported
	}
	return installPreparedPrerequisite(ctx, source, runCachedPrerequisiteInstaller)
}
func installPreparedPrerequisite(ctx context.Context, source io.Reader, run func(context.Context, string, func()) (bool, error)) (bool, error) {
	return installPrerequisite(ctx, func(ctx context.Context, path string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return ErrPrerequisiteDownload
		}
		err = prerequisitePayload(source, f, PrerequisiteSize, PrerequisiteSHA256)
		return errors.Join(err, f.Sync(), f.Close())
	}, run)
}
func installPrerequisite(ctx context.Context, download func(context.Context, string) error, run func(context.Context, string, func()) (bool, error)) (bool, error) {
	dir, e := os.MkdirTemp("", "carryon-vcredist-")
	if e != nil {
		return false, ErrPrerequisiteDownload
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "VC_redist.x64.exe")
	if e = download(ctx, path); e != nil {
		cleanup()
		if ctx.Err() != nil {
			return false, ErrPrerequisiteCancelled
		}
		return false, e
	}
	if ctx.Err() != nil {
		cleanup()
		return false, ErrPrerequisiteCancelled
	}
	restart, e := run(ctx, path, cleanup)
	if ctx.Err() != nil && !errors.Is(e, ErrPrerequisiteContinuing) {
		e = ErrPrerequisiteCancelled
	}
	// The native runner transfers cleanup to its process waiter if detached.
	if !errors.Is(e, ErrPrerequisiteContinuing) {
		cleanup()
	}
	return restart, e
}
