//go:build !windows || !amd64

package reader

import "context"

func platformPrerequisite() PrerequisiteStatus { return PrerequisiteStatus{Ready: true} }
func runPrerequisiteInstaller(context.Context, string, func()) (bool, error) {
	return false, ErrPrerequisiteUnsupported
}

func runCachedPrerequisiteInstaller(context.Context, string, func()) (bool, error) {
	return false, ErrPrerequisiteUnsupported
}
