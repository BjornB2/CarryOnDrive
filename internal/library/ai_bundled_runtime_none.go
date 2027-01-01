//go:build !cod_bundled_ai || (windows && arm64)

package library

func bundledIndexRuntimeArchive(id string) []byte { return nil }
