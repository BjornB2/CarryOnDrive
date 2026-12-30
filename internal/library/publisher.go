package library

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// The expected team is pinned independently of downloaded manifests.
func (p Package) requiresAppleID() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	baseID := p.ID
	if baseID != "solidcraft-macos-apple-silicon" && baseID != "solidcraft-macos-intel" {
		if p.Kind != "software" || (p.Series != "solidcraft-macos-apple-silicon" && p.Series != "solidcraft-macos-intel") || !strings.HasPrefix(p.ID, p.Series+"-release-") {
			return false
		}
		// A versioned offer has a different file/receipt identity. Inherit the
		// independent publisher pin only after the entire package has been
		// reconstructed from its compiled, platform-specific release blueprint.
		// A self-declared Series or Publisher alone never establishes this link.
		base, ok := validatedReleaseOfferBase(p)
		if !ok {
			return false
		}
		baseID = base.ID
	}
	return baseID == "solidcraft-macos-apple-silicon" || baseID == "solidcraft-macos-intel"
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
