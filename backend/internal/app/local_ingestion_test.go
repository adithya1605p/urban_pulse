package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

type fakeArchiveConsumer struct {
	calls  []string
	reject map[string]error
}

func (f *fakeArchiveConsumer) Consume(_ context.Context, dataset domain.Dataset, object ports.ArchiveObject, body io.Reader) error {
	if dataset != domain.DatasetLive {
		return errors.New("unexpected dataset")
	}
	if _, err := io.ReadAll(body); err != nil {
		return err
	}
	f.calls = append(f.calls, object.Key)
	if err, ok := f.reject[object.Key]; ok {
		return err
	}
	return nil
}

func (f *fakeArchiveConsumer) count(key string) int {
	n := 0
	for _, call := range f.calls {
		if call == key {
			n++
		}
	}
	return n
}

func writeArchive(t *testing.T, root, relative, body string) string {
	t.Helper()
	path := filepath.Join(root, "raw", "live", filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLocalArchiveScannerDoesNotRetryUnchangedRejectedArchive(t *testing.T) {
	root := t.TempDir()
	const good = "raw/live/year=2026/month=12/day=22/20261222T100000Z/good.json.gz"
	const bad = "raw/live/year=2026/month=12/day=22/20261222T100000Z/bad.json.gz"
	writeArchive(t, root, strings.TrimPrefix(good, "raw/live/"), "good")
	badPath := writeArchive(t, root, strings.TrimPrefix(bad, "raw/live/"), "bad")
	writeArchive(t, root, "year=2026/month=12/day=22/20261222T100000Z/.archive-123", "partial")

	var logs bytes.Buffer
	consumer := &fakeArchiveConsumer{reject: map[string]error{bad: errors.New("schema violation")}}
	scanner := newLocalArchiveScanner(root, consumer, slog.New(slog.NewTextHandler(&logs, nil)))

	for i := 0; i < 5; i++ {
		if err := scanner.scan(context.Background()); err != nil {
			t.Fatalf("scan %d: %v", i, err)
		}
	}
	if got := consumer.count(good); got != 1 {
		t.Fatalf("good archive consumed %d times, want 1", got)
	}
	if got := consumer.count(bad); got != 1 {
		t.Fatalf("unchanged rejected archive attempted %d times, want 1", got)
	}
	if got := strings.Count(logs.String(), "local LIVE archive rejected"); got != 1 {
		t.Fatalf("rejection logged %d times, want 1", got)
	}
	if len(consumer.calls) != 2 {
		t.Fatalf("temp files must be ignored; calls = %v", consumer.calls)
	}

	// A rewritten file gets another chance and is consumed once it is valid.
	delete(consumer.reject, bad)
	if err := os.WriteFile(badPath, []byte("fixed archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(badPath, later, later); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := scanner.scan(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := consumer.count(bad); got != 2 {
		t.Fatalf("changed archive attempted %d times in total, want 2", got)
	}
}

func TestLocalArchiveScannerDoesNotRecordRejectionOnCancellation(t *testing.T) {
	root := t.TempDir()
	const key = "raw/live/year=2026/month=12/day=22/20261222T100000Z/a.json.gz"
	writeArchive(t, root, strings.TrimPrefix(key, "raw/live/"), "a")

	ctx, cancel := context.WithCancel(context.Background())
	consumer := &cancellingConsumer{cancel: cancel}
	scanner := newLocalArchiveScanner(root, consumer, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := scanner.scan(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("scan error = %v, want context.Canceled", err)
	}
	if len(scanner.rejected) != 0 || len(scanner.consumed) != 0 {
		t.Fatalf("cancelled consume must leave no state: rejected=%v consumed=%v", scanner.rejected, scanner.consumed)
	}
}

type cancellingConsumer struct{ cancel context.CancelFunc }

func (c *cancellingConsumer) Consume(ctx context.Context, _ domain.Dataset, _ ports.ArchiveObject, _ io.Reader) error {
	c.cancel()
	return ctx.Err()
}

func TestLocalArchiveScannerMissingRootIsQuiet(t *testing.T) {
	scanner := newLocalArchiveScanner(filepath.Join(t.TempDir(), "absent"), &fakeArchiveConsumer{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := scanner.scan(context.Background()); err != nil {
		t.Fatalf("missing ingestion directory should not fail: %v", err)
	}
}
