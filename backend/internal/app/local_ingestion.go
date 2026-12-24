package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/adithya1605p/urban_pulse/internal/processing"
)

// startLocalArchiveRuntime consumes completed local LIVE archives into the
// same memory store read by the local public API. It is deliberately disabled
// when no ingestion directory is configured and never handles DEMO archives.
func startLocalArchiveRuntime(root string, project *catalog.Project, store *memory.ReadingStore, logger *slog.Logger) func() {
	if strings.TrimSpace(root) == "" {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	var once sync.Once
	go func() {
		decoder, err := ingestion.NewArchiveDecoder(ingestion.ArchiveLimits{
			MaxCompressedBytes: 8 * 1024 * 1024, MaxDecompressedBytes: 32 * 1024 * 1024,
		})
		if err != nil {
			logger.Error("local ingestion runtime disabled", "error", err)
			return
		}
		processor, err := processing.NewLiveArchiveProcessor(decoder, store, memory.NewBatchLedger(), 2*1024*1024, time.Minute, time.Now)
		if err != nil {
			logger.Error("local ingestion runtime disabled", "error", err)
			return
		}
		worker, err := processing.NewLiveWorker(processor, store, project, time.Now)
		if err != nil {
			logger.Error("local ingestion runtime disabled", "error", err)
			return
		}
		scanner := newLocalArchiveScanner(root, worker, logger)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			if err := scanner.scan(ctx); err != nil && !errors.Is(err, context.Canceled) {
				logger.Error("local LIVE archive scan failed", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { once.Do(cancel) }
}

// archiveConsumer is the part of the LIVE worker the local scanner needs.
type archiveConsumer interface {
	Consume(ctx context.Context, dataset domain.Dataset, object ports.ArchiveObject, body io.Reader) error
}

// archiveFingerprint identifies one version of a file on disk. A rejected
// archive is retried only after its fingerprint changes, so a bad file is
// logged once instead of on every scan.
type archiveFingerprint struct {
	size    int64
	modTime time.Time
}

type localArchiveScanner struct {
	root     string
	worker   archiveConsumer
	logger   *slog.Logger
	consumed map[string]struct{}
	rejected map[string]archiveFingerprint
}

func newLocalArchiveScanner(root string, worker archiveConsumer, logger *slog.Logger) *localArchiveScanner {
	return &localArchiveScanner{
		root:     root,
		worker:   worker,
		logger:   logger,
		consumed: make(map[string]struct{}),
		rejected: make(map[string]archiveFingerprint),
	}
}

func (s *localArchiveScanner) scan(ctx context.Context) error {
	base := filepath.Join(s.root, "raw", "live")
	return filepath.WalkDir(base, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json.gz") {
			return nil
		}
		if _, ok := s.consumed[path]; ok {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		fingerprint := archiveFingerprint{size: info.Size(), modTime: info.ModTime()}
		if previous, ok := s.rejected[path]; ok && previous == fingerprint {
			return nil
		}
		relative, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		key := "raw/live/" + filepath.ToSlash(relative)
		file, err := os.Open(path)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		err = s.worker.Consume(ctx, domain.DatasetLive, ports.ArchiveObject{Bucket: "local-files", Key: key}, file)
		closeErr := file.Close()
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			s.rejected[path] = fingerprint
			s.logger.Error("local LIVE archive rejected; will retry only if the file changes", "object", key, "error", err)
			return nil
		}
		if closeErr != nil {
			return closeErr
		}
		delete(s.rejected, path)
		s.consumed[path] = struct{}{}
		s.logger.Info("local LIVE archive consumed", "object", key)
		return nil
	})
}
