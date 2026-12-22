package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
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
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		seen := make(map[string]struct{})
		for {
			if err := consumeLocalArchives(ctx, root, worker, seen, logger); err != nil && !errors.Is(err, context.Canceled) {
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

func consumeLocalArchives(ctx context.Context, root string, worker *processing.LiveWorker, seen map[string]struct{}, logger *slog.Logger) error {
	base := filepath.Join(root, "raw", "live")
	return filepath.WalkDir(base, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json.gz") {
			return nil
		}
		relative, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		key := "raw/live/" + filepath.ToSlash(relative)
		if _, ok := seen[path]; ok {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		err = worker.Consume(ctx, "LIVE", ports.ArchiveObject{Bucket: "local-files", Key: key}, file)
		closeErr := file.Close()
		if err != nil {
			logger.Error("local LIVE archive rejected", "object", key, "error", err)
			return nil
		}
		if closeErr != nil {
			return closeErr
		}
		seen[path] = struct{}{}
		logger.Info("local LIVE archive consumed", "object", key)
		return nil
	})
}
