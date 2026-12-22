package ingestion

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

func bindingFixture(
	t *testing.T,
) (*catalog.Snapshot, Envelope, wire.Candidate) {

	t.Helper()

	batch, policy := testBatchPolicy(t)

	envelope, err := ValidateEnvelope(batch, policy)
	if err != nil {
		t.Fatal(err)
	}

	station := catalog.Station{
		ID:                "OAQ:999999",
		SourceLocationID:  999999,
		Name:              "Fictional test station",
		Provider:          "OpenAQ",
		Enabled:           true,
		InventoryVerified: true,
		LicenceApproved:   true,
		MappingStatus:     catalog.MappingPending,
	}

	sensor := catalog.Sensor{
		ID:                  "OAQ-SENSOR:999999",
		StationID:           station.ID,
		SourceSensorID:      999999,
		SourceParameterID:   1,
		SourceParameterName: "pm25",
		Metric:              domain.MetricPM25,
		RawUnit:             "ug/m3",
		Enabled:             true,
		MetadataVerified:    true,
		LicenceApproved:     true,
	}

	snapshot, err := catalog.NewSnapshot(
		policy.CatalogVersion,
		[]catalog.Station{station},
		[]catalog.Sensor{sensor},
	)

	if err != nil {
		t.Fatal(err)
	}

	candidate := testCandidate()

	candidate.SourceLocationID = ptr(json.Number("999999"))
	candidate.SourceSensorID = ptr(json.Number("999999"))
	candidate.SourceParameterID = ptr(json.Number("1"))
	candidate.SourceParameterName = ptr("pm25")

	return snapshot, envelope, candidate
}

func TestPrepareLiveCandidate(t *testing.T) {

	snapshot, envelope, candidate := bindingFixture(t)

	prepared, err := PrepareLiveCandidate(
		snapshot,
		envelope,
		candidate,
	)

	if err != nil {
		t.Fatal(err)
	}

	if prepared.NormalizedValue != 25.5 ||
		prepared.NormalizedUnit != domain.UnitMicrogramPerCubicMeter {

		t.Error("incorrect normalized measurement")
	}

	if len(prepared.ReadingID) != 64 {
		t.Error("invalid reading ID")
	}

	if prepared.CatalogVersion != snapshot.Version() {
		t.Error("catalog version was not preserved")
	}
}

func TestPrepareInvalidLiveCandidate(t *testing.T) {

	tests := []struct {
		name    string
		modify  func(*wire.Candidate)
		wantErr error
	}{
		{
			name: "unknown station",
			modify: func(c *wire.Candidate) {
				c.StationID = "OAQ:999998"
			},
			wantErr: catalog.ErrUnknownStation,
		},
		{
			name: "incorrect numeric sensor ID",
			modify: func(c *wire.Candidate) {
				c.SourceSensorID = ptr(json.Number("999998"))
			},
			wantErr: ErrSourceIdentityMismatch,
		},
		{
			name: "incorrect parameter name",
			modify: func(c *wire.Candidate) {
				c.SourceParameterName = ptr("pm10")
			},
			wantErr: ErrSourceIdentityMismatch,
		},
		{
			name: "metric mismatch",
			modify: func(c *wire.Candidate) {
				c.Metric = ptr("pm10")
			},
			wantErr: ErrSensorMetricMismatch,
		},
		{
			name: "unit mismatch",
			modify: func(c *wire.Candidate) {
				c.Unit = ptr("mg/m3")
			},
			wantErr: ErrSensorUnitMismatch,
		},
		{
			name: "negative PM25",
			modify: func(c *wire.Candidate) {
				c.Value = ptr(json.Number("-5"))
			},
			wantErr: ErrOutOfRange,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			snapshot, envelope, candidate :=
				bindingFixture(t)

			tt.modify(&candidate)

			_, err := PrepareLiveCandidate(
				snapshot,
				envelope,
				candidate,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}

func TestPrepareWrongCatalogVersion(t *testing.T) {

	_, envelope, candidate := bindingFixture(t)

	snapshot, err := catalog.NewSnapshot(
		"different-version",
		nil,
		nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, err = PrepareLiveCandidate(
		snapshot,
		envelope,
		candidate,
	)

	if !errors.Is(err, ErrCatalogMismatch) {
		t.Errorf("expected catalog mismatch, got %v", err)
	}
}
