package library

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMediaMirrors(t *testing.T) {
	for _, pair := range [][2]string{{"cdimage.debian.org", "gemmei.ftp.acc.umu.se/debian-cd/x"}, {"downloads.sourceforge.net", "one.dl.sourceforge.net/project/gparted/x"}} {
		from, _ := http.NewRequest("GET", "https://"+pair[0], nil)
		for _, dest := range []string{"https://" + pair[1], "http://" + pair[1], "https://evil.com/" + pair[1], "https://user@" + pair[1], "https://" + strings.Replace(pair[1], "/", ".evil.test/", 1)} {
			r, _ := http.NewRequest("GET", dest, nil)
			if ((Package{Kind: "software"}).checkRedirect(r, []*http.Request{from}) == nil) != (dest == "https://"+pair[1]) {
				t.Error(dest)
			}
		}
	}
}
func TestLiveMedia(t *testing.T) {
	if os.Getenv("COD_LIVE_MEDIA") != "1" {
		t.Skip("opt in")
	}
	l := open(t, fixture(t))
	defer l.Close()
	items, err := initialPackages()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, p := range items {
		if p.Purpose != "os" && p.Purpose != "recovery" && p.ID != "memtest-usb-windows" {
			continue
		}
		n++
		t.Run(p.ID, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			if p.Size < 1000000 {
				if e := l.installPackage(ctx, p); e != nil {
					t.Fatal(e)
				}
				return
			}
			req, _ := http.NewRequestWithContext(ctx, "GET", p.URL, nil)
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", p.Size-32))
			c := http.Client{CheckRedirect: p.checkRedirect}
			resp, e := c.Do(req)
			if e != nil {
				t.Fatal(e)
			}
			defer resp.Body.Close()
			if resp.StatusCode != 206 || resp.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", p.Size-32, p.Size-1, p.Size) {
				t.Error(resp.Status, resp.Header.Get("Content-Range"))
			}
		})
	}
	if n < 8 {
		t.Fatal(n)
	}
}
