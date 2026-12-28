package library

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
)

const diagnosticPath = "Config/Logs/operations.jsonl"
const diagnosticLimit = 1 << 20

// LogDiagnostic records operational events only. Callers must never pass chat
// text, request bodies, tokens or source passages. Logging is best-effort.
// Opening per entry avoids held log handles when moving the drive on Windows.
func (l *Library) LogDiagnostic(event, detail string) {
	l.diagnosticMu.Lock()
	defer l.diagnosticMu.Unlock()
	if l.root == nil || l.writer() != nil {
		return
	}
	if l.safe(diagnosticPath, true) != nil {
		return
	}
	for _, old := range []string{diagnosticPath, diagnosticPath + ".1", diagnosticPath + ".2"} {
		st, e := l.root.Lstat(old)
		if e == nil && !st.Mode().IsRegular() {
			return
		}
	}
	detail = strings.ReplaceAll(detail, l.state.Path, "[CarryOnData]")
	detail = strings.ReplaceAll(detail, os.TempDir(), "[temporary]")
	detail = boundedIndexText(detail, 1024)
	data, e := json.Marshal(struct{ Time, Platform, Event, Detail string }{time.Now().UTC().Format(time.RFC3339Nano), runtime.GOOS + "/" + runtime.GOARCH, event, detail})
	if e != nil {
		return
	}
	data = append(data, '\n')
	if st, e := l.root.Stat(diagnosticPath); e == nil && st.Size()+int64(len(data)) > diagnosticLimit {
		_ = l.root.Remove(diagnosticPath + ".2")
		if _, e = l.root.Stat(diagnosticPath + ".1"); e == nil {
			if l.root.Rename(diagnosticPath+".1", diagnosticPath+".2") != nil {
				return
			}
		}
		if l.root.Rename(diagnosticPath, diagnosticPath+".1") != nil {
			return
		}
	}
	f, e := l.root.OpenFile(diagnosticPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return
	}
	_, _ = f.Write(data)
	_ = f.Close()
}

func (l *Library) LogHardware() {
	total, available := memory()
	l.LogDiagnostic("launcher.started", fmt.Sprintf("threads=%d memory_bytes=%d available_bytes=%d", runtime.NumCPU(), total, available))
}
