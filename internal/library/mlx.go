package library

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const mlxEngine = "ai-mlx-arm64"
const mlxModel = "ai-qwen-35-2b-mlx"

//go:embed mlx.json
var mlxPlan []byte
var mlxParts = func() []cliFile {
	var v []cliFile
	if json.Unmarshal(mlxPlan, &v) != nil {
		panic("invalid MLX manifest")
	}
	return v
}()

//go:embed mlx-models.json
var mlxManifest []byte
var mlxBundles = func() map[string][]cliFile {
	var plans map[string][]cliFile
	if json.Unmarshal(mlxManifest, &plans) != nil {
		panic("invalid MLX model manifest")
	}
	return plans
}()

func isMLX(id string) bool { return id == mlxModel || mlxBundles[id] != nil }

// Each component is pinned independently. Resume only at verified boundaries.
func downloadMLX(parts []cliFile, ctx context.Context, c *http.Client, f *os.File, progress func(int64)) error {
	var off int64
	for _, a := range parts {
		h := sha256.New()
		n, e := io.Copy(h, io.NewSectionReader(f, off, a.Size))
		if e != nil {
			return e
		}
		if n != a.Size || fmt.Sprintf("%x", h.Sum(nil)) != a.Digest {
			req, e := http.NewRequestWithContext(ctx, "GET", a.URL, nil)
			if e != nil {
				return e
			}
			r, e := c.Do(req)
			if e != nil {
				return e
			}
			if r.StatusCode != 200 {
				r.Body.Close()
				return fmt.Errorf("MLX HTTP %d", r.StatusCode)
			}
			h.Reset()
			dst := io.MultiWriter(io.NewOffsetWriter(f, off), h)
			n = 0
			for n < a.Size {
				count, err := io.CopyN(dst, r.Body, min(a.Size-n, 4<<20))
				n += count
				if progress != nil {
					progress(off + n)
				}
				if err != nil {
					e = err
					break
				}
			}
			r.Body.Close()
			if e != nil {
				return e
			}
			if n != a.Size || fmt.Sprintf("%x", h.Sum(nil)) != a.Digest {
				return fs.ErrInvalid
			}
		}
		off += a.Size
		if progress != nil {
			progress(off)
		}
	}
	return f.Truncate(off)
}
func unpackMLX(ctx context.Context, f *os.File, dir string, bundled bool) error {

	var off int64
	for i, a := range mlxParts {
		if e := ctx.Err(); e != nil {
			return e
		}
		r := io.NewSectionReader(f, off, a.Size)
		off += a.Size
		if i == 0 {
			cmd := exec.CommandContext(ctx, "/usr/bin/tar", "-xzf", "-", "-C", dir)
			cmd.Stdin = r
			if e := cmd.Run(); e != nil {
				return e
			}
		} else if strings.HasSuffix(a.URL, ".whl") {
			z, e := zip.NewReader(r, a.Size)
			if e != nil {
				return e
			}
			for _, w := range z.File {
				if w.FileInfo().IsDir() {
					continue
				}
				if !filepath.IsLocal(w.Name) || w.UncompressedSize64 > 256<<20 {
					return fs.ErrInvalid
				}
				dst := filepath.Join(dir, "deps", w.Name)
				if e = os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
					return e
				}
				src, e := w.Open()
				if e != nil {
					return e
				}
				b, e := io.ReadAll(src)
				src.Close()
				if e != nil {
					return e
				}
				if e = os.WriteFile(dst, b, 0600); e != nil {
					return e
				}
			}
		} else if !bundled {
			b, e := io.ReadAll(r)
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(dir, path.Base(a.URL)), b, 0600); e != nil {
				return e
			}
		}
	}
	if bundled {
		return nil
	}
	return os.Symlink("/dev/fd/3", filepath.Join(dir, "model.safetensors"))
}

