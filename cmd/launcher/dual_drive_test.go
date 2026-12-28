package main

import (
	"carryondrive/internal/library"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestDriveRadioRollback(t *testing.T) {
	dir := os.Getenv("COD_DUAL_TEST")
	if dir == "" {
		t.Skip()
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	for i, versions := range [2][3]string{{"2.8.5", "2.8.4", "2.8.5"}, {"1.52.0", "1.51.0", "1.52.0"}} {
		for j, v := range versions {
			func() {
				l, e := library.Open(dir)
				check(e)
				defer l.Close()
				p := radioVersions(l)
				defer p.stop(i)
				if p.states[i].AndroidVersion != v || p.other[i].dir == "" {
					t.Fatal("unexpected active or absent alternative", i, v, p.states[i].AndroidVersion)
				}
				verify := func() {
					for _, url := range []string{p.states[i].ClientURL, p.states[i].URL} {
						c := http.Client{Timeout: 10 * time.Second}
						resp, e := c.Get(url)
						check(e)
						n, e := io.Copy(io.Discard, resp.Body)
						resp.Body.Close()
						check(e)
						if resp.StatusCode != 200 || n == 0 {
							t.Fatal(url, n, resp.Status)
						}
					}
				}
				check(p.prepare(i, dir, false, func() {}))
				verify()
				t.Log("reopened client and flasher", i, v, p.states[i].Revision)
				if j < 2 {
					p.states[i].Action = "switch"
					check(p.switchGeneration(i, p.other[i], func() {}))
					verify()
					if p.states[i].AndroidVersion != versions[j+1] {
						t.Fatal("wrong version")
					}
				}
			}()
		}
	}
}
