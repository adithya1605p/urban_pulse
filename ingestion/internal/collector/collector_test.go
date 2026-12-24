package collector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/internal/archive"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/openaq"
)

type sourceFunc func(context.Context, int64, time.Time, time.Time, int, int) openaq.Page

func (f sourceFunc) Measurements(ctx context.Context, id int64, start, end time.Time, page, limit int) openaq.Page {
	return f(ctx, id, start, end, page, limit)
}

func localCatalog(t *testing.T) inventory.Catalog {
	t.Helper()
	project, err := inventory.Load("../../testdata/catalog.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func TestCollectorArchive(t *testing.T) {
	catalog := localCatalog(t)
	tick := catalog.T0.Add(time.Hour)
	now := tick.Add(time.Second)
	read := func(_ context.Context, sensorID int64, start, end time.Time, page, limit int) openaq.Page {
		if sensorID != 999999 || !start.Equal(catalog.T0) || !end.Equal(tick) || page != 1 || limit != 100 {
			t.Fatal("collector queried outside the reviewed source window")
		}
		record := fmt.Sprintf(`{
			"value":21.700,"parameter":{"id":1,"name":"pm25","units":"ug/m3"},"flagInfo":{"hasFlags":false},
			"period":{"datetimeFrom":{"utc":%q},"datetimeTo":{"utc":%q}},"coverage":null
		}`, catalog.T0.Format(time.RFC3339), tick.Format(time.RFC3339))
		body := `{"meta":{"page":1,"found":1},"results":[` + record + `]}`
		hash := sha256.Sum256([]byte(body))
		status := 200
		return openaq.Page{
			Results:  []json.RawMessage{json.RawMessage(record)},
			Response: openaq.Response{Body: &body, ReceivedAt: now, Status: &status, BodySHA256: hex.EncodeToString(hash[:])},
		}
	}
	engine := &Collector{source: sourceFunc(read), now: func() time.Time { return now }, maxRequests: 240}
	live, err := engine.Collect(t.Context(), catalog, tick)
	if err != nil {
		t.Fatal(err)
	}
	if len(live.Records) != 1 || live.Records[0].Status != "EXTRACTED" || live.Records[0].Value.String() != "21.700" ||
		live.Outcomes[0].Status != "COMPLETE" || len(live.Responses) != 1 {
		t.Fatalf("unexpected collected batch: %+v", live)
	}
	compressed, err := archive.Encode(live)
	if err != nil {
		t.Fatal(err)
	}
	output := os.Getenv("TEST_COLLECTOR_OUTPUT_DIR")
	if output == "" {
		output = t.TempDir()
	}
	path, created, err := archive.Write(output, archive.LiveKey(live), compressed)
	if err != nil || !created {
		t.Fatalf("write archive: %v", err)
	}
	if err := archive.ValidateFile(path); err != nil {
		t.Fatal(err)
	}
	t.Log(path)
}

func TestCollectorsKeepFailedSourceWindowsExplicit(t *testing.T) {
	catalog := localCatalog(t)
	more := catalog.Sensors[0]
	more.SourceSensorID++
	catalog.Sensors = append(catalog.Sensors, more)
	tick := catalog.T0.Add(time.Hour)
	now := tick.Add(time.Second)
	calls := 0
	read := func(_ context.Context, _ int64, _, _ time.Time, _ int, _ int) openaq.Page {
		calls++
		status := 403
		return openaq.Page{Response: openaq.Response{ReceivedAt: now, Status: &status, ErrorCode: "SOURCE_HTTP_403"}}
	}
	engine := &Collector{source: sourceFunc(read), now: func() time.Time { return now }, maxRequests: 240}
	live, err := engine.Collect(t.Context(), catalog, tick)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(live.Records) != 0 || len(live.Outcomes) != 2 {
		t.Fatal("denied source should stop further network requests and leave explicit outcomes")
	}
	for _, item := range live.Outcomes {
		if item.Status != "ERROR" || item.Reason != "SOURCE_ACCESS_DENIED" {
			t.Fatalf("unexpected fetch outcome: %+v", item)
		}
	}
}

func TestCollectorKeepsSuccessfulPagesWhenLaterPagesFail(t *testing.T) {
	catalog := localCatalog(t)
	tick := catalog.T0.Add(time.Hour)
	now := tick.Add(time.Second)
	calls := 0
	read := func(_ context.Context, _ int64, _, _ time.Time, page int, _ int) openaq.Page {
		calls++
		status := 200
		if page == 1 {
			return openaq.Page{HasNext: true, Response: openaq.Response{ReceivedAt: now, Status: &status}}
		}
		status = 500
		return openaq.Page{Response: openaq.Response{ReceivedAt: now, Status: &status, ErrorCode: "SOURCE_HTTP_500"}}
	}
	engine := &Collector{source: sourceFunc(read), now: func() time.Time { return now }, maxRequests: 240}
	live, err := engine.Collect(t.Context(), catalog, tick)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 3 || len(live.Responses) != 3 || live.Outcomes[0].Status != "PARTIAL" ||
		live.Outcomes[0].Pages != 1 || live.Outcomes[0].Reason != "SOURCE_HTTP_500" {
		t.Fatalf("partial response lost provenance or bounded retry: %+v", live)
	}
}
