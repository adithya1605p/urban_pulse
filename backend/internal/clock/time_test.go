package clock

import (
	"testing"
	"time"
)

func TestParseUTC(t *testing.T) {

	value, err := ParseUTC("2026-12-22T03:30:00Z")
	if err != nil {
		t.Fatal(err)
	}

	if value.Location() != time.UTC {
		t.Error("expected UTC timezone")
	}
}

func TestParseInvalidUTC(t *testing.T) {

	values := []string{
		"invalid",
		"2026-12-22T09:00:00+05:30",
		"2026-12-22T09:00:00",
	}

	for _, value := range values {

		if _, err := ParseUTC(value); err == nil {
			t.Errorf("expected rejection of %q", value)
		}
	}
}

func TestISTHourStart(t *testing.T) {

	value, err := ParseUTC("2026-12-22T04:12:00Z")
	if err != nil {
		t.Fatal(err)
	}

	result, err := ISTHourStart(value)
	if err != nil {
		t.Fatal(err)
	}

	expected := "2026-12-22T03:30:00Z"

	if result.Format(time.RFC3339) != expected {
		t.Errorf(
			"expected %s, got %s",
			expected,
			result.Format(time.RFC3339),
		)
	}
}

func TestISTHourBoundary(t *testing.T) {

	tests := []struct {
		value    string
		expected bool
	}{
		{
			value:    "2026-12-22T03:30:00Z",
			expected: true,
		},
		{
			value:    "2026-12-22T04:00:00Z",
			expected: false,
		},
	}

	for _, tt := range tests {

		value, err := ParseUTC(tt.value)
		if err != nil {
			t.Fatal(err)
		}

		result, err := IsISTHourBoundary(value)
		if err != nil {
			t.Fatal(err)
		}

		if result != tt.expected {
			t.Errorf("unexpected result for %s", tt.value)
		}
	}
}
