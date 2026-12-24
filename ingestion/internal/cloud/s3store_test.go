package cloud

import (
	"net"
	"net/url"
	"os"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// TestS3StoreConditionalWrites checks PutIfAbsent and PutIfMatch against a
// disposable S3-compatible endpoint, e.g. MinIO:
// docker run --rm -p 127.0.0.1:9000:9000 minio/minio server /data
// TEST_S3_ENDPOINT=http://127.0.0.1:9000 go test ./internal/cloud -run S3Store
func TestS3StoreConditionalWrites(t *testing.T) {
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("set TEST_S3_ENDPOINT to a disposable S3-compatible endpoint")
	}
	address, err := url.Parse(endpoint)
	if err != nil || !net.ParseIP(address.Hostname()).IsLoopback() {
		t.Fatal("test requires a numeric loopback endpoint")
	}
	client := s3.New(s3.Options{BaseEndpoint: aws.String(endpoint), Region: "ap-south-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider("test", "test", "")})
	bucket := "collector-test"
	_, _ = client.CreateBucket(t.Context(), &s3.CreateBucketInput{Bucket: aws.String(bucket)})
	store := S3Store{Client: client, Bucket: bucket, Owner: ""}
	if store.Owner == "" {
		store.Owner = os.Getenv("TEST_S3_OWNER") // MinIO ignores the owner header when empty
	}
	key := "leases/live/test-" + t.Name() + ".json"

	created, err := store.PutIfAbsent(t.Context(), key, []byte(`{"v":1}`), "application/json")
	if err != nil || !created {
		t.Fatalf("first PutIfAbsent = %v, %v", created, err)
	}
	created, err = store.PutIfAbsent(t.Context(), key, []byte(`{"v":2}`), "application/json")
	if err != nil || created {
		t.Fatalf("second PutIfAbsent must be refused, got %v, %v", created, err)
	}
	body, etag, found, err := store.Get(t.Context(), key)
	if err != nil || !found || string(body) != `{"v":1}` || etag == "" {
		t.Fatalf("Get = %q %q %v %v", body, etag, found, err)
	}
	replaced, err := store.PutIfMatch(t.Context(), key, []byte(`{"v":3}`), "application/json", `"stale-etag"`)
	if err != nil || replaced {
		t.Fatalf("PutIfMatch with stale ETag must be refused, got %v, %v", replaced, err)
	}
	replaced, err = store.PutIfMatch(t.Context(), key, []byte(`{"v":3}`), "application/json", etag)
	if err != nil || !replaced {
		t.Fatalf("PutIfMatch with current ETag = %v, %v", replaced, err)
	}
	if _, _, found, err := store.Get(t.Context(), "missing/key"); err != nil || found {
		t.Fatalf("missing key = %v, %v", found, err)
	}
}
