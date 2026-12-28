// Package transfer downloads resumable files and checks their SHA-256 digests.
package transfer

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
)

var BadDigest = errors.New("SHA-256 komt niet overeen. Geen bestand geactiveerd")

// Check reads the entire file from its beginning. digest is lowercase hex.
func Check(f *os.File, expected int64, digest string, report func(int64)) error {
	return CheckContext(context.Background(), f, expected, digest, report)
}
func CheckContext(ctx context.Context, f *os.File, expected int64, digest string, report func(int64)) error {
	if _, e := f.Seek(0, 0); e != nil {
		return e
	}
	hash := sha256.New()
	var size int64
	for {
		if e := ctx.Err(); e != nil {
			return e
		}
		n, e := io.CopyN(hash, f, 4<<20)
		size += n
		if report != nil {
			report(size)
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	if size != expected || fmt.Sprintf("%x", hash.Sum(nil)) != digest {
		return BadDigest
	}
	return nil
}

// Download appends missing data from the supplied mirrors. The caller must
// verify the completed file with Check before making it available.
func Download(ctx context.Context, client *http.Client, f *os.File, sources []string, size int64, progress func(int64)) error {
	if progress == nil {
		progress = func(int64) {}
	}
	var failure error
	for _, url := range sources {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		offset, e := f.Seek(0, io.SeekEnd)
		if e != nil {
			return e
		}
		if offset > size {
			return BadDigest
		}
		progress(offset)
		if offset == size {
			return nil
		}
		req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
		if e != nil {
			return e
		}
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		res, e := client.Do(req)
		if e != nil {
			failure = e
			continue
		}
		if !(offset == 0 && res.StatusCode == 200 || res.StatusCode == 206 && res.Header.Get("Content-Range") == fmt.Sprintf("bytes %d-%d/%d", offset, size-1, size)) || res.ContentLength >= 0 && res.ContentLength != size-offset {
			res.Body.Close()
			failure = fmt.Errorf("onjuist bereik van %s", req.URL.Host)
			continue
		}
		buf := make([]byte, 256<<10)
		for offset < size {
			n, rerr := res.Body.Read(buf)
			if n > 0 {
				if int64(n) > size-offset {
					res.Body.Close()
					return BadDigest
				}
				if _, e = f.Write(buf[:n]); e != nil {
					res.Body.Close()
					return e
				}
				offset += int64(n)
				progress(offset)
			}
			if rerr != nil {
				failure = rerr
				break
			}
		}
		res.Body.Close()
		if e = f.Sync(); e != nil {
			return e
		}
		if offset == size {
			return nil
		}
	}
	if failure != nil {
		return failure
	}
	return errors.New("geen geschikte spiegelserver")
}
