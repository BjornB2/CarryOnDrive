package library

// ChromiumPackage pins automatic browser startup to the launcher build.
// A downloaded catalog, a local receipt or the user-supplied software directory
// may never select an executable. The launcher checks the archive itself.
func ChromiumPackage(goos, goarch string) (Package, bool) {
	switch goos + "/" + goarch {
	case "darwin/arm64", "darwin/amd64", "linux/amd64", "windows/amd64":
	default:
		return Package{}, false
	}
	id := "chromium-" + goos + "-" + goarch
	packages, err := initialPackages()
	if err == nil {
		for _, p := range packages {
			if p.ID == id && p.Series == id && p.Purpose == "browser" && validSoftware(p) {
				return p, true
			}
		}
	}
	return Package{}, false
}
