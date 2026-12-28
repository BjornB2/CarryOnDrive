package library

import (
	"carryondrive/internal/wiki"
	"strings"
	"testing"
)

func TestRadioBrowsers(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	w := &Kiwix{l: l}
	ids, extra, local, e := w.radioInstallers()
	if e != nil || len(ids) != 8 || len(local) != 0 {
		t.Fatal(e, len(ids), len(local))
	}
	var total int64
	for _, id := range ids {
		p, ok := l.document(id)
		if !ok || (!strings.HasPrefix(p.Series, "brave-") && !strings.HasPrefix(p.Series, "chrome-")) || p.Size < 100000000 {
			t.Fatal(id)
		}
		total += p.Size
		w.state.Queue = append(w.state.Queue, wiki.Book{ID: id})
	}
	if total != extra {
		t.Fatal(total, extra)
	}
	if ids, n, _, e := w.radioInstallers(); e != nil || len(ids) != 0 || n != 0 {
		t.Fatal(ids, n, e)
	}
	for _, id := range []string{"radio:MeshCore:v", "radio:Meshtastic:v", "document:meshtastic-web:x", "document:meshcore-web:x", "document:radio-cli-windows-x64:x"} {
		if !needsRadioBrowsers(id) {
			t.Fatal(id)
		}
	}
	if needsRadioBrowsers("document:meshcore-heltec-v3-usb:x") {
		t.Fatal("firmware only")
	}
}

func TestMeshClientsShareQueue(t *testing.T) {
	l := open(t, fixture(t))
	defer l.Close()
	enableTestConnection(t, l)
	w := NewKiwix(l)
	defer w.Close()
	starter, _ := editions()
	if e := w.saveQueue([]wiki.Book{starter}); e != nil {
		t.Fatal(e)
	}
	w.pauseHead()
	var clients []string
	packages, _ := l.packages()
	for _, p := range packages {
		if p.Series == "meshcore-web" || p.Series == "meshtastic-web" {
			clients = append(clients, p.documentID())
		}
	}
	if len(clients) != 2 {
		t.Fatal(clients)
	}
	if e := w.Start(clients[0]); e != nil {
		t.Fatal(e)
	}
	if e := w.StartBatch(clients); e != nil {
		t.Fatal(e)
	}
	q := w.State().Queue
	if len(q) != 11 || q[1].ID != clients[0] || q[10].ID != clients[1] || w.State().Job.Status != "paused" {
		t.Fatal(len(q))
	}
	if n, _ := w.RadioBrowsers(); n != 0 {
		t.Fatal(n)
	}
}
