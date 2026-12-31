//go:build windows && amd64

package reader

import (
	"context"
	"golang.org/x/sys/windows"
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

func TestWindowsPrerequisiteTrustPolicies(t *testing.T) {
	revocation, flags := prerequisiteTrustPolicy(false)
	if revocation != windows.WTD_REVOKE_WHOLECHAIN || flags&windows.WTD_CACHE_ONLY_URL_RETRIEVAL != 0 || flags&windows.WTD_REVOCATION_CHECK_NONE != 0 {
		t.Fatal("online trust weakened")
	}
	revocation, flags = prerequisiteTrustPolicy(true)
	if revocation != windows.WTD_REVOKE_NONE || flags&windows.WTD_CACHE_ONLY_URL_RETRIEVAL == 0 || flags&windows.WTD_REVOCATION_CHECK_NONE == 0 || flags&windows.WTD_DISABLE_MD2_MD4 == 0 {
		t.Fatal("offline pinned trust policy incorrect")
	}
}
func TestOfficialVCRedistCachedSignature(t *testing.T) {
	path := os.Getenv("COD_TEST_VCREDIST_PATH")
	if path == "" {
		t.Skip("official installer not supplied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := verifyMicrosoftCachedSignature(ctx, path); err != nil {
		t.Fatal("pinned offline Microsoft signature validation failed")
	}
}
