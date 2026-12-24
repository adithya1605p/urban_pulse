package archive

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/adithya1605p/urban_pulse/ingestion/contracts"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/batch"
)

const maxCompressed = 8 * 1024 * 1024

func LiveKey(b batch.Batch) string {
	tick := b.ScheduledAt.UTC()
	return fmt.Sprintf("raw/live/year=%04d/month=%02d/day=%02d/%s/%s.json.gz",
		tick.Year(), tick.Month(), tick.Day(), tick.Format("20060102T150405Z"), b.BatchID)
}

func Encode(b batch.Batch) ([]byte, error) {
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	if err := contracts.ValidateBatch(raw); err != nil {
		return nil, err
	}
	var compressed bytes.Buffer
	stream := gzip.NewWriter(&compressed)
	if _, err := stream.Write(raw); err != nil {
		return nil, err
	}
	if err := stream.Close(); err != nil {
		return nil, err
	}
	if compressed.Len() > maxCompressed {
		return nil, errors.New("batch exceeds compressed archive limit")
	}
	return compressed.Bytes(), nil
}

func ValidateFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxCompressed+1))
	if err != nil {
		return err
	}
	if len(raw) > maxCompressed {
		return errors.New("batch exceeds compressed archive limit")
	}
	source := bytes.NewReader(raw)
	stream, err := gzip.NewReader(source)
	if err != nil {
		return errors.New("invalid gzip batch")
	}
	defer stream.Close()
	stream.Multistream(false)
	document, err := io.ReadAll(io.LimitReader(stream, 32*1024*1024+1))
	if err != nil || source.Len() != 0 {
		return errors.New("gzip batch is corrupt or contains trailing data")
	}
	return contracts.ValidateBatch(document)
}

// Write installs a complete archive without overwriting an earlier attempt or
// exposing a partially written gzip file to a reader.
func Write(root, key string, data []byte) (path string, created bool, err error) {
	if !fs.ValidPath(key) || strings.ContainsAny(key, "\\:") {
		return "", false, errors.New("invalid archive file key")
	}
	path = filepath.Join(root, filepath.FromSlash(key))
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", false, err
	}
	tmp, err := os.CreateTemp(dir, ".archive-*")
	if err != nil {
		return "", false, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := tmp.Write(data); err != nil {
		return "", false, err
	}
	if err := tmp.Sync(); err != nil {
		return "", false, err
	}
	if err := tmp.Close(); err != nil {
		return "", false, err
	}
	if err := os.Link(tmp.Name(), path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return path, false, nil
		}
		return "", false, err
	}
	return path, true, nil
}
