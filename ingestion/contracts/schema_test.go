package contracts

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestPinnedSchema(t *testing.T) {
	lock, err := os.ReadFile("contract-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(lock, &expected); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(batchSchema)
	if hex.EncodeToString(digest[:]) != expected.SHA256 {
		t.Fatal("pinned contract differs from its contract lock")
	}
	source, err := os.ReadFile("../../backend/contracts/ingestion-batch.schema.json")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("backend checkout is unavailable")
	}
	if err != nil || !bytes.Equal(source, batchSchema) {
		t.Fatalf("producer and backend schema bytes differ: %v", err)
	}
}
