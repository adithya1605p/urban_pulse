package ingestion

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

var ErrInvalidCanonicalJSON = errors.New("invalid canonical JSON value")

func canonicalNumber(
	number json.Number,
) (json.Number, error) {

	raw := number.String()

	if len(raw) == 0 ||
		len(raw) > 256 ||
		!json.Valid([]byte(raw)) {

		return "", ErrInvalidCanonicalJSON
	}

	sign := ""

	if strings.HasPrefix(raw, "-") {

		sign = "-"
		raw = raw[1:]
	}

	parts := strings.SplitN(
		strings.ToLower(raw),
		"e",
		2,
	)

	mantissa := parts[0]

	exponent := 0

	if len(parts) == 2 {

		parsed, err := strconv.Atoi(parts[1])

		if err != nil || parsed < -10000 || parsed > 10000 {
			return "", ErrInvalidCanonicalJSON
		}

		exponent = parsed
	}

	decimalParts := strings.SplitN(mantissa, ".", 2)

	digits := decimalParts[0]

	if len(decimalParts) == 2 {

		digits += decimalParts[1]
		exponent -= len(decimalParts[1])
	}

	for _, character := range digits {

		if character < '0' || character > '9' {
			return "", ErrInvalidCanonicalJSON
		}
	}

	digits = strings.TrimLeft(digits, "0")

	if digits == "" {
		return json.Number("0"), nil
	}

	trimmed := strings.TrimRight(digits, "0")

	exponent += len(digits) - len(trimmed)

	result := sign +
		trimmed +
		"e" +
		strconv.Itoa(exponent)

	return json.Number(result), nil
}

func canonicalJSONValue(value any) (any, error) {

	switch typed := value.(type) {

	case json.Number:

		return canonicalNumber(typed)

	case map[string]any:

		result := make(map[string]any, len(typed))

		for key, item := range typed {

			normalized, err := canonicalJSONValue(item)

			if err != nil {
				return nil, err
			}

			result[key] = normalized
		}

		return result, nil

	case []any:

		result := make([]any, 0, len(typed))

		for _, item := range typed {

			normalized, err := canonicalJSONValue(item)

			if err != nil {
				return nil, err
			}

			result = append(result, normalized)
		}

		return result, nil

	case string, bool, nil:

		return typed, nil

	default:

		return nil, ErrInvalidCanonicalJSON
	}
}

func canonicalJSONBytes(value any) ([]byte, error) {

	normalized, err := canonicalJSONValue(value)

	if err != nil {
		return nil, err
	}

	return json.Marshal(normalized)
}
