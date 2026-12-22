package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
)

type ObjectClient interface {
	GetObject(context.Context, *awss3.GetObjectInput, ...func(*awss3.Options)) (*awss3.GetObjectOutput, error)
}

type ArchiveReader struct {
	client   ObjectClient
	bucket   string
	owner    string
	maxBytes int64
}

var _ ports.ArchiveReader = (*ArchiveReader)(nil)

func NewArchiveReader(client ObjectClient, bucket, owner string, maxBytes int64) (*ArchiveReader, error) {
	if client == nil || bucket == "" || len(owner) != 12 ||
		strings.Trim(owner, "0123456789") != "" || maxBytes <= 0 {
		return nil, errors.New("invalid S3 archive reader configuration")
	}
	return &ArchiveReader{client: client, bucket: bucket, owner: owner, maxBytes: maxBytes}, nil
}

func (r *ArchiveReader) OpenArchive(ctx context.Context, object ports.ArchiveObject) (io.ReadCloser, error) {
	if object.Bucket != r.bucket || object.Key == "" || object.Size <= 0 || object.Size > r.maxBytes ||
		!validETag(object.ETag) {
		return nil, errors.New("invalid archive object identity")
	}
	match := "\"" + object.ETag + "\""
	input := &awss3.GetObjectInput{
		Bucket: &object.Bucket, Key: &object.Key, ExpectedBucketOwner: &r.owner, IfMatch: &match,
	}
	if object.VersionID != "" {
		input.VersionId = &object.VersionID
	}
	output, err := r.client.GetObject(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("read S3 archive: %w", err)
	}
	if output == nil || output.Body == nil {
		return nil, errors.New("S3 archive body is missing")
	}
	if aws.ToInt64(output.ContentLength) != object.Size ||
		strings.Trim(aws.ToString(output.ETag), "\"") != object.ETag ||
		(object.VersionID != "" && aws.ToString(output.VersionId) != object.VersionID) {
		_ = output.Body.Close()
		return nil, errors.New("S3 archive does not match event identity")
	}
	return output.Body, nil
}

func validETag(value string) bool {
	return value != "" && len(value) <= 128 && !strings.ContainsFunc(value, func(r rune) bool {
		return r < 0x21 || r > 0x7e || r == '"' || r == '*' || r == ',' || r == '\\'
	})
}
