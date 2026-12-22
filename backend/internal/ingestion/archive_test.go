package ingestion

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"testing"
)

const testArchiveJSON = `{
	"schemaVersion":"1.0.0",
	"batchId":"archive-test",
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

func gzipFixture(t *testing.T, data []byte) []byte {

	t.Helper()

	var buffer bytes.Buffer

	writer := gzip.NewWriter(&buffer)

	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	return buffer.Bytes()
}

func TestDecodeArchive(t *testing.T) {

	compressed := gzipFixture(
		t,
		[]byte(testArchiveJSON),
	)

	decoder, err := NewArchiveDecoder(
		ArchiveLimits{
			MaxCompressedBytes:   1024 * 1024,
			MaxDecompressedBytes: 1024 * 1024,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	result, err := decoder.Decode(
		context.Background(),
		bytes.NewReader(compressed),
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.Batch.BatchID != "archive-test" {
		t.Error("incorrect decoded batch")
	}

	if len(result.ContentSHA256) != 64 ||
		len(result.CompressedSHA256) != 64 {

		t.Error("invalid archive hashes")
	}

	if result.DecompressedBytes != int64(len(testArchiveJSON)) {
		t.Error("incorrect decompressed byte count")
	}
}

func TestArchiveCompressedLimit(t *testing.T) {

	compressed := gzipFixture(
		t,
		[]byte(testArchiveJSON),
	)

	decoder, err := NewArchiveDecoder(
		ArchiveLimits{
			MaxCompressedBytes:   10,
			MaxDecompressedBytes: 1024 * 1024,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	_, err = decoder.Decode(
		context.Background(),
		bytes.NewReader(compressed),
	)

	if !errors.Is(err, ErrCompressedLimit) {
		t.Errorf("expected compressed limit error, got %v", err)
	}
}

func TestArchiveDecompressedLimit(t *testing.T) {

	compressed := gzipFixture(
		t,
		[]byte(testArchiveJSON),
	)

	decoder, err := NewArchiveDecoder(
		ArchiveLimits{
			MaxCompressedBytes:   1024 * 1024,
			MaxDecompressedBytes: 10,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	_, err = decoder.Decode(
		context.Background(),
		bytes.NewReader(compressed),
	)

	if !errors.Is(err, ErrDecompressedLimit) {
		t.Errorf("expected decompressed limit error, got %v", err)
	}
}

func TestInvalidArchives(t *testing.T) {

	decoder, err := NewArchiveDecoder(
		ArchiveLimits{
			MaxCompressedBytes:   1024 * 1024,
			MaxDecompressedBytes: 1024 * 1024,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	compressed := gzipFixture(
		t,
		[]byte(testArchiveJSON),
	)

	corrupted := append([]byte(nil), compressed...)
	corrupted[len(corrupted)-8] ^= 0xff

	tests := [][]byte{
		[]byte("not gzip"),
		corrupted,
		compressed[:len(compressed)-4],
		append(append([]byte(nil), compressed...), 0x01),
		append(append([]byte(nil), compressed...), compressed...),
	}

	for index, data := range tests {

		_, err := decoder.Decode(
			context.Background(),
			bytes.NewReader(data),
		)

		if !errors.Is(err, ErrInvalidGzip) {
			t.Errorf("archive %d was not rejected: %v", index, err)
		}
	}
}

func TestArchiveCancelledContext(t *testing.T) {

	decoder, err := NewArchiveDecoder(
		ArchiveLimits{
			MaxCompressedBytes:   1024 * 1024,
			MaxDecompressedBytes: 1024 * 1024,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = decoder.Decode(
		ctx,
		bytes.NewReader(nil),
	)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected cancellation error, got %v", err)
	}
}
