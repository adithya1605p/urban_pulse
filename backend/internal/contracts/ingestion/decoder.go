package ingestion

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/adithya1605p/urban_pulse/contracts"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const maxJSONDepth = 64

const schemaLocation = "https://urbanpulse.invalid/contracts/ingestion-batch.schema.json"

var (
	ErrBatchTooLarge   = errors.New("batch exceeds size limit")
	ErrMalformedJSON   = errors.New("malformed batch JSON")
	ErrDuplicateKey    = errors.New("duplicate JSON object key")
	ErrExcessiveDepth  = errors.New("JSON nesting limit exceeded")
	ErrSchemaViolation = errors.New("batch violates ingestion schema")
	ErrWireDecode      = errors.New("batch wire decoding failed")
)

type Decoder struct {
	schema   *jsonschema.Schema
	maxBytes int
}

func NewDecoder(maxBytes int) (*Decoder, error) {

	if maxBytes <= 0 {
		return nil, errors.New("invalid maximum batch size")
	}

	schemaDocument, err := jsonschema.UnmarshalJSON(
		bytes.NewReader(contracts.IngestionBatchSchema()),
	)

	if err != nil {
		return nil, fmt.Errorf("read ingestion schema: %w", err)
	}

	compiler := jsonschema.NewCompiler()

	compiler.AssertFormat()

	if err := compiler.AddResource(
		schemaLocation,
		schemaDocument,
	); err != nil {

		return nil, fmt.Errorf("register ingestion schema: %w", err)
	}

	schema, err := compiler.Compile(schemaLocation)
	if err != nil {
		return nil, fmt.Errorf("compile ingestion schema: %w", err)
	}

	return &Decoder{
		schema:   schema,
		maxBytes: maxBytes,
	}, nil
}

func (d *Decoder) Decode(raw []byte) (Batch, error) {

	document, err := DecodeStrictJSON(raw, d.maxBytes)

	if err != nil {
		return Batch{}, err
	}

	if err := d.schema.Validate(document); err != nil {
		return Batch{}, ErrSchemaViolation
	}

	var batch Batch

	if err := json.Unmarshal(raw, &batch); err != nil {
		return Batch{}, ErrWireDecode
	}

	return batch, nil
}

func DecodeStrictJSON(
	raw []byte,
	maxBytes int,
) (any, error) {

	if maxBytes <= 0 || len(raw) > maxBytes {
		return nil, ErrBatchTooLarge
	}

	if !utf8.Valid(raw) {
		return nil, ErrMalformedJSON
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()

	document, err := readValue(decoder, 0)
	if err != nil {
		return nil, err
	}

	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrMalformedJSON
	}

	return document, nil
}

func readValue(
	decoder *json.Decoder,
	depth int,
) (any, error) {

	if depth > maxJSONDepth {
		return nil, ErrExcessiveDepth
	}

	token, err := decoder.Token()
	if err != nil {
		return nil, ErrMalformedJSON
	}

	delimiter, isDelimiter := token.(json.Delim)

	if !isDelimiter {
		return token, nil
	}

	switch delimiter {

	case '{':

		object := make(map[string]any)

		for decoder.More() {

			keyToken, err := decoder.Token()
			if err != nil {
				return nil, ErrMalformedJSON
			}

			key, ok := keyToken.(string)
			if !ok {
				return nil, ErrMalformedJSON
			}

			if _, exists := object[key]; exists {
				return nil, ErrDuplicateKey
			}

			value, err := readValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}

			object[key] = value
		}

		end, err := decoder.Token()
		if err != nil || end != json.Delim('}') {
			return nil, ErrMalformedJSON
		}

		return object, nil

	case '[':

		array := make([]any, 0)

		for decoder.More() {

			value, err := readValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}

			array = append(array, value)
		}

		end, err := decoder.Token()
		if err != nil || end != json.Delim(']') {
			return nil, ErrMalformedJSON
		}

		return array, nil

	default:
		return nil, ErrMalformedJSON
	}
}
