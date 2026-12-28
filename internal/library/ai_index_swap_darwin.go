//go:build darwin

package library

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"time"
)

// Read kernel byte counters directly, independently of sysctl's localized
// presentation, decimal separators, units and system command exit status.
func nativeIndexSwapMiB(ctx context.Context) (float64, error) {
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		raw, err := syscall.Sysctl("vm.swapusage")
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if err == nil {
			return decodeIndexDarwinSwap([]byte(raw))
		}
		if attempt == 2 || (!errors.Is(err, syscall.EINTR) && !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.ENOMEM)) {
			return 0, fmt.Errorf("sysctl vm.swapusage (binair): %w", err)
		}
		timer := time.NewTimer(50 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return 0, ctx.Err()
		case <-timer.C:
		}
	}
	return 0, errors.New("sysctl vm.swapusage: geen binaire meting")
}