const mlxScript = `
import sys,os,json,contextlib,base64,io
sys.path.insert(0,os.path.abspath("deps"))
from PIL import Image
import mlx.core as mx
# Bound unused allocator buffers in this private worker, not model weights.
mx.set_cache_limit(64*1024*1024)
from mlx_vlm import load,stream_generate
with contextlib.redirect_stdout(sys.stderr):
    m,p=load(os.getcwd())
for line in sys.stdin:
    def send(obj):
        print(json.dumps(obj),file=sys.__stdout__,flush=True)
    send({"Tokens":0})
    with contextlib.redirect_stdout(sys.stderr):
        req=json.loads(line)
        prompt=req["prompt"]
        images=None
        if req.get("image"):
            image=Image.open(io.BytesIO(base64.b64decode(req["image"])),formats=["JPEG"]).convert("RGB")
            images=[image]
            prompt=prompt.replace("<|im_start|>user"+chr(10),"<|im_start|>user"+chr(10)+"<|vision_start|><|image_pad|><|vision_end|>",1)
        parts=[]
        # The pinned MLX-VLM API supports chunked text prefill. Keep image
        # generation on its existing defaults; bound text activation peaks.
        options={"prefill_step_size":128} if images is None else {}
        for piece in stream_generate(m,p,prompt=prompt,image=images,max_tokens=req["limit"],temperature=0,**options):
            parts.append(piece.text)
            send({"Tokens":len(parts),"Delta":piece.text})
            if sys.stdin.readline().strip() != "next":
                break
    send({"Answer":"".join(parts)})
    del req,images,line
    image=None
`

// Stream only the pinned paths from the manifest into the private inference directory.
func extractModel(ctx context.Context, f *os.File, dir string, parts []cliFile, model Package, checked func(int64)) error {
	st, e := f.Stat()
	if e != nil {
		return e
	}
	if st.Size() != model.Size {
		return fs.ErrInvalid
	}
	h := sha256.New()
	var total int64
	for _, part := range parts {
		name := path.Base(part.URL)
		if !filepath.IsLocal(name) || part.Size <= 0 {
			return fs.ErrInvalid
		}
		dst, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		out := io.MultiWriter(dst, h)
		for left := part.Size; left > 0; {
			if e = ctx.Err(); e != nil {
				break
			}
			var n int64
			n, e = io.CopyN(out, f, min(left, 4<<20))
			if e != nil {
				break
			}
			total += n
			checked(total)
			left -= n
		}
		closeErr := dst.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if total != model.Size || fmt.Sprintf("%x", h.Sum(nil)) != model.Digest {
		return fs.ErrInvalid
	}
	return nil
}

// Ask serializes turns. Only the model and tokenizer survive a request.
type mlxSession struct {
	name, dir string
	cmd       *exec.Cmd
	input     io.WriteCloser
	output    *json.Decoder
}

func (c *AIControl) releaseLocked() {
	if m := c.ollama; m != nil {
		c.ollama = nil
		m.close()
	}

	if m := c.resident; m != nil {
		c.resident = nil
		m.input.Close()
		m.cmd.Process.Kill()
		m.cmd.Wait()
		os.RemoveAll(m.dir)
	}
}
func (m *mlxSession) answer(ctx context.Context, input, image string, limit int, report func(AIProgress), emit func(string) error) (string, error) {
	// Each generated piece has one acknowledgement. On cancellation drain the
	// final Answer before reusing this pipe, even if the HTTP writer is gone.
	// A user cancellation must not kill the resident model while an MLX
	// kernel is still finishing. Drain its next piece and acknowledge stop.
	// The original hard deadline remains a backstop, even after user Stop.
	if deadline, ok := ctx.Deadline(); ok {
		stopped := make(chan struct{})
		timer := time.AfterFunc(time.Until(deadline), func() {
			defer close(stopped)
			m.cmd.Process.Kill()
		})
		defer func() {
			if !timer.Stop() {
				<-stopped // no stale deadline callback may kill the next turn
			}
		}()
	}
	var interrupted error
	if err := json.NewEncoder(m.input).Encode(map[string]any{"prompt": input, "image": image, "limit": limit}); err != nil {
		return "", err
	}
	for {
		var msg struct {
			Tokens int
			Delta  string
			Answer *string
		}
		if err := m.output.Decode(&msg); err != nil {
			return "", err
		}
		if msg.Answer == nil {
			report(AIProgress{Stage: "generate", Tokens: msg.Tokens})
			if msg.Tokens > 0 {
				if ctx.Err() != nil {
					interrupted = ctx.Err()
				} else if msg.Delta != "" && emit != nil {
					interrupted = emit(msg.Delta)
				}
				ack := "next\n"
				if interrupted != nil {
					ack = "stop\n"
				}
				if _, err := io.WriteString(m.input, ack); err != nil {
					return "", err
				}
			}
			continue
		}
		if interrupted != nil || ctx.Err() != nil {
			return "", context.Canceled
		}
		a := strings.TrimSpace(*msg.Answer)
		if a == "" {
			return "", fs.ErrInvalid
		}
		return a, nil
	}
}
