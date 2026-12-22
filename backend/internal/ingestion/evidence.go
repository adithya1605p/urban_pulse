package ingestion

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/clock"
	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
)

var (
	ErrDuplicateResponseRef = errors.New("duplicate response reference")
	ErrMissingEvidence      = errors.New("source evidence missing")
	ErrInvalidEvidence      = errors.New("invalid source evidence")
	ErrEvidenceHashMismatch = errors.New("source evidence hash mismatch")
	ErrEvidenceMismatch     = errors.New("candidate differs from source")
)

type responseEvidence struct {
	response wire.RawResponse
	results  []any
	err      error
}

type evidenceIndex struct {
	responses map[string]responseEvidence
	maxBytes  int
}

func newEvidenceIndex(
	responses []wire.RawResponse,
	maxBytes int,
) (*evidenceIndex, error) {

	if maxBytes <= 0 {
		return nil, ErrInvalidEvidence
	}

	index := &evidenceIndex{
		responses: make(map[string]responseEvidence),
		maxBytes:  maxBytes,
	}

	for _, response := range responses {

		if response.ResponseRef == "" {
			return nil, ErrInvalidEvidence
		}

		if _, exists := index.responses[response.ResponseRef]; exists {
			return nil, ErrDuplicateResponseRef
		}

		results, err := parseArchivedResponse(
			response,
			maxBytes,
		)

		index.responses[response.ResponseRef] = responseEvidence{
			response: response,
			results:  results,
			err:      err,
		}
	}

	return index, nil
}

func parseArchivedResponse(
	response wire.RawResponse,
	maxBytes int,
) ([]any, error) {

	if response.Body == nil ||
		response.BodyTruncated ||
		response.HTTPStatus == nil ||
		response.Endpoint != "measurements" {

		return nil, ErrMissingEvidence
	}

	status, err := response.HTTPStatus.Int64()

	if err != nil || status != 200 {
		return nil, ErrMissingEvidence
	}

	body := []byte(*response.Body)

	if len(body) > maxBytes {
		return nil, ErrInvalidEvidence
	}

	if response.BodySHA256 != nil {

		hash := sha256.Sum256(body)

		actual := hex.EncodeToString(hash[:])

		if !strings.EqualFold(
			actual,
			*response.BodySHA256,
		) {

			return nil, ErrEvidenceHashMismatch
		}
	}

	document, err := wire.DecodeStrictJSON(
		body,
		maxBytes,
	)

	if err != nil {
		return nil, ErrInvalidEvidence
	}

	object, ok := document.(map[string]any)
	if !ok {
		return nil, ErrInvalidEvidence
	}

	results, ok := object["results"].([]any)
	if !ok {
		return nil, ErrInvalidEvidence
	}

	if meta, ok := object["meta"].(map[string]any); ok {

		if pageValue, exists := meta["page"]; exists {

			pageNumber, ok := pageValue.(json.Number)
			if !ok {
				return nil, ErrInvalidEvidence
			}

			actualPage, err := pageNumber.Int64()
			if err != nil {
				return nil, ErrInvalidEvidence
			}

			expectedPage, err := response.Page.Int64()

			if err != nil || actualPage != expectedPage {
				return nil, ErrEvidenceMismatch
			}
		}
	}

	return results, nil
}

