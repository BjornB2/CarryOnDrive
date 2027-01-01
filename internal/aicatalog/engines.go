package aicatalog

import (
	"context"
	_ "embed"
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"time"
)

type asset struct {
	Published    string `json:"created_at"`
	Modified     string `json:"updated_at"`
	Name, Digest string
	Size         int64
	URL          string `json:"browser_download_url"`
}
type release struct {
	Tag               string `json:"tag_name"`
	Published         string `json:"published_at"`
	Draft, Prerelease bool
	Body              string
	Assets            []asset
}
type engineRule struct{ Name, Repo, Type, License, Guide string }

var numberedNightly = regexp.MustCompile(`^b[0-9]+$`)

var rules = []engineRule{
	{"llama.cpp", "ggml-org/llama.cpp", "llm", "MIT", "Extract all archives into one folder, preserving libraries. Start llama-server -m MODEL.gguf --host 127.0.0.1. Open http://127.0.0.1:8080. For split GGUF select the first numbered part. Keep all parts together. CPU fallback: use the CPU build. GPU drivers must already be installed."},
	{"KoboldCpp", "LostRuins/koboldcpp", "llm", "AGPL-3.0", "Copy the standalone application to the target computer. Linux/macOS: chmod +x koboldcpp*. Start it, select a GGUF model and open its local interface. Use the NoCUDA or OldPC application for CPU fallback. Do not select its optional image generation functions; no image generation assets are included."},
	{"whisper.cpp", "ggml-org/whisper.cpp", "asr", "MIT", "Extract the full archive with all its libraries. Convert input audio with the included FFmpeg to mono 16 kHz WAV: ffmpeg -i INPUT -ar 16000 -ac 1 OUTPUT.wav. Start whisper-cli -m MODEL.bin -f OUTPUT.wav. Use the CPU build when GPU acceleration fails."},
	{"Sherpa-ONNX", "k2-fsa/sherpa-onnx", "asr+tts", "Apache-2.0", "Extract the complete static distribution. Extract the selected model archive separately. Use the archive's README and supplied tokens, encoder/decoder/joiner or TTS model and lexicon. Start the matching sherpa-onnx recognizer or offline-tts executable. Do not use shared-library-only or no-tts builds for speech synthesis."},
}

// Executable dependencies are pinned by reviewed build-time metadata, never a model card.
//
//go:embed engine-dependencies.json
var dependencyJSON []byte

type dependencyManifest struct {
	Platforms map[string][]File
	Piper     []Variant
}

