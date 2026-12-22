package dynamo

import (
	"context"
	"errors"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	db "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

var _ ports.BatchLedger = (*Store)(nil)

func batchKey(id string) key { return key{"BATCH#" + id, "META"} }

func (s *Store) Claim(ctx context.Context, descriptor ports.BatchDescriptor, now time.Time, lease time.Duration) (ports.BatchClaim, error) {
	k := batchKey(descriptor.BatchID)
	for attempt := 0; attempt < transactionAttempts; attempt++ {
		entry, version, err := s.loadBatch(ctx, k)
		if err != nil {
			return ports.BatchClaim{}, err
		}
		claim, err := ports.NextBatchClaim(entry, descriptor, now, lease)
		if err != nil || claim.Status != ports.ClaimAcquired {
			return claim, err
		}
		saved, err := s.saveBatch(ctx, k, version, claim.Entry)
		if err != nil || saved {
			return claim, err
		}
		if err := retryWait(ctx, attempt); err != nil {
			return ports.BatchClaim{}, err
		}
	}
	return ports.BatchClaim{}, ports.ErrBatchClaimLost
}

func (s *Store) MarkReadingsStored(ctx context.Context, batchID string, token uint64, summary ports.BatchSummary, now time.Time) error {
	return s.updateBatch(ctx, batchID, token, &summary, now)
}

func (s *Store) Release(ctx context.Context, batchID string, token uint64, now time.Time) error {
	return s.updateBatch(ctx, batchID, token, nil, now)
}

func (s *Store) GetBatch(ctx context.Context, batchID string) (ports.BatchEntry, bool, error) {
	entry, version, err := s.loadBatch(ctx, batchKey(batchID))
	return entry, version != 0, err
}

func (s *Store) updateBatch(ctx context.Context, batchID string, token uint64, summary *ports.BatchSummary, now time.Time) error {
	k := batchKey(batchID)
	entry, version, err := s.loadBatch(ctx, k)
	if err != nil {
		return err
	}
	next, err := ports.NextBatchStage(entry, token, summary, now)
	if err != nil {
		return err
	}
	saved, err := s.saveBatch(ctx, k, version, next)
	if err == nil && !saved {
		return ports.ErrBatchClaimLost
	}
	return err
}

func (s *Store) loadBatch(ctx context.Context, k key) (ports.BatchEntry, uint64, error) {
	if s.ops == "" {
		return ports.BatchEntry{}, 0, errors.New("DynamoDB operations table is unavailable")
	}
	data, err := get(ctx, s.db, s.ops, k)
	if err != nil || len(data) == 0 {
		return ports.BatchEntry{}, 0, err
	}
	var entry ports.BatchEntry
	if err := decode(data["document"], &entry); err != nil {
		return ports.BatchEntry{}, 0, err
	}
	version := uintValue(data["version"])
	if version == 0 {
		return ports.BatchEntry{}, 0, errors.New("invalid batch storage version")
	}
	return entry, version, nil
}

func (s *Store) saveBatch(ctx context.Context, k key, version uint64, entry ports.BatchEntry) (bool, error) {
	if version == ^uint64(0) {
		return false, ports.ErrSequenceLimit
	}
	document, err := encode(entry)
	if err != nil {
		return false, err
	}
	data := k.item()
	data["version"], data["document"] = num(version+1), document
	input := &dynamodb.PutItemInput{
		TableName: aws.String(s.ops), Item: data, ConditionExpression: aws.String("attribute_not_exists(PK)"),
	}
	if version != 0 {
		input.ConditionExpression = aws.String("#version = :version")
		input.ExpressionAttributeNames = map[string]string{"#version": "version"}
		input.ExpressionAttributeValues = item{":version": num(version)}
	}
	_, err = s.db.PutItem(ctx, input)
	var conflict *db.ConditionalCheckFailedException
	if errors.As(err, &conflict) {
		return false, nil
	}
	return err == nil, err
}
