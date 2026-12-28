package library

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// The expected team is pinned independently of downloaded manifests.
func (p Package) requiresAppleID() bool {
	return runtime.GOOS == "darwin" && (p.ID == "solidcraft-macos-apple-silicon" || p.ID == "solidcraft-macos-intel")
}
func (l *Library) verifyPublisher(p Package, name string) error {
	if !p.requiresAppleID() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	const requirement = `-R=anchor apple generic and certificate leaf[subject.OU] = "G5QA5U5X2S" and certificate leaf[field.1.2.840.113635.100.6.1.13] exists`
	if err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", requirement, filepath.Join(l.state.Path, name)).Run(); err != nil {
		return fmt.Errorf("SolidCraft Developer ID: %w", err)
	}
	return nil
}
