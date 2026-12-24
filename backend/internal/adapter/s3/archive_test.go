package s3

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
)

type getObjectFunc func(*awss3.GetObjectInput) *awss3.GetObjectOutput

func (f getObjectFunc) GetObject(_ context.Context, input *awss3.GetObjectInput, _ ...func(*awss3.Options)) (*awss3.GetObjectOutput, error) {
	return f(input), nil
}

type closeTracker struct {
	io.Reader
	closed bool
}

func (t *closeTracker) Close() error { t.closed = true; return nil }

func TestOpenArchivePinsObjectAndRejectsChangedResponse(t *testing.T) {
	object := ports.ArchiveObject{Bucket: "fictional-archive", Key: "raw/live/a.json.gz", VersionID: "test-version", ETag: "fixture", Size: 7}
	body := &closeTracker{Reader: strings.NewReader("archive")}
	version := object.VersionID
	client := getObjectFunc(func(input *awss3.GetObjectInput) *awss3.GetObjectOutput {
		if aws.ToString(input.IfMatch) != `"fixture"` || aws.ToString(input.ExpectedBucketOwner) != "123456789012" ||
			aws.ToString(input.VersionId) != object.VersionID || aws.ToString(input.Key) != object.Key {
			t.Fatalf("unbound archive request: %+v", input)
		}
		return &awss3.GetObjectOutput{
			Body: body, ETag: aws.String(`"fixture"`), VersionId: aws.String(version), ContentLength: aws.Int64(7),
		}
	})
	reader, err := NewArchiveReader(client, object.Bucket, "123456789012", 32)
	if err != nil {
		t.Fatal(err)
	}
	read, err := reader.OpenArchive(context.Background(), object)
	if err != nil || read != body {
		t.Fatalf("matching archive unavailable: %v", err)
	}
	version = "different-version"
	read, err = reader.OpenArchive(context.Background(), object)
	if err == nil || read != nil || !body.closed {
		t.Fatal("mismatching archive body must close and fail")
	}
}
