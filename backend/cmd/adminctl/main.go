package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/processing"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 3 && args[0] == "verify-live-archive" {
		return verifyArchive(args[1], args[2], out)
	}
	if len(args) != 2 || args[0] != "validate-catalog" {
		return fmt.Errorf("usage: urbanpulse-admin validate-catalog <catalog.json> | verify-live-archive <catalog.json> <batch.json.gz>")
	}
	project, err := catalog.LoadProjectFile(args[1])
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Catalog %s: %d station entries, T0 %s\n", project.Snapshot.Version(),
		len(project.Stations), project.T0.Format(time.RFC3339))
	return err
}

func verifyArchive(catalogPath, archivePath string, out io.Writer) error {
	project, err := catalog.LoadProjectFile(catalogPath)
	if err != nil {
		return err
	}
	source, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer source.Close()
	decoder, err := ingestion.NewArchiveDecoder(ingestion.ArchiveLimits{
		MaxCompressedBytes: 8 * 1024 * 1024, MaxDecompressedBytes: 32 * 1024 * 1024,
	})
	if err != nil {
		return err
	}
	store, err := memory.NewReadingStore(48)
	if err != nil {
		return err
	}
	processor, err := processing.NewLiveArchiveProcessor(decoder, store, memory.NewBatchLedger(), 2*1024*1024, time.Minute, time.Now)
	if err != nil {
		return err
	}
	policy := ingestion.BatchPolicy{
		ExpectedDataset: domain.DatasetLive, T0: project.T0, CatalogVersion: project.Snapshot.Version(),
	}
	result, err := processor.Process(context.Background(), source, policy, project.Snapshot, ingestion.ArchiveRef{
		Bucket: "offline-verification", ObjectKey: "raw/live/" + filepath.Base(archivePath),
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "LIVE archive verified locally: inserted=%d duplicates=%d rejected=%d skipped=%d\n",
		result.Summary.Inserted, result.Summary.Duplicates, result.Summary.Rejected, result.Summary.Skipped)
	return err
}
