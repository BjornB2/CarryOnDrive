package library

import (
	"runtime"
	"strings"
	"testing"
)

func solidCraftPublisherOffers(t *testing.T) []Package {
	t.Helper()
	const repo, tag, version = "tangency-labs/solidcraft", "v0.70.0", "0.70.0"
	baselines, err := releaseBaselines()
	if err != nil {
		t.Fatal(err)
	}
	metadata := githubReleaseMetadata{Tag: tag}
	for _, base := range baselines[repo] {
		name := releaseAssetName(base, repo, version)
		metadata.Assets = append(metadata.Assets, githubReleaseAsset{Name: name, State: "uploaded", Digest: "sha256:" + strings.Repeat("a", 64), Size: 1024, URL: "https://github.com/" + repo + "/releases/download/" + tag + "/" + name})
	}
	_, offers, err := validatedReleaseOffers(repo, metadata)
	if err != nil || len(offers) < 3 {
		t.Fatal("publisher fixture offers unavailable", err, len(offers))
	}
	return offers
}

func TestReleaseOfferPreservesIndependentSolidCraftPublisherPin(t *testing.T) {
	for _, id := range []string{"solidcraft-macos-apple-silicon", "solidcraft-macos-intel"} {
		if got := (Package{ID: id}).requiresAppleID(); got != (runtime.GOOS == "darwin") {
			t.Fatal("original exact-ID policy changed", id, got)
		}
	}
	for _, offer := range solidCraftPublisherOffers(t) {
		base, ok := validatedReleaseOfferBase(offer)
		if !ok || offer.ID == base.ID {
			t.Fatal("fixture did not produce an independently validated versioned offer", offer.ID)
		}
		want := runtime.GOOS == "darwin" && (base.ID == "solidcraft-macos-apple-silicon" || base.ID == "solidcraft-macos-intel")
		if offer.requiresAppleID() != want {
			t.Fatal("versioned package lost or gained the wrong platform publisher pin", base.ID, offer.ID)
		}
	}
}

func TestReleaseOfferPublisherBindingRejectsForgedMetadata(t *testing.T) {
	for _, offer := range solidCraftPublisherOffers(t) {
		base, _ := validatedReleaseOfferBase(offer)
		if base.ID != "solidcraft-macos-apple-silicon" {
			continue
		}
		for _, mutate := range []func(*Package){
			func(p *Package) { p.ID += "-forged" },
			func(p *Package) { p.Series = "solidcraft-macos-intel" },
			func(p *Package) { p.Platform = "Windows" },
			func(p *Package) { p.Publisher = "Other publisher" },
			func(p *Package) { p.URL = strings.Replace(p.URL, "tangency-labs/solidcraft", "other/project", 1) },
			func(p *Package) { p.ManualOnly = false },
		} {
			candidate := offer
			mutate(&candidate)
			if _, ok := validatedReleaseOfferBase(candidate); ok || candidate.requiresAppleID() {
				t.Fatal("self-declared metadata established a trusted publisher binding", candidate)
			}
		}
		return
	}
	t.Fatal("Apple Silicon publisher fixture missing")
}

func TestReleaseOfferActuallyInvokesSolidCraftPublisherVerification(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("actual codesign verification is macOS-only")
	}
	l := &Library{state: Status{Path: t.TempDir()}}
	for _, offer := range solidCraftPublisherOffers(t) {
		if !offer.requiresAppleID() {
			continue
		}
		// No publisher payload is downloaded. A missing synthetic target must
		// fail in the actual codesign path rather than silently bypassing it.
		if err := l.verifyPublisher(offer, "missing-fixture.dmg"); err == nil || !strings.Contains(err.Error(), "SolidCraft Developer ID") {
			t.Fatal("versioned offer bypassed independent publisher verification", err)
		}
		return
	}
	t.Fatal("trusted Mac offer missing")
}
