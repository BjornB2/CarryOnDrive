//go:build darwin

package library

import (
	"context"
	"errors"
	"math"
	"os"
	"testing"
	"time"
)

func TestAIIndexNativeSwapCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := nativeIndexSwapMiB(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled native query ignored stop", err)
	}
}
func TestAIIndexNativeResourceSmoke(t *testing.T) {
	if os.Getenv("CARRYON_NATIVE_RESOURCE_TEST") != "1" {
		t.Skip("explicit outside-sandbox native resource smoke only")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	swap, err := nativeIndexSwapMiB(ctx)
	if err != nil || math.IsNaN(swap) || math.IsInf(swap, 0) || swap < 0 {
		t.Fatal("real kernel swap read failed", swap, err)
	}
	result, err := sampleIndexResources(ctx)
	if err != nil {
		t.Fatal("real resource guard read failed", err)
	}
	t.Logf("native swap %.6f MiB; free %.0f%%; wired %.3f GiB; pressure %d", swap, result.FreePercent, result.WiredGiB, result.Pressure)
}
