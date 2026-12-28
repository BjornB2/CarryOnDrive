package wiki

import (
	"context"
	"os"

	"carryondrive/internal/transfer"
)

var BadDigest = transfer.BadDigest

func (d Document) Check(f *os.File) error {
	return d.CheckProgress(f, nil)
}

func (d Document) CheckProgress(f *os.File, report func(int64)) error {
	return transfer.Check(f, d.Size, d.Digest, report)
}

func (d Document) Download(ctx context.Context, f *os.File, sources []string, progress func(int64)) error {
	return transfer.Download(ctx, client, f, sources, d.Size, progress)
}
