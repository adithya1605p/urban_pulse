package openaq

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMeasurementsPreservesEvidenceAndProviderPagination(t *testing.T) {
	const key = "fixture-key-only"
	const raw = "{\"meta\":{\"page\":1,\"limit\":1,\"found\":\"2\"},\"results\":[{\"value\":21.700}]}"
	from := time.Date(2026, 12, 22, 3, 30, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/v3/sensors/99/measurements" || r.Header.Get("X-API-Key") != key ||
			query.Get("datetime_from") != from.Format(time.RFC3339) || query.Get("datetime_to") != to.Format(time.RFC3339) ||
			query.Get("limit") != "100" || query.Get("page") != "1" {
			t.Error("request did not match the provider contract")
		}
		w.Header().Set("Retry-After", "5")
		w.Header().Set("Set-Cookie", "never archive this cookie")
		_, _ = w.Write([]byte(raw))
	}))
	defer server.Close()
	client, err := newClient(server.URL, key, server.Client().Transport, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	response := client.Measurements(t.Context(), 99, from, to, 1, 100)
	if response.Response.ErrorCode != "" || response.Response.Body == nil || *response.Response.Body != raw ||
		response.Response.BodySHA256 == "" || len(response.Results) != 1 || !response.HasNext ||
		response.Response.Headers["retry-after"] != "5" || response.Response.Headers["set-cookie"] != "" {
		t.Fatalf("unexpected source response capture: %+v", response)
	}
}

func TestSourceKeyDoesNotFollowRedirectOrReachArchive(t *testing.T) {
	const key = "fixture-key-only"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("page") == "1" {
			http.Redirect(w, r, "/unexpected", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(key))
	}))
	defer server.Close()
	client, err := newClient(server.URL, key, server.Client().Transport, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	redirect := client.Measurements(t.Context(), 99, now.Add(-time.Hour), now, 1, 100).Response
	denied := client.Measurements(t.Context(), 99, now.Add(-time.Hour), now, 2, 100).Response
	if calls != 2 || redirect.ErrorCode != "SOURCE_HTTP_302" || denied.ErrorCode != "SOURCE_HTTP_403" ||
		denied.Body != nil || denied.BodySHA256 != "" {
		t.Fatalf("unexpected redirect or redaction behavior: %+v %+v", redirect, denied)
	}
}
