package contracts

import _ "embed"

//go:embed ingestion-batch.schema.json
var ingestionBatchSchema []byte

func IngestionBatchSchema() []byte {

	return append([]byte(nil), ingestionBatchSchema...)
}
