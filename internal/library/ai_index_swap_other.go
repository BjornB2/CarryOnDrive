//go:build !darwin

package library

import (
	"context"
	"errors"
)

func nativeIndexSwapMiB(ctx context.Context) (float64, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	return 0, errors.New("Darwin swapmeting niet beschikbaar op dit platform")
}
