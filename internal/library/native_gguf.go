package library

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

type ggufBearer string

func (k ggufBearer) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+string(k))
	return semanticClient.Transport.RoundTrip(r)
}

// Reuse the verified model descriptor and llama-server unpacked by askStream.
// This transient process is always reaped before llama-completion may take over.
func ggufProposal(ctx context.Context, dir string, file *os.File, modelPath, model, question string) (name string, args json.RawMessage, err error) {
	return ggufProposalFor(ctx, dir, file, modelPath, model, question, calculatorGroup)
}
func ggufProposalFor(ctx context.Context, dir string, file *os.File, modelPath, model, question string, group proposalGroup) (name string, args json.RawMessage, err error) {
	if file == nil || model == "" {
		return "", nil, fs.ErrInvalid
	}
	defer func() {
		if _, e := file.Seek(0, io.SeekStart); e != nil {
			name, args, err = "", nil, e
		}
	}()
	key := rand.Text()
	auth := filepath.Join(dir, "tool-auth")
	if e := os.WriteFile(auth, []byte(key+"\n"), 0600); e != nil {
		return "", nil, e
	}
	defer os.Remove(auth)
	exe := filepath.Join(dir, "llama-server")
	switch runtime.GOOS {
	case "windows":
		exe += ".exe"
	case "darwin":
		modelPath = "/dev/fd/3"
	default:
		modelPath = "/proc/self/fd/3"
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return "", nil, e
	}
	host, port, e := net.SplitHostPort(l.Addr().String())
	endpoint := "http://" + l.Addr().String()
	l.Close()
	if e != nil {
		return "", nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--offline", "--no-webui", "--no-warmup", "--api-key-file", auth, "--host", host, "--port", port, "--jinja", "--alias", model, "-m", modelPath, "-c", "4096", "-np", "1", "-t", "2")
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "LD_LIBRARY_PATH=" + dir, "PATH=/usr/bin:/bin", "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + dir, "TMP=" + dir}
	if runtime.GOOS != "windows" {
		cmd.ExtraFiles = []*os.File{file}
	}
	if e = cmd.Start(); e != nil {
		return "", nil, e
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() { cancel(); <-done }()
	client := &http.Client{Transport: ggufBearer(key), CheckRedirect: semanticClient.CheckRedirect}
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", nil, ctx.Err()
		case <-done:
			return "", nil, fs.ErrInvalid
		case <-ticker.C:
			probe, stop := context.WithTimeout(ctx, time.Second)
			req, _ := http.NewRequestWithContext(probe, http.MethodGet, endpoint+"/health", nil)
			res, e := client.Do(req)
			if e == nil {
				res.Body.Close()
			}
			stop()
			if e != nil || res.StatusCode != http.StatusOK {
				continue
			}
			select {
			case <-done:
				return "", nil, fs.ErrInvalid
			default:
			}
			return nativeProposalFor(ctx, endpoint, client, model, question, false, group)
		}
	}
}
