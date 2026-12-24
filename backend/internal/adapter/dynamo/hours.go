package dynamo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	db "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func (s *Store) ReadHours(ctx context.Context, windows []domain.DirtyHour) ([]ports.HourRead, error) {
	if len(windows) > ports.MaxHourReads {
		return nil, ports.ErrInvalidLimit
	}
	results := make([]ports.HourRead, len(windows))
	requests := make([]item, 0, len(windows))
	indices := make(map[key][]int, len(windows))
	for i, window := range windows {
		k, ok := s.hourKey(window)
		if !ok {
			continue
		}
		if len(indices[k]) == 0 {
			requests = append(requests, k.item())
		}
		indices[k] = append(indices[k], i)
	}
	for offset := 0; offset < len(requests); offset += 100 {
		keys := requests[offset:min(offset+100, len(requests))]
		for attempt := 0; len(keys) != 0; attempt++ {
			if attempt >= transactionAttempts {
				return nil, errors.New("DynamoDB hourly read has unprocessed keys")
			}
			result, err := s.db.BatchGetItem(ctx, &dynamodb.BatchGetItemInput{
				RequestItems: map[string]db.KeysAndAttributes{s.telemetry: {
					Keys: keys, ConsistentRead: aws.Bool(true),
				}},
			})
			if err != nil {
				return nil, fmt.Errorf("read hourly projections: %w", err)
			}
			for _, data := range result.Responses[s.telemetry] {
				for _, i := range indices[itemKey(data)] {
					results[i], err = decodeHour(data, windows[i])
					if err != nil {
						return nil, err
					}
				}
			}
			keys = result.UnprocessedKeys[s.telemetry].Keys
			if len(keys) != 0 {
				if err := retryWait(ctx, attempt); err != nil {
					return nil, err
				}
			}
		}
	}
	return results, nil
}

func (s *Store) GetHour(ctx context.Context, window domain.DirtyHour) (domain.HourBucket, bool, error) {
	result, err := s.GetHourStatus(ctx, window)
	return result.Bucket, result.Found && !result.Dirty, err
}

func (s *Store) GetHourStatus(ctx context.Context, window domain.DirtyHour) (ports.HourRead, error) {
	k, ok := s.hourKey(window)
	if !ok {
		return ports.HourRead{}, nil
	}
	data, err := get(ctx, s.db, s.telemetry, k)
	if err != nil {
		return ports.HourRead{}, err
	}
	return decodeHour(data, window)
}

func decodeHour(data item, window domain.DirtyHour) (ports.HourRead, error) {
	if stringValue(data["sensorId"]) != window.SensorID {
		return ports.HourRead{}, nil
	}
	if boolValue(data["dirty"]) {
		return ports.HourRead{Dirty: true}, nil
	}
	var bucket domain.HourBucket
	if err := decode(data["document"], &bucket); err != nil {
		return ports.HourRead{}, err
	}
	bucket.Window.HourStart = bucket.Window.HourStart.UTC()
	window.HourStart = window.HourStart.UTC()
	if bucket.Window != window {
		return ports.HourRead{}, errors.New("DynamoDB hour identity mismatch")
	}
	return ports.HourRead{Bucket: bucket, Found: true}, nil
}

