package cloud

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/ingestion/contracts"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/collector"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/inventory"
	"github.com/adithya1605p/urban_pulse/ingestion/internal/openaq"
)

type memStore struct {
	mu      sync.Mutex
	objects map[string][]byte
	etags   map[string]string
	version int
	putErr  error
}

func newMemStore() *memStore {
	return &memStore{objects: map[string][]byte{}, etags: map[string]string{}}
}

func (m *memStore) write(key string, body []byte) {
	m.version++
	m.objects[key] = append([]byte(nil), body...)
	m.etags[key] = fmt.Sprintf(`"v%d"`, m.version)
}

func (m *memStore) PutIfAbsent(_ context.Context, key string, body []byte, _ string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.putErr != nil {
		return false, m.putErr
	}
	if _, ok := m.objects[key]; ok {
		return false, nil
	}
	m.write(key, body)
	return true, nil
}

func (m *memStore) Get(_ context.Context, key string) ([]byte, string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	body, ok := m.objects[key]
	return body, m.etags[key], ok, nil
}

func (m *memStore) PutIfMatch(_ context.Context, key string, body []byte, _ string, etag string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.etags[key] != etag {
		return false, nil
	}
	m.write(key, body)
	return true, nil
}

func (m *memStore) keys(prefix string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for key := range m.objects {
		if strings.HasPrefix(key, prefix) {
			out = append(out, key)
		}
	}
	return out
}

type sourceFunc func(context.Context, int64, time.Time, time.Time, int, int) openaq.Page

func (f sourceFunc) Measurements(ctx context.Context, id int64, start, end time.Time, page, limit int) openaq.Page {
	return f(ctx, id, start, end, page, limit)
}

func fixtureCatalog(t *testing.T) inventory.Catalog {
	t.Helper()
	project, err := inventory.Load("../../testdata/catalog.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func okSource(calls *int, status int) sourceFunc {
	return func(_ context.Context, _ int64, _ time.Time, end time.Time, _ int, _ int) openaq.Page {
		*calls++
		now := time.Now().UTC()
		if status != 200 {
			body := `{"detail":"denied"}`
			return openaq.Page{Response: openaq.Response{Status: &status, Body: &body, ReceivedAt: now, ErrorCode: "SOURCE_HTTP_ERROR"}}
		}
		record := fmt.Sprintf(`{"value":18.250,"parameter":{"id":2,"name":"pm25","units":"ug/m3"},"flagInfo":{"hasFlags":false},
			"period":{"datetimeFrom":{"utc":%q},"datetimeTo":{"utc":%q}},"coverage":null}`,
			end.Add(-time.Hour).Format(time.RFC3339), end.Format(time.RFC3339))
		body := `{"meta":{"page":1,"found":1},"results":[` + record + `]}`
		hash := sha256.Sum256([]byte(body))
		return openaq.Page{Results: []json.RawMessage{json.RawMessage(record)},
			Response: openaq.Response{Status: &status, Body: &body, ReceivedAt: now, BodySHA256: hex.EncodeToString(hash[:])}}
	}
}

func newSweeper(t *testing.T, store Store, source sourceFunc) *Sweeper {
	return &Sweeper{
		Store:     store,
		Catalog:   fixtureCatalog(t),
		Collector: func(context.Context) (Collector, error) { return collector.New(source), nil },
		Now:       time.Now,
		Logger:    slog.New(slog.DiscardHandler),
	}
}

func event(tick time.Time, attempt string) json.RawMessage {
	raw, _ := json.Marshal(Event{Type: "scheduled-sweep", ScheduledAt: tick.Format(time.RFC3339),
		ScheduleARN: "arn:aws:scheduler:ap-south-1:000000000000:schedule/urbanpulse-dev-schedules/city-sweep", ExecutionID: "exec-1", Attempt: attempt})
	return raw
}

func currentTick() time.Time { return time.Now().UTC().Truncate(30 * time.Minute) }

func TestSweepPublishesValidLiveArchive(t *testing.T) {
	store := newMemStore()
	calls := 0
	result, err := newSweeper(t, store, okSource(&calls, 200)).Run(t.Context(), event(currentTick(), "1"), "req-1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "ARCHIVED" || result.Records != 1 || result.Outcomes != 1 || result.Incomplete != 0 || calls != 1 {
		t.Fatalf("unexpected result %+v (calls %d)", result, calls)
	}
	tick := currentTick()
	wantPrefix := fmt.Sprintf("raw/live/year=%04d/month=%02d/day=%02d/%s/", tick.Year(), tick.Month(), tick.Day(), tick.Format("20060102T150405Z"))
	if !strings.HasPrefix(result.Key, wantPrefix) || !strings.HasSuffix(result.Key, ".json.gz") {
		t.Fatalf("archive key %q is outside %q", result.Key, wantPrefix)
	}
	body, _, _, _ := store.Get(t.Context(), result.Key)
	stream, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	document, _ := io.ReadAll(stream)
	if err := contracts.ValidateBatch(document); err != nil {
		t.Fatalf("published archive violates the pinned schema: %v", err)
	}
	if leases := store.keys("leases/live/"); len(leases) != 1 {
		t.Fatalf("expected one tick lease, got %v", leases)
	}
}

func TestDuplicateDeliveryIsSkippedWithoutSourceCalls(t *testing.T) {
	store := newMemStore()
	calls := 0
	sweeper := newSweeper(t, store, okSource(&calls, 200))
	if _, err := sweeper.Run(t.Context(), event(currentTick(), "1"), "req-1"); err != nil {
		t.Fatal(err)
	}
	result, err := sweeper.Run(t.Context(), event(currentTick(), "2"), "req-2")
	if err != nil || result.Status != "SKIPPED_DUPLICATE" || calls != 1 {
		t.Fatalf("duplicate delivery = %+v, %v (calls %d)", result, err, calls)
	}
	if archives := store.keys("raw/live/"); len(archives) != 1 {
		t.Fatalf("duplicate delivery wrote another archive: %v", archives)
	}
}

func TestConcurrentDeliveriesCollectOnce(t *testing.T) {
	store := newMemStore()
	var mu sync.Mutex
	calls := 0
	source := okSource(&calls, 200)
	locked := sourceFunc(func(ctx context.Context, id int64, s, e time.Time, p, l int) openaq.Page {
		mu.Lock()
		defer mu.Unlock()
		return source(ctx, id, s, e, p, l)
	})
	sweeper := newSweeper(t, store, locked)
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _ = sweeper.Run(context.Background(), event(currentTick(), fmt.Sprint(i)), fmt.Sprint("req-", i))
		}(i)
	}
	wg.Wait()
	if archives := store.keys("raw/live/"); len(archives) != 1 || calls != 1 {
		t.Fatalf("concurrent deliveries produced %d archives and %d source calls", len(archives), calls)
	}
}

