//go:build windows && amd64

package reader

import (
	"context"
	"os"
	"testing"
	"time"
)

// Optional clean-container hooks use the actual OS loader and official installer.
// They do not execute or install a system prerequisite.
func TestWindowsPrerequisiteProbe(t *testing.T) {
	expected := os.Getenv("COD_TEST_EXPECT_VCREDIST")
	if expected == "" {
		t.Skip("clean Windows prerequisite expectation not supplied")
	}
	if expected != "missing" && expected != "ready" {
		t.Fatal("invalid prerequisite expectation")
	}
	s := CheckPrerequisite()
	if !s.Required || s.Ready != (expected == "ready") {
		t.Fatal("unexpected Windows prerequisite state", s)
	}
}
func TestOfficialVCRedistSignature(t *testing.T) {
	path := os.Getenv("COD_TEST_VCREDIST_PATH")
	if path == "" {
		t.Skip("official installer not supplied")
	}
	if e := verifyPrerequisiteFile(path); e != nil {
		t.Fatal("official installer did not match reviewed pin")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if e := verifyMicrosoftSignature(ctx, path); e != nil {
		t.Fatal("official Microsoft signature validation failed")
	}
}
