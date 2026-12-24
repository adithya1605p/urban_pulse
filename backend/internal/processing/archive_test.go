package processing

import (
	"bytes"
	"compress/gzip"
	"context"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

const emptyArchiveBatch = `{
	"schemaVersion":"1.0.0",
	"batchId":"archive-pipeline-test",
	"jobId":"archive-job",
	"jobType":"SCHEDULED_COLLECT",
	"dataset":"LIVE",
	"t0":"2026-12-22T03:30:00Z",
	"scheduledAt":"2026-12-22T04:00:00Z",
	"startedAt":"2026-12-22T04:00:01Z",
	"collectedAt":"2026-12-22T04:00:05Z",
	"catalogVersion":"test-catalog",
	"responses":[],
	"outcomes":[],
	"records":[]
}`

func TestArchivePipelineReplay(t *testing.T) {

	ctx := context.Background()

	now := time.Date(
		2026, 12, 22, 4, 1, 0, 0, time.UTC,
	)

	var compressed bytes.Buffer

	writer := gzip.NewWriter(&compressed)

	if _, err := writer.Write([]byte(emptyArchiveBatch)); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	decoder, err := ingestion.NewArchiveDecoder(
		ingestion.ArchiveLimits{
			MaxCompressedBytes:   1024 * 1024,
			MaxDecompressedBytes: 1024 * 1024,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	store, err := memory.NewReadingStore(48)

	if err != nil {
		t.Fatal(err)
	}

	ledger := memory.NewBatchLedger()

	processor, err := NewLiveArchiveProcessor(
		decoder,
		store,
		ledger,
		1024*1024,
		time.Minute,
		func() time.Time {
			return now
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	snapshot, err := catalog.NewSnapshot(
		"test-catalog",
		nil,
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	policy := ingestion.BatchPolicy{
		ExpectedDataset: domain.DatasetLive,
		CatalogVersion:  "test-catalog",
		T0: time.Date(
			2026, 12, 22, 3, 30, 0, 0, time.UTC,
		),
		Cutoff: time.Date(
			2026, 12, 22, 4, 0, 0, 0, time.UTC,
		),
	}

	archive := ingestion.ArchiveRef{
		Bucket:    "fictional-bucket",
		ObjectKey: "raw/live/test.json.gz",
	}

	first, err := processor.Process(
		ctx,
		bytes.NewReader(compressed.Bytes()),
		policy,
		snapshot,
		archive,
	)

	if err != nil ||
		first.ClaimStatus != ports.ClaimAcquired {

		t.Fatalf("initial processing failed: %v", err)
	}

	second, err := processor.Process(
		ctx,
		bytes.NewReader(compressed.Bytes()),
		policy,
		snapshot,
		archive,
	)

	if err != nil ||
		second.ClaimStatus != ports.ClaimAlreadyStored {

		t.Fatalf("replayed batch not recognized: %v", err)
	}

	entry, exists, err := ledger.GetBatch(
		ctx,
		"archive-pipeline-test",
	)

	if err != nil || !exists {
		t.Fatal("batch ledger entry missing")
	}

	if entry.Stage != ports.BatchReadingsStored ||
		entry.Attempt != 1 {

		t.Error("incorrect final batch ledger state")
	}

	t.Log("Initial archive processed; replay correctly skipped")
}
