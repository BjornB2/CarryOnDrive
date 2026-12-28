package main

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// sqliteFileURL receives an absolute native pathname. SQLite's URI parser
// requires Windows drive paths as /X:/..., with forward-slash separators.
func sqliteFileURL(path, goos string) url.URL {
	if goos == "windows" {
		path = strings.ReplaceAll(path, `\`, "/")
		if len(path) >= 3 && path[1] == ':' && path[2] == '/' &&
			(path[0] >= 'A' && path[0] <= 'Z' || path[0] >= 'a' && path[0] <= 'z') {
			path = "/" + path
		}
	}
	return url.URL{Scheme: "file", Path: path}
}

func sqliteDSN(path string, ro bool) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	u := sqliteFileURL(absolute, runtime.GOOS)
	q := u.Query()
	if v := filesystemVFS(absolute); v != "" {
		q.Set("vfs", v)
	}
	if ro {
		q.Set("mode", "ro")
	} else {
		q.Set("mode", "rwc")
	}
	q.Set("_busy_timeout", "5000")
	u.RawQuery = q.Encode()
	return u.String(), nil
}
