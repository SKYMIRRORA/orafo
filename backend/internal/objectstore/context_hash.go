package objectstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
)

// HashFileContext verifies the entire file, checking cancellation between reads.
// It never returns a usable digest or byte count for an incomplete read. Local
// filesystem reads remain synchronous; this does not spawn abandoned I/O work.
func HashFileContext(ctx context.Context, path string) (string, int64, error) {
	if e := ctx.Err(); e != nil {
		return "", 0, e
	}
	f, e := os.Open(path)
	if e != nil {
		return "", 0, e
	}
	defer f.Close()
	return hashReaderContext(ctx, f)
}

func hashReaderContext(ctx context.Context, reader io.Reader) (string, int64, error) {
	h := sha256.New()
	n, e := io.Copy(h, contextHashReader{ctx: ctx, reader: reader})
	if e != nil {
		return "", 0, e
	}
	if e = ctx.Err(); e != nil {
		return "", 0, e
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

type contextHashReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextHashReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	n, e := r.reader.Read(p)
	if cancelled := r.ctx.Err(); cancelled != nil {
		return 0, cancelled
	}
	return n, e
}
