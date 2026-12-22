package openaq

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	providerURL  = "https://api.openaq.org"
	maxBodyBytes = 2 * 1024 * 1024
)

type Client struct {
	endpoint string
	apiKey   string
	http     *http.Client
	now      func() time.Time
}

func New(apiKey string) (*Client, error) {
	return newClient(providerURL, apiKey, http.DefaultTransport, time.Now)
}

func newClient(endpoint, apiKey string, transport http.RoundTripper, now func() time.Time) (*Client, error) {
	if strings.TrimSpace(apiKey) == "" || strings.ContainsAny(apiKey, " \t\r\n") {
		return nil, errors.New("a local OpenAQ API key is required")
	}
	return &Client{
		endpoint: endpoint, apiKey: apiKey, now: now,
		http: &http.Client{
			Transport: transport, Timeout: 12 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

type Response struct {
	ReceivedAt    time.Time
	Status        *int
	Body          *string
	BodyTruncated bool
	BodySHA256    string
	Headers       map[string]string
	ErrorCode     string
}

type Page struct {
	Response Response
	Results  []json.RawMessage
	HasNext  bool
}

func (c *Client) Measurements(ctx context.Context, sensorID int64, from, to time.Time, page, limit int) Page {
	query := url.Values{
		"datetime_from": {from.UTC().Format(time.RFC3339Nano)},
		"datetime_to":   {to.UTC().Format(time.RFC3339Nano)},
		"limit":         {strconv.Itoa(limit)},
		"page":          {strconv.Itoa(page)},
	}
	response := c.get(ctx, fmt.Sprintf("/v3/sensors/%d/measurements", sensorID), query)
	result := Page{Response: response}
	if response.ErrorCode != "" || response.Body == nil {
		return result
	}
	var payload struct {
		Meta struct {
			Page  int             `json:"page"`
			Limit int             `json:"limit"`
			Found json.RawMessage `json:"found"`
		} `json:"meta"`
		Results []json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal([]byte(*response.Body), &payload); err != nil || payload.Results == nil ||
		(payload.Meta.Page != 0 && payload.Meta.Page != page) || len(payload.Results) > limit {
		result.Response.ErrorCode = "INVALID_PROVIDER_PAGE"
		return result
	}
	result.Results = payload.Results
	pageSize := limit
	if payload.Meta.Limit > 0 && payload.Meta.Limit < pageSize {
		pageSize = payload.Meta.Limit
	}
	found, known := parseFound(payload.Meta.Found)
	if known && len(payload.Results) == 0 && (page-1)*pageSize < found {
		result.Response.ErrorCode = "INCOMPLETE_PROVIDER_PAGE"
		return result
	}
	result.HasNext = len(payload.Results) > 0 && ((known && (page-1)*pageSize+len(payload.Results) < found) ||
		(!known && len(payload.Results) >= pageSize))
	return result
}

func parseFound(raw json.RawMessage) (int, bool) {
	value, err := strconv.Atoi(strings.Trim(string(raw), "\""))
	return value, err == nil && value >= 0
}

type LocationMetadata struct {
	LocationID  int64             `json:"locationId"`
	Location    json.RawMessage   `json:"location"`
	SensorPages []json.RawMessage `json:"sensorPages"`
}

// Discover preserves provisional source metadata for review. It never grants
// permissions or creates an active catalog.
func (c *Client) Discover(ctx context.Context, locationID int64) (LocationMetadata, error) {
	locationPath := fmt.Sprintf("/v3/locations/%d", locationID)
	response := c.get(ctx, locationPath, nil)
	if response.ErrorCode != "" || response.Body == nil || !json.Valid([]byte(*response.Body)) {
		return LocationMetadata{}, fmt.Errorf("OpenAQ location metadata unavailable (%s)", response.ErrorCode)
	}
	result := LocationMetadata{LocationID: locationID, Location: json.RawMessage(*response.Body)}
	if err := wait(ctx, 2*time.Second); err != nil {
		return LocationMetadata{}, err
	}
	const limit = 100
	for page := 1; page <= 5; page++ {
		query := url.Values{"page": {strconv.Itoa(page)}, "limit": {strconv.Itoa(limit)}}
		response := c.get(ctx, locationPath+"/sensors", query)
		if response.ErrorCode != "" || response.Body == nil {
			return LocationMetadata{}, fmt.Errorf("OpenAQ sensor metadata unavailable (%s)", response.ErrorCode)
		}
		var envelope struct {
			Results []json.RawMessage `json:"results"`
			Meta    struct {
				Found json.RawMessage `json:"found"`
			} `json:"meta"`
		}
		if err := json.Unmarshal([]byte(*response.Body), &envelope); err != nil || envelope.Results == nil {
			return LocationMetadata{}, errors.New("invalid OpenAQ sensor metadata")
		}
		result.SensorPages = append(result.SensorPages, json.RawMessage(*response.Body))
		found, known := parseFound(envelope.Meta.Found)
		if (known && (page-1)*limit+len(envelope.Results) >= found) || (!known && len(envelope.Results) < limit) {
			return result, nil
		}
		if err := wait(ctx, 2*time.Second); err != nil {
			return LocationMetadata{}, err
		}
	}
	return LocationMetadata{}, errors.New("OpenAQ sensor metadata exceeded the page limit")
}

func (c *Client) get(ctx context.Context, path string, query url.Values) Response {
	address := c.endpoint + path
	if len(query) != 0 {
		address += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Response{ReceivedAt: c.now().UTC(), ErrorCode: "SOURCE_REQUEST_INVALID"}
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-API-Key", c.apiKey)
	resp, err := c.http.Do(request)
	if err != nil {
		return Response{ReceivedAt: c.now().UTC(), ErrorCode: "SOURCE_TRANSPORT"}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	result := Response{
		ReceivedAt: c.now().UTC(), Status: &resp.StatusCode, Headers: c.headers(resp.Header),
	}
	switch {
	case err != nil:
		result.ErrorCode = "SOURCE_BODY_UNAVAILABLE"
	case len(raw) > maxBodyBytes:
		result.BodyTruncated, result.ErrorCode = true, "SOURCE_BODY_LIMIT"
	case !utf8.Valid(raw):
		result.ErrorCode = "SOURCE_BODY_ENCODING"
	case bytes.Contains(raw, []byte(c.apiKey)):
		result.ErrorCode = "SOURCE_BODY_REDACTED"
	default:
		body := string(raw)
		hash := sha256.Sum256(raw)
		result.Body, result.BodySHA256 = &body, hex.EncodeToString(hash[:])
	}
	if resp.StatusCode != http.StatusOK {
		result.ErrorCode = "SOURCE_HTTP_" + strconv.Itoa(resp.StatusCode)
	}
	return result
}

func (c *Client) headers(headers http.Header) map[string]string {
	allowed := make(map[string]string)
	for _, key := range []string{"content-type", "x-ratelimit-remaining", "x-ratelimit-reset", "retry-after"} {
		if value := headers.Get(key); value != "" && len(value) <= 200 && !strings.Contains(value, c.apiKey) {
			allowed[key] = value
		}
	}
	return allowed
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