func dependencies() dependencyManifest {
	var d dependencyManifest
	_ = json.Unmarshal(dependencyJSON, &d)
	return d
}
func (c *Client) releases(ctx context.Context, repo string) ([]release, error) {
	var r []release
	_, e := c.get(ctx, "https://api.github.com/repos/"+repo+"/releases?per_page=20", &r)
	return r, e
}
func platform(name string) string {
	n := strings.ToLower(name)
	if strings.Contains(n, "android") || strings.Contains(n, "s390") || strings.Contains(n, "arm32") || strings.Contains(n, "arm-gnueabihf") || strings.Contains(n, "-x86-") || strings.Contains(n, "i686") || strings.Contains(n, "riscv") || strings.Contains(n, "win32") || strings.Contains(n, "snapdragon") || strings.Contains(n, "xcframework") {
		return ""
	}
	arm := strings.Contains(n, "arm64") || strings.Contains(n, "aarch64")
	if strings.Contains(n, "win") || strings.HasSuffix(n, ".exe") {
		if arm {
			return "Windows ARM64"
		}
		return "Windows x64"
	}
	if strings.Contains(n, "mac") || strings.Contains(n, "osx") {
		if strings.Contains(n, "universal2") {
			return "macOS Universal"
		}
		if arm {
			return "macOS Apple Silicon"
		}
		return "macOS Intel"
	}
	if strings.Contains(n, "linux") || strings.Contains(n, "ubuntu") {
		if arm {
			return "Linux ARM64"
		}
		return "Linux x64"
	}
	return ""
}
func fileOf(a asset) File {
	return File{Name: a.Name, URL: a.URL, Size: a.Size, SHA256: strings.TrimPrefix(a.Digest, "sha256:"), Role: "engine"}
}
func (c *Client) Engines(ctx context.Context) (Page, error) {
	p := Page{At: time.Now().UTC(), Entries: []Entry{}}
	deps := dependencies()
	for _, rule := range rules {
		r := Entry{ID: rule.Repo, Source: "engines", Name: rule.Name, Author: strings.Split(rule.Repo, "/")[0], Type: rule.Type, License: rule.License, Card: rule.Guide, Description: "Platform support follows upstream documentation; no offline hardware certification."}
		rels, err := c.releases(ctx, rule.Repo)
		if err == nil && rule.Name == "whisper.cpp" {
			var fallback release
			if _, e := c.get(ctx, "https://api.github.com/repos/ggml-org/whisper.cpp/releases/tags/v1.8.2", &fallback); e == nil {
				rels = append(rels, fallback)
			}
		}
		if err != nil {
			p.Warning = ErrSource.Error()
			p.Entries = append(p.Entries, r)
			continue
		}
		seenVariants := map[string]int{}
		for _, rel := range rels {
			nightly := rule.Name == "llama.cpp" && numberedNightly.MatchString(rel.Tag)
			if rel.Draft || (rel.Prerelease && !nightly) || (!strings.HasPrefix(rel.Tag, "v") && !nightly) {
				continue
			}
			for _, a := range rel.Assets {
				n := strings.ToLower(a.Name)
				plat := platform(n)
				if rule.Name == "whisper.cpp" && n == "whisper-bin-x64.zip" {
					plat = "Windows x64"
				}
				if plat == "" {
					continue
				}
				accept := false
				switch rule.Name {
				case "llama.cpp":
					accept = strings.HasPrefix(n, "llama-") && strings.Contains(n, "-bin-") && !strings.Contains(n, "openvino") && !strings.Contains(n, "sycl") && !strings.Contains(n, "opencl") && !strings.Contains(n, "rocm")
				case "KoboldCpp":
					accept = strings.HasPrefix(n, "koboldcpp") && (!strings.Contains(n, "mac") || strings.Contains(n, "arm64"))
				case "whisper.cpp":
					accept = strings.HasPrefix(n, "whisper-bin-") && !strings.Contains(n, "opencl")
				case "Sherpa-ONNX":
					accept = strings.HasPrefix(n, "sherpa-onnx-v") && strings.Contains(n, "static") && !strings.Contains(n, "-lib.") && !strings.Contains(n, "no-tts") && !strings.Contains(n, "rknn") && (!strings.Contains(n, "win-") || strings.Contains(n, "-static-mt-release."))
				}
				if !accept {
					continue
				}
				compute := "CPU"
				if rule.Name == "KoboldCpp" && !strings.Contains(n, "nocuda") && !strings.Contains(n, "oldpc") && !strings.Contains(n, "mac") {
					compute = "CUDA"
				}
				for _, g := range []string{"cuda", "vulkan", "metal", "nocuda", "oldpc"} {
					if strings.Contains(n, g) {
						compute = strings.ToUpper(g)
					}
				}
				if plat == "macOS Apple Silicon" {
					compute = "Metal"
				}
				v := Variant{ID: Hash(rule.Repo + "\x00" + strings.Replace(a.Name, rel.Tag, "{version}", 1)), Title: a.Name, Revision: rel.Tag, Platform: plat, Compute: compute, Status: "complete", Integrity: "source-sha256", Engines: []string{rule.Name}, Files: []File{fileOf(a)}}
				if strings.HasPrefix(plat, "Linux") && rule.Name == "llama.cpp" {
					v.Status = "uncertain"
					v.Warning = "Upstream CPU-builds gebruiken Ubuntu 26.04; complete afhankelijkheden voor Ubuntu 22.04/24.04 zijn niet vastgesteld."
				}
				if rel.Prerelease {
					v.Title += " · upstream prerelease"
				}
				if strings.Contains(n, "cuda") {
					found := false
					for _, b := range rel.Assets {
						bn := strings.ToLower(b.Name)
						if strings.HasPrefix(bn, "cudart-") && platform(bn) == plat {
							suffix := strings.Split(n, "-cuda-")
							if len(suffix) == 2 && strings.Contains(bn, "-cuda-"+suffix[1]) {
								v.Files = append(v.Files, fileOf(b))
								found = true
							}
						}
					}
					if !found && rule.Name != "KoboldCpp" {
						v.Status = "incomplete"
						v.Warning = "Passende CUDA-libraries niet vastgesteld."
					}
				}
				// Bundle a same-platform CPU executable as well, including its own dependencies.
				if compute == "CUDA" || compute == "VULKAN" {
					found := false
					for _, b := range rel.Assets {
						bn := strings.ToLower(b.Name)
						if platform(bn) == plat && ((rule.Name == "llama.cpp" && strings.Contains(bn, "-cpu-")) || (rule.Name == "llama.cpp" && strings.Contains(bn, "-bin-ubuntu-"+strings.ToLower(strings.TrimPrefix(plat, "Linux "))+".tar.gz")) || (rule.Name == "KoboldCpp" && strings.Contains(bn, "nocuda"))) {
							v.Files = append(v.Files, fileOf(b))
							found = true
							break
						}
					}
					if !found {
						v.Status = "incomplete"
						v.Warning = "CPU-terugval ontbreekt."
					}
				}
				if rule.Name == "llama.cpp" {
					for _, b := range rel.Assets {
						if strings.HasSuffix(b.Name, "-ui.tar.gz") {
							v.Files = append(v.Files, fileOf(b))
						}
					}
				}
				if strings.HasPrefix(plat, "Windows") {
					extra := deps.Platforms[plat]
					if len(extra) == 0 {
						v.Status = "incomplete"
						v.Warning = "VC++-installatiepakket ontbreekt."
					}
					v.Files = append(v.Files, extra...)
				}
				if rule.Name == "whisper.cpp" {
					ff := deps.Platforms["FFmpeg "+plat]
					if len(ff) == 0 {
						v.Status = "incomplete"
						v.Warning = "Volledige FFmpeg-distributie voor dit platform ontbreekt."
					}
					v.Files = append(v.Files, ff...)
				}
				for _, f := range v.Files {
					v.Size += f.Size
					if !DigestRE.MatchString(f.SHA256) || f.Size <= 0 {
						v.Status = "incomplete"
						v.Warning = "Betrouwbare bronchecksum of bestandsgrootte ontbreekt."
					}
				}
				if index, exists := seenVariants[v.ID]; exists {
					if r.Variants[index].Status != "complete" && v.Status == "complete" {
						r.Variants[index] = v
					}
				} else {
					seenVariants[v.ID] = len(r.Variants)
					r.Variants = append(r.Variants, v)
				}
			}
			if len(r.Variants) > 0 && r.Published == "" {
				r.Published = rel.Published
				r.Modified = rel.Published
			}
		}
		if len(r.Variants) == 0 {
			r.Description = "Geen complete distributie via duurzaam versiegebonden releaselinks beschikbaar. Tijdelijke artifacts en wisselende downloadlinks zijn uitgesloten."
			r.Card += "\n\n" + r.Description
		}
		p.Entries = append(p.Entries, r)
	}
	p.Entries = append(p.Entries, Entry{ID: "OHF-Voice/piper1-gpl", Source: "engines", Name: "Piper", Author: "Open Home Foundation", Type: "tts", License: "GPL-3.0", Modified: "2027-01-01T00:00:00Z", Variants: deps.Piper, Card: "Extract the included Python runtime. Create a local environment with that interpreter. Install the supplied pip wheel, then install piper-tts using --no-index --find-links WHEEL_FOLDER. Keep the ONNX voice and its .onnx.json configuration together. Example: python -m piper -m VOICE.onnx --output_file speech.wav. Language-specific extras are recorded in the package manifest. Windows ARM64 is not assumed to be native."})
	return p, nil
}
func (c *Client) Sherpa(ctx context.Context, search string) (Page, error) {
	p := Page{At: time.Now().UTC(), Entries: []Entry{}}
	for _, tag := range []string{"asr-models", "tts-models"} {
		var rel release
		_, err := c.get(ctx, "https://api.github.com/repos/k2-fsa/sherpa-onnx/releases/tags/"+tag, &rel)
		if err != nil {
			return p, err
		}
		for _, a := range rel.Assets {
			n := strings.ToLower(a.Name)
			if !strings.HasSuffix(n, ".tar.bz2") || strings.Contains(n, "rknn") || !strings.Contains(n, strings.ToLower(search)) {
				continue
			}
			t := "asr"
			if tag == "tts-models" {
				t = "tts"
			}
			f := fileOf(a)
			f.Role = "model"
			v := Variant{ID: Hash("sherpa\x00" + a.Name), Title: a.Name, Status: "uncertain", Warning: "Archiefinhoud en modelspecifieke rollen worden bij downloaden gecontroleerd; compatibiliteit nog niet vastgesteld.", Integrity: "source-sha256", Revision: rel.Published, Format: "ONNX", Engines: []string{"Sherpa-ONNX"}, Files: []File{f}, Size: f.Size}
			p.Entries = append(p.Entries, Entry{ID: a.Name, Source: "sherpa", Name: a.Name, Author: "k2-fsa", Type: t, License: "Zie meegeleverde modellicentie", Published: a.Published, Modified: a.Modified, Variants: []Variant{v}})
		}
	}
	return p, nil
}
func ValidFile(f File) bool {
	return DurableDownload(f.URL) && fs.ValidPath(f.Name) && !strings.ContainsAny(f.Name, "\\\x00") && f.Size > 0 && f.Size < 1<<44 && AllowedURL(f.URL) && (f.SHA256 == "" || DigestRE.MatchString(f.SHA256))
}
func ValidEntry(r Entry) bool {
	if len(r.Variants) > 10000 || len(r.Card) > Limit {
		return false
	}
	allowedDeps := map[string]File{}
	d := dependencies()
	for _, fs := range d.Platforms {
		for _, f := range fs {
			allowedDeps[f.URL] = f
		}
	}
	for _, v := range d.Piper {
		for _, f := range v.Files {
			allowedDeps[f.URL] = f
		}
	}
	official := false
	for _, rule := range rules {
		if r.ID == rule.Repo {
			official = true
		}
	}
	if r.ID == "OHF-Voice/piper1-gpl" {
		official = true
	}
	for _, v := range r.Variants {
		if !DigestRE.MatchString(v.ID) || len(v.Files) == 0 || len(v.Files) > 2000 {
			return false
		}
		for _, f := range v.Files {
			if !ValidFile(f) {
				return false
			}
			if r.Source == "engines" {
				if !official || !DigestRE.MatchString(f.SHA256) {
					return false
				}
				if strings.HasPrefix(f.URL, "https://github.com/"+r.ID+"/releases/download/") {
					continue
				}
				if dep, ok := allowedDeps[f.URL]; !ok || dep.SHA256 != f.SHA256 || dep.Size != f.Size {
					return false
				}
			} else if r.Source == "huggingface" {
				if !RepoRE.MatchString(r.ID) || !RevisionRE.MatchString(v.Revision) || !strings.HasPrefix(f.URL, "https://huggingface.co/"+r.ID+"/resolve/"+v.Revision+"/") {
					return false
				}
				lower := strings.ToLower(f.Name)
				base := path.Base(lower)
				if !(strings.HasSuffix(lower, ".gguf") || strings.HasSuffix(lower, ".bin") || strings.HasSuffix(lower, ".onnx") || strings.HasSuffix(lower, ".onnx.json") || base == "readme.md" || strings.HasPrefix(base, "license") || base == "model_card") {
					return false
				}
			} else if r.Source == "sherpa" {
				if !strings.HasPrefix(f.URL, "https://github.com/k2-fsa/sherpa-onnx/releases/download/") || !strings.HasSuffix(f.Name, ".tar.bz2") {
					return false
				}
			} else {
				return false
			}
		}
	}
	return true
}

// Release discovery can use a latest endpoint; persisted download targets cannot.
// Numbered llama.cpp releases are ordinary retained release assets, not expiring Actions artifacts.
// Moving aliases and publishers known to prune their builds remain excluded.
func EphemeralDownload(raw string) bool {
	lower := strings.ToLower(raw)
	for _, s := range []string{"/latest/", "/nightly/", "/daily/", "/autobuild/", "github.com/btbn/ffmpeg-builds/", "/actions/", "/artifacts/"} {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}
func DurableDownload(raw string) bool {
	if EphemeralDownload(raw) {
		return false
	}
	lower := strings.ToLower(raw)
	for _, s := range []string{"/latest/", "/nightly/", "/daily/", "/autobuild/", "github.com/btbn/ffmpeg-builds/", "/actions/", "/artifacts/"} {
		if strings.Contains(lower, s) {
			return false
		}
	}
	if strings.HasPrefix(lower, "https://huggingface.co/") {
		parts := strings.Split(strings.TrimPrefix(lower, "https://huggingface.co/"), "/")
		return len(parts) >= 5 && parts[2] == "resolve" && RevisionRE.MatchString(parts[3])
	}
	return AllowedURL(raw)
}
