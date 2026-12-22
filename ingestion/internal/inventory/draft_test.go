package inventory

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestReviewDraftCannotStartCollection(t *testing.T) {
	location := json.RawMessage(`{"results":[{"id":42,"name":"Fixture","coordinates":{"latitude":17,"longitude":78},"enabled":true}]}`)
	first := json.RawMessage(`{"results":[{"id":7,"parameter":{"id":2,"name":"pm25","units":"µg/m³"},"enabled":true}]}`)
	second := json.RawMessage(`{"results":[{"id":8,"parameter":{"id":77,"name":"unsupported"}}]}`)
	draft, err := NewDraft(42, location, []json.RawMessage{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if len(draft.Sensors) != 2 || draft.Sensors[0].ID != "OAQ-SENSOR:7" || draft.Sensors[0].Metric != "pm25" || draft.Sensors[0].RawUnit != "µg/m³" || draft.Sensors[1].Metric != "" || draft.Stations[0].MappingStatus != "PENDING" || *draft.Stations[0].Latitude != 17 {
		t.Fatalf("unexpected draft: %+v", draft)
	}
	content, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(bytes.NewReader(content)); err == nil {
		t.Fatal("draft should have no T0")
	}
	draft.Version = "test"
	draft.T0 = "2026-12-22T03:30:00Z"
	content, err = json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	project, err := Decode(bytes.NewReader(content))
	if err != nil || len(project.Sensors) != 0 || draft.Stations[0].Enabled || draft.Sensors[0].Enabled || draft.Sensors[0].MetadataVerified || draft.Sensors[0].LicenceApproved {
		t.Fatal("unreviewed metadata activated", err)
	}
	if _, err := NewDraft(41, location, []json.RawMessage{first}); err == nil {
		t.Fatal("accepted wrong location")
	}
	if _, err := NewDraft(42, location, []json.RawMessage{first, first}); err == nil {
		t.Fatal("accepted duplicate sensor")
	}
}

func TestHumidityKeepsProviderIdentity(t *testing.T) {
	location := json.RawMessage(`{"results":[{"id":42,"name":"Fixture"}]}`)
	page := json.RawMessage(`{"results":[{"id":8,"parameter":{"id":98,"name":"relativehumidity","units":"%"}}]}`)
	draft, err := NewDraft(42, location, []json.RawMessage{page})
	if err != nil {
		t.Fatal(err)
	}
	sensor := draft.Sensors[0]
	if sensor.Metric != "humidity" || sensor.ParameterName != "relativehumidity" || sensor.RawUnit != "%" {
		t.Fatal("humidity mapping lost source identity")
	}
}
