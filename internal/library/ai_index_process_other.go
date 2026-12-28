//go:build !windows

package library

import (
	"os"
	"os/exec"
)

func startIndexWorker(cmd *exec.Cmd) (interrupt, release func(), err error) {
	if err = cmd.Start(); err != nil {
		return nil, nil, err
	}
	return func() { _ = cmd.Process.Signal(os.Interrupt) }, func() {}, nil
}
