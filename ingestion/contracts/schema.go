package contracts

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed upstream/ingestion-batch.schema.json
var batchSchema []byte

const maxJSONBytes = 32 * 1024 * 1024

var compileBatch = sync.OnceValues(func() (*jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(batchSchema))
	if err != nil {
		return nil, err
	}
	const location = "ingestion-batch.schema.json"
	if err := compiler.AddResource(location, document); err != nil {
		return nil, err
	}
	return compiler.Compile(location)
})

func ValidateBatch(raw []byte) error {
	if len(raw) > maxJSONBytes {
		return errors.New("batch exceeds decompressed archive limit")
	}
	schema, err := compileBatch()
	if err != nil {
		return fmt.Errorf("compile batch schema: %w", err)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return errors.New("invalid encoded batch")
	}
	if err := schema.Validate(document); err != nil {
		// Detailed schema errors may contain original response data.
		return errors.New("batch does not match the pinned ingestion contract")
	}
	return nil
}
