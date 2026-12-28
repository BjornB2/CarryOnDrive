package library

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// A tiny protocol worker, with no MLX import, model, GPU or model files.
func TestMLXCancellationWorker(t *testing.T) {
	mode := os.Getenv("COD_FAKE_MLX_CANCEL")
	if mode == "" {
		t.Skip("subprocess helper")
	}
	scanner := bufio.NewScanner(os.Stdin)
	first := true
	for scanner.Scan() {
		fmt.Println(`{"Tokens":0}`)
		if first {
			if mode == "slow" {
				time.Sleep(9 * time.Second) // longer than the old forced-kill delay
			} else {
				time.Sleep(time.Minute)
			}
			first = false
		}
		fmt.Println(`{"Tokens":1,"Delta":"7"}`)
		if !scanner.Scan() {
			return
		}
		fmt.Println(`{"Answer":"7"}`)
	}
}

func fakeMLXCancellationSession(t *testing.T, mode string) *mlxSession {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestMLXCancellationWorker$")
	cmd.Env = append(os.Environ(), "COD_FAKE_MLX_CANCEL="+mode)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	m := &mlxSession{cmd: cmd, input: in, output: json.NewDecoder(out), dir: t.TempDir()}
	t.Cleanup(func() {
		in.Close()
		cmd.Process.Kill()
		cmd.Wait()
	})
	return m
}

func TestMLXStopDuringSlowComputeRetainsWorker(t *testing.T) {
	m := fakeMLXCancellationSession(t, "slow")
	pid := m.cmd.Process.Pid
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := m.answer(ctx, "first", "", 20, func(p AIProgress) {
		if p.Tokens == 0 {
			cancel() // Stop while the worker is computing, before any text exists
		}
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("stop should drain the worker, not kill it: %v", err)
	}
	var text strings.Builder
	a, err := m.answer(t.Context(), "follow-up", "", 20, func(AIProgress) {}, func(s string) error {
		text.WriteString(s)
		return nil
	})
	if err != nil || a != "7" || text.String() != "7" || m.cmd.Process.Pid != pid {
		t.Fatalf("follow-up must reuse a synchronized, live worker: %q, %q, %v", a, text.String(), err)
	}
}

func TestMLXDeadlineStillTerminatesUnresponsiveWorker(t *testing.T) {
	m := fakeMLXCancellationSession(t, "blocked")
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := m.answer(ctx, "first", "", 20, func(AIProgress) {}, nil)
	if err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("a real deadline must still terminate the blocked worker: %v", err)
	}
}

func TestMLXShutdownReleasesActiveWorker(t *testing.T) {
	m := fakeMLXCancellationSession(t, "blocked")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := &AIControl{resident: m, stop: cancel, done: make(chan struct{})}
	ready := make(chan struct{}, 1)
	go func() {
		m.answer(ctx, "first", "", 20, func(AIProgress) {
			select {
			case ready <- struct{}{}:
			default:
			}
		}, nil)
		close(c.done)
	}()
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not start")
	}
	closed := make(chan struct{})
	go func() { c.close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("explicit shutdown must not wait for the canceled computation")
	}
	if c.resident != nil {
		t.Fatal("shutdown retained the model")
	}
}

func TestMLXStopStillHonorsOriginalDeadline(t *testing.T) {
	m := fakeMLXCancellationSession(t, "blocked")
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := m.answer(ctx, "first", "", 20, func(AIProgress) { cancel() }, nil)
	if err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("Stop must not remove the hard deadline for a stuck worker: %v", err)
	}
}
