package library

// Upstream b13646 publishes a Mac binary for Apple Silicon only. This pinned
// Intel build is an explicit, hash-pinned release download. Existing local
// archives retain their path and bytes; publication is activated separately.
const intelEngine = "ai-llama-mac-x64"
const intelArchive = "llama-b13646-bin-macos-x64-local.tar.gz"

func intelPackage() Package {
	available := aiRuntimeDownloads.Published
	return Package{
		ID: intelEngine, Series: intelEngine, Kind: "software", Category: "software", Purpose: "ai", Platform: "macOS",
		NL: "llama.cpp · macOS Intel", EN: "llama.cpp · macOS Intel",
		DescriptionNL: "Lokale CPU-runtime voor GGUF op Intel Mac. Kies ook een taalmodel.", DescriptionEN: "Local CPU runtime for GGUF on Intel Mac. Also choose a language model.",
		URL:               "https://github.com/Bjornb2/CarryOnDrive/releases/download/" + aiRuntimeDownloads.ReleaseTag + "/" + intelArchive,
		SourceURL:         "https://github.com/Bjornb2/CarryOnDrive/releases/download/" + aiRuntimeDownloads.ReleaseTag + "/CarryOnDrive-ai-runtime-corresponding-source.tar.gz",
		DownloadAvailable: &available,
		Version:           "b13646", License: "MIT", Publisher: "CarryOnDrive (ggml-org/llama.cpp)",
		Size: 16916559, Digest: "8a1abb37cd0a3c53cdd54c96b803f3830b77d977b4779b7202c81489c6474edd",
	}
}
