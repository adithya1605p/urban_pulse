package ports

import (
	"context"
	"io"
)

// ArchiveObject identifies the immutable bytes signaled by an object event.
type ArchiveObject struct {
	Bucket    string
	Key       string
	VersionID string
	ETag      string
	Size      int64
}

type ArchiveReader interface {
	OpenArchive(ctx context.Context, object ArchiveObject) (io.ReadCloser, error)
}