func (e *evidenceIndex) verifyLive(
	prepared PreparedLiveCandidate,
	candidate wire.Candidate,
) (int64, error) {

	if candidate.ResponseRef == nil ||
		candidate.ResultIndex == nil {

		return 0, ErrMissingEvidence
	}

	entry, exists := e.responses[*candidate.ResponseRef]

	if !exists {
		return 0, ErrMissingEvidence
	}

	if entry.err != nil {
		return 0, entry.err
	}

	resultIndex, err := candidate.ResultIndex.Int64()

	if err != nil ||
		resultIndex < 0 ||
		resultIndex >= int64(len(entry.results)) {

		return 0, ErrInvalidEvidence
	}

	response := entry.response

	locationID, err := response.LocationID.Int64()

	if err != nil ||
		locationID != prepared.Station.SourceLocationID {

		return 0, ErrEvidenceMismatch
	}

	sensorID, err := response.SensorID.Int64()

	if err != nil ||
		sensorID != prepared.Sensor.SourceSensorID {

		return 0, ErrEvidenceMismatch
	}

	receivedAt, err := clock.ParseUTC(response.ReceivedAt)

	if err != nil ||
		!receivedAt.Equal(prepared.Facts.CollectedAt) {

		return 0, ErrEvidenceMismatch
	}

	windowStart, err := clock.ParseUTC(response.WindowStart)
	if err != nil {
		return 0, ErrInvalidEvidence
	}

	windowEnd, err := clock.ParseUTC(response.WindowEnd)
	if err != nil {
		return 0, ErrInvalidEvidence
	}

	if !windowStart.Before(windowEnd) ||
		!prepared.Facts.PeriodEnd.After(windowStart) ||
		prepared.Facts.PeriodEnd.After(windowEnd) {

		return 0, ErrEvidenceMismatch
	}

	result, ok := entry.results[resultIndex].(map[string]any)
	if !ok {
		return 0, ErrInvalidEvidence
	}

	sourceValue, ok := result["value"].(json.Number)
	if !ok {
		return 0, ErrEvidenceMismatch
	}

	canonicalSource, err := canonicalNumber(sourceValue)
	if err != nil {
		return 0, ErrInvalidEvidence
	}

	canonicalCandidate, err := canonicalNumber(
		json.Number(prepared.OriginalValue),
	)

	if err != nil || canonicalSource != canonicalCandidate {
		return 0, ErrEvidenceMismatch
	}

	parameter, ok := result["parameter"].(map[string]any)
	if !ok {
		return 0, ErrInvalidEvidence
	}

	parameterNumber, ok := parameter["id"].(json.Number)
	if !ok {
		return 0, ErrInvalidEvidence
	}

	parameterID, err := parameterNumber.Int64()

	if err != nil ||
		parameterID != prepared.Sensor.SourceParameterID ||
		parameter["name"] != prepared.Sensor.SourceParameterName ||
		parameter["units"] != prepared.OriginalUnit {

		return 0, ErrEvidenceMismatch
	}

	period, ok := result["period"].(map[string]any)
	if !ok {
		return 0, ErrInvalidEvidence
	}

	start, err := providerTimestamp(period["datetimeFrom"])
	if err != nil {
		return 0, err
	}

	end, err := providerTimestamp(period["datetimeTo"])
	if err != nil {
		return 0, err
	}

	if !start.Equal(prepared.Facts.PeriodStart) ||
		!end.Equal(prepared.Facts.PeriodEnd) {

		return 0, ErrEvidenceMismatch
	}

	flagInfo, ok := result["flagInfo"].(map[string]any)
	if !ok {
		return 0, ErrInvalidEvidence
	}

	sourceFlags, ok := flagInfo["hasFlags"].(bool)

	if !ok ||
		sourceFlags ||
		candidate.Flags == nil ||
		*candidate.Flags != sourceFlags {

		return 0, ErrEvidenceMismatch
	}

	candidateCoverage, err := wire.DecodeStrictJSON(
		candidate.Coverage,
		e.maxBytes,
	)

	if err != nil {
		return 0, ErrInvalidEvidence
	}

	sourceCoverageBytes, err := canonicalJSONBytes(
		result["coverage"],
	)

	if err != nil {
		return 0, ErrInvalidEvidence
	}

	candidateCoverageBytes, err := canonicalJSONBytes(
		candidateCoverage,
	)

	if err != nil ||
		!bytes.Equal(
			sourceCoverageBytes,
			candidateCoverageBytes,
		) {

		return 0, ErrEvidenceMismatch
	}

	return resultIndex, nil
}

func providerTimestamp(value any) (time.Time, error) {

	object, ok := value.(map[string]any)
	if !ok {
		return time.Time{}, ErrInvalidEvidence
	}

	raw, ok := object["utc"].(string)
	if !ok {
		return time.Time{}, ErrInvalidEvidence
	}

	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, ErrInvalidEvidence
	}

	_, offset := parsed.Zone()

	if offset != 0 {
		return time.Time{}, ErrInvalidEvidence
	}

	return parsed.UTC(), nil
}