func TestExpiredLeaseIsTakenOver(t *testing.T) {
	store := newMemStore()
	tick := currentTick()
	stale, _ := json.Marshal(Lease{ScheduledAt: tick.Format(time.RFC3339), Holder: "crashed", ExpiresAt: time.Now().Add(-time.Minute)})
	store.write(leaseKey(tick), stale)
	calls := 0
	result, err := newSweeper(t, store, okSource(&calls, 200)).Run(t.Context(), event(tick, "2"), "req-2")
	if err != nil || result.Status != "ARCHIVED" {
		t.Fatalf("expired lease must be taken over: %+v, %v", result, err)
	}
	live, _ := json.Marshal(Lease{ScheduledAt: tick.Format(time.RFC3339), Holder: "running", ExpiresAt: time.Now().Add(time.Minute)})
	store2 := newMemStore()
	store2.write(leaseKey(tick), live)
	result, err = newSweeper(t, store2, okSource(&calls, 200)).Run(t.Context(), event(tick, "3"), "req-3")
	if err != nil || result.Status != "SKIPPED_DUPLICATE" {
		t.Fatalf("live lease must be respected: %+v, %v", result, err)
	}
}

func TestInvalidEventsAreRejectedBeforeAnyWrite(t *testing.T) {
	now := time.Now().UTC()
	tick := currentTick()
	cases := map[string]string{
		"wrong type":    fmt.Sprintf(`{"type":"other","scheduledAt":%q}`, tick.Format(time.RFC3339)),
		"not json":      `nope`,
		"off boundary":  fmt.Sprintf(`{"type":"scheduled-sweep","scheduledAt":%q}`, tick.Add(7*time.Minute).Format(time.RFC3339)),
		"future":        fmt.Sprintf(`{"type":"scheduled-sweep","scheduledAt":%q}`, tick.Add(time.Hour).Format(time.RFC3339)),
		"stale backlog": fmt.Sprintf(`{"type":"scheduled-sweep","scheduledAt":%q}`, tick.Add(-7*time.Hour).Format(time.RFC3339)),
		"bad time":      `{"type":"scheduled-sweep","scheduledAt":"yesterday"}`,
	}
	for name, raw := range cases {
		store := newMemStore()
		calls := 0
		if _, err := newSweeper(t, store, okSource(&calls, 200)).Run(t.Context(), json.RawMessage(raw), "r"); !errors.Is(err, ErrInvalidEvent) {
			t.Errorf("%s: error = %v", name, err)
		}
		if len(store.objects) != 0 || calls != 0 {
			t.Errorf("%s: rejected event touched S3 or the source", name)
		}
	}
	if _, _, err := ParseEvent(event(tick, "1"), now); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
}

func TestPreT0TickIsRejected(t *testing.T) {
	sweeper := newSweeper(t, newMemStore(), okSource(new(int), 200))
	sweeper.Catalog.T0 = currentTick()
	if _, err := sweeper.Run(t.Context(), event(currentTick(), "1"), "r"); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("tick at T0 must be rejected, got %v", err)
	}
}

func TestSourceDeniedStillArchivesEvidence(t *testing.T) {
	store := newMemStore()
	calls := 0
	result, err := newSweeper(t, store, okSource(&calls, 403)).Run(t.Context(), event(currentTick(), "1"), "r")
	if !errors.Is(err, ErrSourceDenied) || result.Status != "ARCHIVED" || result.Incomplete != 1 {
		t.Fatalf("denied sweep = %+v, %v", result, err)
	}
	if len(store.keys("raw/live/")) != 1 {
		t.Fatal("denied sweep must still archive its evidence")
	}
}

func TestStoreFailureIsReported(t *testing.T) {
	store := newMemStore()
	store.putErr = errors.New("AccessDenied")
	if _, err := newSweeper(t, store, okSource(new(int), 200)).Run(t.Context(), event(currentTick(), "1"), "r"); err == nil {
		t.Fatal("S3 failures must fail the invocation so Scheduler retries")
	}
}