func (s *Store) ListDirty(ctx context.Context, limit int) ([]ports.DirtyWork, error) {
	if limit <= 0 || limit > 1000 || s.ops == "" {
		return nil, ports.ErrInvalidLimit
	}
	rows, err := s.db.Query(ctx, &dynamodb.QueryInput{
		TableName: aws.String(s.ops), ConsistentRead: aws.Bool(true), Limit: aws.Int32(int32(limit)),
		KeyConditionExpression: aws.String("PK = :pk AND SK BETWEEN :first AND :last"),
		ExpressionAttributeValues: item{
			":pk": str("WORK#PENDING"), ":first": str("HOUR#"),
			":last": str("HOUR#" + timeKey(time.Now()) + "~"),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("list dirty hours: %w", err)
	}
	work := make([]ports.DirtyWork, 0, len(rows.Items))
	for _, row := range rows.Items {
		var window domain.DirtyHour
		if err := decode(row["document"], &window); err != nil {
			return nil, err
		}
		k, ok := s.hourKey(window)
		if !ok {
			return nil, errors.New("dirty work requires the originating reference sensor")
		}
		data, err := get(ctx, s.db, s.telemetry, k)
		if err != nil {
			return nil, err
		}
		if boolValue(data["dirty"]) && stringValue(data["sensorId"]) == window.SensorID {
			work = append(work, ports.DirtyWork{Window: window, Generation: uintValue(data["generation"])})
		}
	}
	return work, nil
}

func (s *Store) ReadDirtyHour(ctx context.Context, work ports.DirtyWork, maxReadings int) (ports.HourSnapshot, bool, error) {
	k, ok := s.hourKey(work.Window)
	if !ok || maxReadings <= 0 || maxReadings > 10_000 {
		return ports.HourSnapshot{}, false, ports.ErrInvalidLimit
	}
	data, err := get(ctx, s.db, s.telemetry, k)
	if err != nil || !boolValue(data["dirty"]) || uintValue(data["generation"]) != work.Generation ||
		stringValue(data["sensorId"]) != work.Window.SensorID {
		return ports.HourSnapshot{}, false, err
	}
	readings, err := s.readOriginals(ctx, work.Window, maxReadings)
	if err != nil {
		return ports.HourSnapshot{}, false, err
	}
	return ports.HourSnapshot{Work: work, Readings: readings}, true, nil
}

func (s *Store) readOriginals(ctx context.Context, window domain.DirtyHour, maxReadings int) ([]domain.NormalizedReading, error) {
	start := window.HourStart.UTC()
	end := window.HourEnd().UTC()
	// Originals are keyed by their end. Include bounded cross-hour originals
	// so the existing aggregation policy can count them as excluded.
	lastEnd := end.Add(maxOriginalDuration)
	month := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	stationID := s.stationBySensor[window.SensorID]
	var readings []domain.NormalizedReading
	examined := 0
	for ; !month.After(lastEnd); month = month.AddDate(0, 1, 0) {
		input := &dynamodb.QueryInput{
			TableName: aws.String(s.telemetry), ConsistentRead: aws.Bool(true),
			KeyConditionExpression: aws.String("PK = :pk AND SK BETWEEN :first AND :last"),
			ExpressionAttributeValues: item{
				":pk":    str(rawPartition(stationID, window.SensorID, window.Metric, month)),
				":first": str(timeKey(start) + "~"), ":last": str(timeKey(lastEnd) + "~"),
			},
		}
		for {
			input.Limit = aws.Int32(int32(min(100, maxReadings+1-examined)))
			page, err := s.db.Query(ctx, input)
			if err != nil {
				return nil, fmt.Errorf("query original sensor readings: %w", err)
			}
			examined += len(page.Items)
			if examined > maxReadings {
				return nil, ports.ErrInvalidLimit
			}
			for _, row := range page.Items {
				var stored ports.StoredReading
				if err := decode(row["document"], &stored); err != nil {
					return nil, err
				}
				if stored.Reading.Identity.PeriodStart.Before(end) {
					readings = append(readings, stored.Reading)
				}
			}
			if len(page.LastEvaluatedKey) == 0 {
				break
			}
			input.ExclusiveStartKey = page.LastEvaluatedKey
		}
	}
	return readings, nil
}

func (s *Store) CommitHour(ctx context.Context, work ports.DirtyWork, bucket domain.HourBucket) (bool, error) {
	k, ok := s.hourKey(work.Window)
	if !ok || s.ops == "" || bucket.Window != work.Window || bucket.InputFingerprint == "" ||
		bucket.ComputedAt.Before(work.Window.HourEnd()) {
		return false, ports.ErrInvalidReading
	}
	document, err := encode(bucket)
	if err != nil {
		return false, err
	}
	_, err = s.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: []db.TransactWriteItem{
		{Update: &db.Update{
			TableName: aws.String(s.telemetry), Key: k.item(),
			ConditionExpression: aws.String("generation = :expected AND dirty = :dirty AND sensorId = :sensor"),
			UpdateExpression:    aws.String("SET dirty = :clean, document = :document"),
			ExpressionAttributeValues: item{
				":expected": num(work.Generation), ":dirty": boolean(true), ":clean": boolean(false),
				":sensor": str(work.Window.SensorID), ":document": document,
			},
		}},
		{Delete: &db.Delete{TableName: aws.String(s.ops), Key: s.dirtyKey(work.Window).item()}},
	}})
	if retryableTransaction(err) {
		return false, nil
	}
	return err == nil, err
}

// Check confirms the runtime role can perform the same strongly consistent
// read used by the public routes, including before the first observation.
func (s *Store) Check(ctx context.Context) error {
	result, err := s.db.BatchGetItem(ctx, &dynamodb.BatchGetItemInput{
		RequestItems: map[string]db.KeysAndAttributes{s.telemetry: {
			Keys: []item{{"PK": str("HOUR#LIVE#-#readiness"), "SK": str("READINESS")}}, ConsistentRead: aws.Bool(true),
		}},
	})
	if err == nil && len(result.UnprocessedKeys[s.telemetry].Keys) != 0 {
		return errors.New("DynamoDB readiness read was not processed")
	}
	return err
}
