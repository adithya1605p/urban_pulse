package dynamo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	db "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type Client interface {
	GetItem(context.Context, *dynamodb.GetItemInput, ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	PutItem(context.Context, *dynamodb.PutItemInput, ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	Query(context.Context, *dynamodb.QueryInput, ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error)
	BatchGetItem(context.Context, *dynamodb.BatchGetItemInput, ...func(*dynamodb.Options)) (*dynamodb.BatchGetItemOutput, error)
	TransactWriteItems(context.Context, *dynamodb.TransactWriteItemsInput, ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error)
}

type item = map[string]db.AttributeValue

type key struct{ pk, sk string }

func (k key) item() item {
	return item{"PK": str(k.pk), "SK": str(k.sk)}
}

func itemKey(data item) key {
	return key{stringValue(data["PK"]), stringValue(data["SK"])}
}

const (
	timeFormat          = "20060102T150405.000000000Z"
	maxOriginalDuration = 24 * time.Hour
	transactionAttempts = 5
)

type Store struct {
	db              Client
	telemetry       string
	ops             string
	t0              time.Time
	catalogVersion  string
	stationBySensor map[string]string
}

var (
	_ ports.ReadingWriter    = (*Store)(nil)
	_ ports.HourReader       = (*Store)(nil)
	_ ports.HourlyRepository = (*Store)(nil)
)

func NewStore(client Client, telemetry, ops string, project *catalog.Project) (*Store, error) {
	if client == nil || telemetry == "" || project == nil || project.Snapshot == nil {
		return nil, errors.New("invalid DynamoDB store configuration")
	}
	store := &Store{
		db: client, telemetry: telemetry, ops: ops, t0: project.T0, catalogVersion: project.Snapshot.Version(),
		stationBySensor: make(map[string]string),
	}
	for _, station := range project.Stations {
		for _, reference := range station.References {
			store.stationBySensor[reference.SensorID] = station.ID
		}
	}
	return store, nil
}

func rawPartition(station, sensor string, metric domain.Metric, end time.Time) string {
	return fmt.Sprintf("RAW#LIVE#-#%s#%s#%s#%s", station, metric, sensor, end.UTC().Format("200601"))
}

func rawKey(reading domain.NormalizedReading) key {
	id := reading.Identity
	return key{rawPartition(reading.StationID, id.SensorID, id.Metric, id.PeriodEnd),
		timeKey(id.PeriodEnd) + "#" + timeKey(id.PeriodStart) + "#" + reading.ID}
}

func (s *Store) hourKey(window domain.DirtyHour) (key, bool) {
	station, exists := s.stationBySensor[window.SensorID]
	if !exists || window.Dataset != domain.DatasetLive || window.RunID != "" {
		return key{}, false
	}
	end := window.HourEnd().UTC()
	return key{fmt.Sprintf("HOUR#LIVE#-#%s#%s#%s", station, window.Metric, end.Format("200601")), timeKey(end)}, true
}

func (s *Store) dirtyKey(window domain.DirtyHour) key {
	return key{"WORK#PENDING", "HOUR#" + timeKey(window.HourEnd()) + "#" +
		s.stationBySensor[window.SensorID] + "#" + string(window.Metric)}
}

func timeKey(value time.Time) string     { return value.UTC().Format(timeFormat) }
func str(value string) db.AttributeValue { return &db.AttributeValueMemberS{Value: value} }
func num(value uint64) db.AttributeValue {
	return &db.AttributeValueMemberN{Value: strconv.FormatUint(value, 10)}
}
func boolean(value bool) db.AttributeValue { return &db.AttributeValueMemberBOOL{Value: value} }

func stringValue(value db.AttributeValue) string {
	if text, ok := value.(*db.AttributeValueMemberS); ok {
		return text.Value
	}
	return ""
}

func uintValue(value db.AttributeValue) uint64 {
	if number, ok := value.(*db.AttributeValueMemberN); ok {
		n, _ := strconv.ParseUint(number.Value, 10, 64)
		return n
	}
	return 0
}

func boolValue(value db.AttributeValue) bool {
	v, ok := value.(*db.AttributeValueMemberBOOL)
	return ok && v.Value
}

func encode(value any) (db.AttributeValue, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	// Leave space for keys and other attributes under the item size limit.
	if len(data) > 350*1024 {
		return nil, errors.New("DynamoDB document exceeds storage limit")
	}
	return &db.AttributeValueMemberB{Value: data}, nil
}

func decode(data db.AttributeValue, dst any) error {
	if binary, ok := data.(*db.AttributeValueMemberB); ok {
		return json.Unmarshal(binary.Value, dst)
	}
	return errors.New("DynamoDB document is missing")
}

type itemGetter interface {
	GetItem(context.Context, *dynamodb.GetItemInput, ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
}

func get(ctx context.Context, client itemGetter, table string, k key) (item, error) {
	result, err := client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(table), Key: k.item(), ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		return nil, err
	}
	return result.Item, nil
}

func retryableTransaction(err error) bool {
	var cancelled *db.TransactionCanceledException
	if !errors.As(err, &cancelled) {
		return false
	}
	for _, reason := range cancelled.CancellationReasons {
		switch aws.ToString(reason.Code) {
		case "ConditionalCheckFailed", "TransactionConflict":
			return true
		}
	}
	return false
}

func retryWait(ctx context.Context, attempt int) error {
	timer := time.NewTimer(time.Duration(20<<attempt) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
