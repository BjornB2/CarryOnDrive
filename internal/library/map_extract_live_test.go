package library

import (
	"context"
	"encoding/binary"
	"os"
	"testing"
	"time"
)

// Explicitly opt in: one small real extraction in a disposable test library.
// This never reads or writes a user's CarryOn library.
func TestExtractLiveAndorra(t *testing.T) {
	if os.Getenv("COD_EXTRACT_LIVE_ANDORRA") != "1" {
		t.Skip("bounded live source acceptance")
	}
	var p Package
	for _, candidate := range mapPackages {
		if candidate.ID == "map-eu-and-extract-12" {
			p = candidate
			break
		}
	}
	if p.ExtractID == "" || p.Digest != "" || p.Size <= 0 || p.Size > 4<<20 {
		t.Fatal("unexpected live fixture", p.ID, p.Size)
	}
	dir := fixture(t)
	l := open(t, dir)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	started := time.Now()
	if err := l.installPackage(ctx, p); err != nil {
		l.Close()
		t.Fatal(err)
	}
	receipt, err := l.readExtractReceipt(p)
	if err != nil || !validSHA(receipt.ObservedSHA256) || receipt.ObservedSHA256 == p.ExtractID {
		l.Close()
		t.Fatal("completion checksum", err, receipt)
	}
	f, err := l.verified(p)
	if err != nil {
		l.Close()
		t.Fatal(err)
	}
	head := make([]byte, 127)
	_, err = f.Read(head)
	f.Close()
	if err != nil || string(head[:7]) != "PMTiles" || head[101] != 12 || int64(binary.LittleEndian.Uint64(head[56:])+binary.LittleEndian.Uint64(head[64:])) != p.Size {
		l.Close()
		t.Fatal("real output structure", err)
	}
	l.Close()
	l = open(t, dir)
	defer l.Close()
	if err = l.statusCheck(p); err != nil {
		t.Fatal("local verification after reopen", err)
	}
	if n := l.received(p); n != 0 {
		t.Fatal("completed map still pending", n)
	}
	t.Logf("PASS real bounded AND compact: %d bytes, maxzoom12, completion SHA256 %s, reopened verified locally in %s", p.Size, receipt.ObservedSHA256, time.Since(started).Round(time.Millisecond))
}
