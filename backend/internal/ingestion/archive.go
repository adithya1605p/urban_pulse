package ingestion

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	wire "github.com/adithya1605p/urban_pulse/internal/contracts/ingestion"
)

var (
	ErrCompressedLimit   = errors.New("compressed archive limit exceeded")
	ErrDecompressedLimit = errors.New("decompressed archive limit exceeded")
	ErrInvalidGzip       = errors.New("invalid gzip archive")
	ErrInvalidLimits     = errors.New("invalid archive limits")
)

type ArchiveLimits struct {
	MaxCompressedBytes   int64
	MaxDecompressedBytes int64
}

type DecodedArchive struct {
	Batch wire.Batch

	CompressedSHA256 string
	ContentSHA256    string

	CompressedBytes   int64
	DecompressedBytes int64
}

type ArchiveDecoder struct {
	limits  ArchiveLimits
	decoder *wire.Decoder
}

func NewArchiveDecoder(
	limits ArchiveLimits,
) (*ArchiveDecoder, error) {

	maxInt := int64(^uint(0) >> 1)

	if limits.MaxCompressedBytes <= 0 ||
		limits.MaxDecompressedBytes <= 0 ||
		limits.MaxCompressedBytes >= maxInt ||
		limits.MaxDecompressedBytes >= maxInt {

		return nil, ErrInvalidLimits
	}

	decoder, err := wire.NewDecoder(
		int(limits.MaxDecompressedBytes),
	)

	if err != nil {
		return nil, err
	}

	return &ArchiveDecoder{
		limits:  limits,
		decoder: decoder,
	}, nil
}

func (d *ArchiveDecoder) Decode(
	ctx context.Context,
	source io.Reader,
) (DecodedArchive, error) {

	if source == nil {
		return DecodedArchive{}, ErrInvalidGzip
	}

	if err := ctx.Err(); err != nil {
		return DecodedArchive{}, err
	}

	compressed, err := io.ReadAll(
		io.LimitReader(
			&contextReader{
				ctx:    ctx,
				reader: source,
			},
			d.limits.MaxCompressedBytes+1,
		),
	)

	if err != nil {
		return DecodedArchive{}, fmt.Errorf(
			"read compressed archive: %w",
			err,
		)
	}

	if int64(len(compressed)) >
		d.limits.MaxCompressedBytes {

		return DecodedArchive{}, ErrCompressedLimit
	}

	compressedReader := bytes.NewReader(compressed)

	gzipReader, err := gzip.NewReader(compressedReader)

	if err != nil {
		return DecodedArchive{}, ErrInvalidGzip
	}

	defer gzipReader.Close()

	gzipReader.Multistream(false)

	decompressed, err := io.ReadAll(
		io.LimitReader(
			&contextReader{
				ctx:    ctx,
				reader: gzipReader,
			},
			d.limits.MaxDecompressedBytes+1,
		),
	)

	if err != nil {

		if ctx.Err() != nil {
			return DecodedArchive{}, ctx.Err()
		}

		return DecodedArchive{}, ErrInvalidGzip
	}

	if int64(len(decompressed)) >
		d.limits.MaxDecompressedBytes {

		return DecodedArchive{}, ErrDecompressedLimit
	}

	if compressedReader.Len() != 0 {
		return DecodedArchive{}, ErrInvalidGzip
	}

	batch, err := d.decoder.Decode(decompressed)

	if err != nil {
		return DecodedArchive{}, err
	}

	if err := ctx.Err(); err != nil {
		return DecodedArchive{}, err
	}

	compressedHash := sha256.Sum256(compressed)
	contentHash := sha256.Sum256(decompressed)

	return DecodedArchive{
		Batch: batch,

		CompressedSHA256: hex.EncodeToString(compressedHash[:]),

		ContentSHA256: hex.EncodeToString(contentHash[:]),

		CompressedBytes: int64(len(compressed)),

		DecompressedBytes: int64(len(decompressed)),
	}, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(
	buffer []byte,
) (int, error) {

	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.reader.Read(buffer)
}
