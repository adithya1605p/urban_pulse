package dynamo

import (
	"context"
	"fmt"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	db "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func (s *Store) Upsert(ctx context.Context, reading domain.NormalizedReading, committedAt time.Time) (ports.UpsertResult, error) {
	if s.ops == "" || reading.Identity.Dataset != domain.DatasetLive || reading.StationID == "" ||
		reading.CatalogVersion != s.catalogVersion || reading.Identity.PeriodStart.Before(s.t0) ||
		reading.Identity.PeriodEnd.Sub(reading.Identity.PeriodStart) > maxOriginalDuration {
		return ports.UpsertResult{}, ports.ErrInvalidReading
	}
	if err := ports.ValidateCanonicalReading(reading, committedAt); err != nil {
		return ports.UpsertResult{}, err
	}
	var windows []domain.DirtyHour
	if _, isReference := s.stationBySensor[reading.Identity.SensorID]; isReference {
		var err error
		windows, err = domain.DirtyHours(reading.Identity, 25)
		if err != nil {
			return ports.UpsertResult{}, err
		}
	}
	primary := rawKey(reading)
	for attempt := 0; attempt < transactionAttempts; attempt++ {
		data, err := get(ctx, s.db, s.telemetry, primary)
		if err != nil {
			return ports.UpsertResult{}, fmt.Errorf("get canonical reading: %w", err)
		}
		var current *ports.StoredReading
		if len(data) > 0 {
			current = new(ports.StoredReading)
			if err := decode(data["document"], current); err != nil {
				return ports.UpsertResult{}, err
			}
		}
		next, outcome, err := ports.ReadingUpdate(current, reading, committedAt)
		if next == nil || err != nil {
			return outcome, err
		}
		dirty := windows
		if outcome.Status == ports.UpsertDuplicate {
			dirty = nil
		}
		err = s.writeReading(ctx, primary, uintValue(data["version"]), *next, dirty, outcome.Status != ports.UpsertDuplicate)
		if err == nil {
			outcome.DirtyCount = len(dirty)
			return outcome, nil
		}
		if !retryableTransaction(err) {
			return ports.UpsertResult{}, fmt.Errorf("store canonical reading: %w", err)
		}
		if err := retryWait(ctx, attempt); err != nil {
			return ports.UpsertResult{}, err
		}
	}
	return ports.UpsertResult{}, fmt.Errorf("canonical reading remained busy")
}

func (s *Store) writeReading(ctx context.Context, primary key, version uint64, reading ports.StoredReading, windows []domain.DirtyHour, revision bool) error {
	if version == ^uint64(0) {
		return ports.ErrSequenceLimit
	}
	document, err := encode(reading)
	if err != nil {
		return err
	}
	raw := primary.item()
	raw["version"], raw["document"] = num(version+1), document
	put := &db.Put{TableName: aws.String(s.telemetry), Item: raw, ConditionExpression: aws.String("attribute_not_exists(PK)")}
	if version != 0 {
		put.ConditionExpression = aws.String("#version = :version")
		put.ExpressionAttributeNames = map[string]string{"#version": "version"}
		put.ExpressionAttributeValues = item{":version": num(version)}
	}
	changes := []db.TransactWriteItem{{Put: put}}
	if revision {
		revisionKey := key{"REV#LIVE#" + reading.Reading.ID, fmt.Sprintf("%019d", reading.Reading.Revision)}
		revisionItem := revisionKey.item()
		revisionItem["document"] = document
		changes = append(changes, db.TransactWriteItem{Put: &db.Put{
			TableName: aws.String(s.telemetry), Item: revisionItem, ConditionExpression: aws.String("attribute_not_exists(PK)"),
		}})
	}
	for _, window := range windows {
		hour, _ := s.hourKey(window)
		work := s.dirtyKey(window).item()
		work["document"], err = encode(window)
		if err != nil {
			return err
		}
		changes = append(changes, db.TransactWriteItem{Update: &db.Update{
			TableName: aws.String(s.telemetry), Key: hour.item(),
			UpdateExpression:          aws.String("SET dirty = :dirty, sensorId = :sensor ADD generation :increment"),
			ExpressionAttributeValues: item{":dirty": boolean(true), ":sensor": str(window.SensorID), ":increment": num(1)},
		}}, db.TransactWriteItem{Put: &db.Put{TableName: aws.String(s.ops), Item: work}})
	}
	_, err = s.db.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: changes})
	return err
}
