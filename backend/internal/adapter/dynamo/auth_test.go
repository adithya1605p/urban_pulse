package dynamo

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/adapter/authtest"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	db "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

var authTableSeq atomic.Int64

// TestAuthStoreContractDynamoDBLocal runs the shared auth contract against
// a disposable DynamoDB Local, e.g.
// docker run --rm -p 127.0.0.1:8000:8000 amazon/dynamodb-local
// TEST_DYNAMODB_ENDPOINT=http://127.0.0.1:8000 go test ./internal/adapter/dynamo
func TestAuthStoreContractDynamoDBLocal(t *testing.T) {
	endpoint := os.Getenv("TEST_DYNAMODB_ENDPOINT")
	if endpoint == "" {
		t.Skip("set TEST_DYNAMODB_ENDPOINT to a disposable DynamoDB Local endpoint")
	}
	address, err := url.Parse(endpoint)
	if err != nil || address.Scheme != "http" || !net.ParseIP(address.Hostname()).IsLoopback() {
		t.Fatal("test requires a numeric loopback DynamoDB Local endpoint")
	}
	client := dynamodb.New(dynamodb.Options{
		BaseEndpoint: &endpoint, Region: "ap-south-1", Credentials: credentials.NewStaticCredentialsProvider("localtest", "localtest", ""),
	})
	authtest.Run(t, func(t *testing.T) ports.AuthStore {
		name := fmt.Sprintf("test-auth-%d-%d", time.Now().UnixNano(), authTableSeq.Add(1))
		_, err := client.CreateTable(t.Context(), &dynamodb.CreateTableInput{
			TableName: aws.String(name), BillingMode: db.BillingModePayPerRequest,
			AttributeDefinitions: []db.AttributeDefinition{
				{AttributeName: aws.String("PK"), AttributeType: db.ScalarAttributeTypeS},
				{AttributeName: aws.String("SK"), AttributeType: db.ScalarAttributeTypeS},
			},
			KeySchema: []db.KeySchemaElement{
				{AttributeName: aws.String("PK"), KeyType: db.KeyTypeHash},
				{AttributeName: aws.String("SK"), KeyType: db.KeyTypeRange},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = client.DeleteTable(context.Background(), &dynamodb.DeleteTableInput{TableName: aws.String(name)})
		})
		store, err := NewAuthStore(client, name)
		if err != nil {
			t.Fatal(err)
		}
		return store
	})
}

func TestNewAuthStoreRequiresTable(t *testing.T) {
	if _, err := NewAuthStore(nil, "t"); err == nil {
		t.Fatal("nil client must be rejected")
	}
	if _, err := NewAuthStore(&dynamodb.Client{}, ""); err == nil {
		t.Fatal("empty table must be rejected")
	}
}
