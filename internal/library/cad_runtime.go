package library

import (
	"context"
	"debug/macho"
	"fmt"
	"io/fs"
	"os/exec"
	"runtime"
)

// The installed native CLI is optional. Its absolute macOS path must never be
// interpreted as a path on the current Windows drive or a Linux mount.
func solidCommand(ctx context.Context, args ...string) (*exec.Cmd, error) {
	if runtime.GOOS != "darwin" || !nativeSolidCLI(solidSkillCLI, runtime.GOARCH) {
		return nil, fmt.Errorf("SolidCraft CLI (%s/%s): %w", runtime.GOOS, runtime.GOARCH, fs.ErrNotExist)
	}
	return exec.CommandContext(ctx, solidSkillCLI, args...), nil
}

func nativeSolidCLI(path, arch string) bool {
	cpu, ok := map[string]macho.Cpu{"arm64": macho.CpuArm64, "amd64": macho.CpuAmd64}[arch]
	if !ok {
		return false
	}
	fat, err := macho.OpenFat(path)
	if err == nil {
		defer fat.Close()
		for _, a := range fat.Arches {
			if a.Cpu == cpu && a.Type == macho.TypeExec {
				return true
			}
		}
		return false
	}
	if err != macho.ErrNotFat {
		return false
	}
	f, err := macho.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return f.Cpu == cpu && f.Type == macho.TypeExec
}

func solidOutput(ctx context.Context, args ...string) ([]byte, error) {
	cmd, err := solidCommand(ctx, args...)
	if err != nil {
		return nil, err
	}
	return cmd.Output()
}
