package library

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
)

func (l *Library) writer() error {
	if l.lock == nil || l.state.Mode != "write" {
		return fs.ErrPermission
	}
	a, e := l.lock.Stat()
	if e != nil {
		return e
	}
	b, e := l.root.Lstat("Config/write.lock")
	if e != nil || !os.SameFile(a, b) {
		return fs.ErrPermission
	}
	dir, e := l.root.Stat(".")
	if e != nil {
		return e
	}
	current, e := os.Stat(l.state.Path)
	if e != nil || !os.SameFile(dir, current) {
		return fs.ErrPermission
	}
	data, e := l.read("Config/library.json")
	var who Identity
	if e != nil || json.Unmarshal(data, &who) != nil || who.Format != format || who.ID != l.state.ID {
		return fs.ErrPermission
	}
	return nil
}
func (l *Library) safe(name string, create bool) error {
	if !fs.ValidPath(name) || strings.Contains(name, "\\") {
		return fs.ErrInvalid
	}
	parts := strings.Split(name, "/")
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		st, e := l.root.Lstat(p)
		if errors.Is(e, fs.ErrNotExist) {
			if i == len(parts)-1 {
				return nil
			}
			if !create {
				return e
			}
			if e = l.root.Mkdir(p, 0700); e != nil {
				return e
			}
			continue
		}
		if e != nil {
			return e
		}
		if i == len(parts)-1 && !st.Mode().IsRegular() || i < len(parts)-1 && !st.IsDir() {
			return fs.ErrInvalid
		}
	}
	return nil
}
func (l *Library) save(name string, data []byte) error {
	if e := l.writer(); e != nil {
		return e
	}
	if e := l.safe(name, true); e != nil {
		return e
	}
	tmp := path.Join(path.Dir(name), ".write-"+rand.Text())
	f, e := l.root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer l.root.Remove(tmp)
	_, e = f.Write(data)
	if e = errors.Join(e, f.Sync(), f.Close()); e != nil {
		return e
	}
	if e = l.writer(); e != nil {
		return e
	}
	return l.root.Rename(tmp, name)
}
