package cloud

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

// S3API is the subset of *s3.Client the store uses.
type S3API interface {
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

// S3Store implements Store with S3 conditional writes.
type S3Store struct {
	Client S3API
	Bucket string
	Owner  string // expected bucket owner account ID
}

const maxLeaseBytes = 64 * 1024

func preconditionFailed(err error) bool {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "PreconditionFailed", "ConditionalRequestConflict":
			return true
		}
	}
	return false
}

func notFound(err error) bool {
	var apiErr smithy.APIError
	return errors.As(err, &apiErr) && (apiErr.ErrorCode() == "NoSuchKey" || apiErr.ErrorCode() == "NotFound")
}

func (s S3Store) put(ctx context.Context, key string, body []byte, contentType string, condition func(*s3.PutObjectInput)) (bool, error) {
	input := &s3.PutObjectInput{
		Bucket: aws.String(s.Bucket), Key: aws.String(key), Body: bytes.NewReader(body),
		ContentType: aws.String(contentType), ContentLength: aws.Int64(int64(len(body))),
	}
	if s.Owner != "" {
		input.ExpectedBucketOwner = aws.String(s.Owner)
	}
	condition(input)
	_, err := s.Client.PutObject(ctx, input)
	if preconditionFailed(err) {
		return false, nil
	}
	return err == nil, err
}

func (s S3Store) PutIfAbsent(ctx context.Context, key string, body []byte, contentType string) (bool, error) {
	return s.put(ctx, key, body, contentType, func(input *s3.PutObjectInput) { input.IfNoneMatch = aws.String("*") })
}

func (s S3Store) PutIfMatch(ctx context.Context, key string, body []byte, contentType, etag string) (bool, error) {
	return s.put(ctx, key, body, contentType, func(input *s3.PutObjectInput) { input.IfMatch = aws.String(etag) })
}

func (s S3Store) Get(ctx context.Context, key string) ([]byte, string, bool, error) {
	input := &s3.GetObjectInput{Bucket: aws.String(s.Bucket), Key: aws.String(key)}
	if s.Owner != "" {
		input.ExpectedBucketOwner = aws.String(s.Owner)
	}
	out, err := s.Client.GetObject(ctx, input)
	if notFound(err) {
		return nil, "", false, nil
	}
	if err != nil {
		return nil, "", false, err
	}
	defer out.Body.Close()
	body, err := io.ReadAll(io.LimitReader(out.Body, maxLeaseBytes))
	if err != nil {
		return nil, "", false, err
	}
	return body, aws.ToString(out.ETag), true, nil
}
