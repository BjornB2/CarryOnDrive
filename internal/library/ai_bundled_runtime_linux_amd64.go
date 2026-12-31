//go:build cod_bundled_ai && linux && amd64

package library

import _ "embed"

// These archives are staged only by tools/ai-index/stage-bundled-runtimes.py.
//
//go:embed bundled-ai/linux-amd64/indexer.zip
var bundledBaseIndexRuntime []byte

//go:embed bundled-ai/linux-amd64/e5.zip
var bundledE5IndexRuntime []byte

func bundledIndexRuntimeArchive(id string) []byte {
	switch id {
	case "ai-e5-base-linux-amd64":
		return bundledBaseIndexRuntime
	case "ai-e5-runtime-linux-amd64":
		return bundledE5IndexRuntime
	}
	return nil
}
