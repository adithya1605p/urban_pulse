package dynamo

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	db "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// AuthClient is the DynamoDB surface the auth store needs. *dynamodb.Client
// satisfies it.
type AuthClient interface {
	GetItem(context.Context, *dynamodb.GetItemInput, ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error)
	PutItem(context.Context, *dynamodb.PutItemInput, ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error)
	UpdateItem(context.Context, *dynamodb.UpdateItemInput, ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error)
	DeleteItem(context.Context, *dynamodb.DeleteItemInput, ...func(*dynamodb.Options)) (*dynamodb.DeleteItemOutput, error)
	Query(context.Context, *dynamodb.QueryInput, ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error)
	TransactWriteItems(context.Context, *dynamodb.TransactWriteItemsInput, ...func(*dynamodb.Options)) (*dynamodb.TransactWriteItemsOutput, error)
}

// AuthStore maps ports.AuthStore onto the dedicated auth table. Items:
//
//	USER#<id>          / PROFILE      full user including the password hash
//	USERNAME#<name>    / RESERVATION  userId; makes usernames unique
//	USERS              / <id>         safe listing pointer, never a hash
//	SESSION#<digest>   / META         session; ttlEpoch for table TTL
//	LOGINRATE#<key>    / WINDOW       failure counter; ttlEpoch for table TTL
//	AUTH_AUDIT#YYYYMM  / <time>#<id>  restricted audit events
//
// Every read is strongly consistent. Enable DynamoDB TTL on ttlEpoch.
type AuthStore struct {
	db    AuthClient
	table string
}

var _ ports.AuthStore = (*AuthStore)(nil)

const (
	authTimeLayout     = time.RFC3339Nano
	maxListUsers       = 1000
	sessionTTLGrace    = 24 * time.Hour
	loginWindowGrace   = time.Hour
	loginRecordRetries = 8
)

func NewAuthStore(client AuthClient, table string) (*AuthStore, error) {
	if client == nil || table == "" {
		return nil, errors.New("auth store requires a client and table")
	}
	return &AuthStore{db: client, table: table}, nil
}

func userKey(id string) key           { return key{"USER#" + id, "PROFILE"} }
func usernameKey(name string) key     { return key{"USERNAME#" + name, "RESERVATION"} }
func userPointerKey(id string) key    { return key{"USERS", id} }
func sessionKey(digest string) key    { return key{"SESSION#" + digest, "META"} }
func loginWindowKey(name string) key  { return key{"LOGINRATE#" + name, "WINDOW"} }
func authTime(value time.Time) string { return value.UTC().Format(authTimeLayout) }
func signed(value int64) db.AttributeValue {
	return &db.AttributeValueMemberN{Value: strconv.FormatInt(value, 10)}
}

func intValue(value db.AttributeValue) (int64, error) {
	number, ok := value.(*db.AttributeValueMemberN)
	if !ok {
		return 0, errors.New("number attribute is missing")
	}
	return strconv.ParseInt(number.Value, 10, 64)
}

func timeValue(value db.AttributeValue) (time.Time, error) {
	text := stringValue(value)
	if text == "" {
		return time.Time{}, errors.New("time attribute is missing")
	}
	return time.Parse(authTimeLayout, text)
}

func (s *AuthStore) with(k key, attrs item) item {
	out := k.item()
	for name, value := range attrs {
		out[name] = value
	}
	return out
}

// safeUserAttributes are shared by the profile and the listing pointer.
func safeUserAttributes(user domain.User) item {
	attrs := item{
		"userId": str(user.ID), "username": str(user.Username), "role": str(string(user.Role)),
		"active": boolean(user.Active), "authVersion": signed(user.AuthVersion),
		"createdAt": str(authTime(user.CreatedAt)), "updatedAt": str(authTime(user.UpdatedAt)),
	}
	if user.AssignedWardID != "" {
		attrs["assignedWardId"] = str(user.AssignedWardID)
	}
	return attrs
}

func decodeUser(data item) (domain.User, error) {
	version, err := intValue(data["authVersion"])
	if err != nil {
		return domain.User{}, err
	}
	created, err := timeValue(data["createdAt"])
	if err != nil {
		return domain.User{}, err
	}
	updated, err := timeValue(data["updatedAt"])
	if err != nil {
		return domain.User{}, err
	}
	return domain.User{
		ID: stringValue(data["userId"]), Username: stringValue(data["username"]),
		PasswordHash: stringValue(data["passwordHash"]), Role: domain.Role(stringValue(data["role"])),
		AssignedWardID: stringValue(data["assignedWardId"]), Active: boolValue(data["active"]),
		AuthVersion: version, CreatedAt: created, UpdatedAt: updated,
	}, nil
}

func (s *AuthStore) CreateUser(ctx context.Context, user domain.User) error {
	if err := user.Validate(); err != nil {
		return err
	}
	profile := safeUserAttributes(user)
	profile["passwordHash"] = str(user.PasswordHash)
	notExists := aws.String("attribute_not_exists(PK)")
	input := &dynamodb.TransactWriteItemsInput{TransactItems: []db.TransactWriteItem{
		{Put: &db.Put{TableName: aws.String(s.table), Item: s.with(userKey(user.ID), profile), ConditionExpression: notExists}},
		{Put: &db.Put{TableName: aws.String(s.table), ConditionExpression: notExists,
			Item: s.with(usernameKey(user.Username), item{"userId": str(user.ID)})}},
		{Put: &db.Put{TableName: aws.String(s.table), ConditionExpression: notExists,
			Item: s.with(userPointerKey(user.ID), safeUserAttributes(user))}},
	}}
	for attempt := 0; ; attempt++ {
		_, err := s.db.TransactWriteItems(ctx, input)
		if err == nil {
			return nil
		}
		var cancelled *db.TransactionCanceledException
		if !errors.As(err, &cancelled) {
			return err
		}
		conflict := false
		for index, reason := range cancelled.CancellationReasons {
			switch aws.ToString(reason.Code) {
			case "ConditionalCheckFailed":
				if index == 1 {
					return ports.ErrUsernameTaken
				}
				return ports.ErrAccountExists
			case "TransactionConflict":
				conflict = true
			}
		}
		if !conflict || attempt+1 >= transactionAttempts {
			return err
		}
		if err := retryWait(ctx, attempt); err != nil {
			return err
		}
	}
}

func (s *AuthStore) UserByID(ctx context.Context, id string) (domain.User, error) {
	data, err := get(ctx, s.db, s.table, userKey(id))
	if err != nil {
		return domain.User{}, err
	}
	if data == nil {
		return domain.User{}, ports.ErrAccountNotFound
	}
	user, err := decodeUser(data)
	if err != nil {
		return domain.User{}, fmt.Errorf("decode user: %w", err)
	}
	return user, nil
}

func (s *AuthStore) UserByUsername(ctx context.Context, normalized string) (domain.User, error) {
	data, err := get(ctx, s.db, s.table, usernameKey(normalized))
	if err != nil {
		return domain.User{}, err
	}
	id := stringValue(data["userId"])
	if id == "" {
		return domain.User{}, ports.ErrAccountNotFound
	}
	return s.UserByID(ctx, id)
}

func (s *AuthStore) ListUsers(ctx context.Context, limit int) ([]domain.User, error) {
	if limit < 1 || limit > maxListUsers {
		return nil, ports.ErrInvalidLimit
	}
	users := make([]domain.User, 0, min(limit, 64))
	var start item
	for len(users) < limit {
		result, err := s.db.Query(ctx, &dynamodb.QueryInput{
			TableName: aws.String(s.table), KeyConditionExpression: aws.String("PK = :pk"),
			ExpressionAttributeValues: item{":pk": str("USERS")}, ConsistentRead: aws.Bool(true),
			Limit: aws.Int32(int32(limit - len(users))), ExclusiveStartKey: start,
		})
		if err != nil {
			return nil, err
		}
		for _, data := range result.Items {
			user, err := decodeUser(data)
			if err != nil {
				return nil, fmt.Errorf("decode user pointer: %w", err)
			}
			user.PasswordHash = ""
			users = append(users, user)
		}
		if len(result.LastEvaluatedKey) == 0 {
			break
		}
		start = result.LastEvaluatedKey
	}
	return users, nil
}

func (s *AuthStore) CreateSession(ctx context.Context, session domain.Session) error {
	if err := session.Validate(); err != nil {
		return err
	}
	attrs := item{
		"userId": str(session.UserID), "authVersion": signed(session.AuthVersion), "csrfToken": str(session.CSRFToken),
		"createdAt": str(authTime(session.CreatedAt)), "expiresAt": str(authTime(session.ExpiresAt)),
		"ttlEpoch": signed(session.ExpiresAt.Add(sessionTTLGrace).Unix()),
	}
	if session.RevokedAt != nil {
		attrs["revokedAt"] = str(authTime(*session.RevokedAt))
	}
	_, err := s.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(s.table), Item: s.with(sessionKey(session.Digest), attrs),
		ConditionExpression: aws.String("attribute_not_exists(PK)"),
	})
	if conditionFailed(err) {
		return ports.ErrSessionExists
	}
	return err
}

func (s *AuthStore) SessionByDigest(ctx context.Context, digest string) (domain.Session, error) {
	data, err := get(ctx, s.db, s.table, sessionKey(digest))
	if err != nil {
		return domain.Session{}, err
	}
	if data == nil {
		return domain.Session{}, ports.ErrSessionNotFound
	}
	version, err := intValue(data["authVersion"])
	if err != nil {
		return domain.Session{}, fmt.Errorf("decode session: %w", err)
	}
	created, err := timeValue(data["createdAt"])
	if err != nil {
		return domain.Session{}, fmt.Errorf("decode session: %w", err)
	}
	expires, err := timeValue(data["expiresAt"])
	if err != nil {
		return domain.Session{}, fmt.Errorf("decode session: %w", err)
	}
	session := domain.Session{Digest: digest, UserID: stringValue(data["userId"]), AuthVersion: version,
		CSRFToken: stringValue(data["csrfToken"]), CreatedAt: created, ExpiresAt: expires}
	if _, ok := data["revokedAt"]; ok {
		revoked, err := timeValue(data["revokedAt"])
		if err != nil {
			return domain.Session{}, fmt.Errorf("decode session: %w", err)
		}
		session.RevokedAt = &revoked
	}
	return session, nil
}

func (s *AuthStore) RevokeSession(ctx context.Context, digest string, at time.Time) error {
	_, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(s.table), Key: sessionKey(digest).item(),
		UpdateExpression:          aws.String("SET revokedAt = :at"),
		ConditionExpression:       aws.String("attribute_exists(PK) AND attribute_not_exists(revokedAt)"),
		ExpressionAttributeValues: item{":at": str(authTime(at))},
	})
	if conditionFailed(err) {
		return nil // missing or already revoked: idempotent
	}
	return err
}

func decodeWindow(data item) (ports.LoginWindow, error) {
	failures, err := intValue(data["failures"])
	if err != nil {
		return ports.LoginWindow{}, err
	}
	endsAt, err := intValue(data["endsAtNanos"])
	if err != nil {
		return ports.LoginWindow{}, err
	}
	return ports.LoginWindow{Failures: int(failures), EndsAt: time.Unix(0, endsAt).UTC()}, nil
}

func (s *AuthStore) LoginWindow(ctx context.Context, name string, now time.Time) (ports.LoginWindow, error) {
	data, err := get(ctx, s.db, s.table, loginWindowKey(name))
	if err != nil || data == nil {
		return ports.LoginWindow{}, err
	}
	window, err := decodeWindow(data)
	if err != nil {
		return ports.LoginWindow{}, fmt.Errorf("decode login window: %w", err)
	}
	if !now.Before(window.EndsAt) {
		return ports.LoginWindow{}, nil
	}
	return window, nil
}

// RecordLoginFailure atomically increments a live window, or replaces a
// missing or expired one. Two conditional writes race safely: whichever
// loses retries against the winner's state.
func (s *AuthStore) RecordLoginFailure(ctx context.Context, name string, now time.Time, length time.Duration) (ports.LoginWindow, error) {
	if length <= 0 {
		return ports.LoginWindow{}, ports.ErrInvalidLimit
	}
	k := loginWindowKey(name)
	nowNanos := signed(now.UnixNano())
	for attempt := 0; attempt < loginRecordRetries; attempt++ {
		result, err := s.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
			TableName: aws.String(s.table), Key: k.item(),
			UpdateExpression:          aws.String("ADD failures :one"),
			ConditionExpression:       aws.String("attribute_exists(PK) AND endsAtNanos > :now"),
			ExpressionAttributeValues: item{":one": signed(1), ":now": nowNanos},
			ReturnValues:              db.ReturnValueAllNew,
		})
		if err == nil {
			return decodeWindow(result.Attributes)
		}
		if !conditionFailed(err) {
			return ports.LoginWindow{}, err
		}
		endsAt := now.Add(length)
		_, err = s.db.PutItem(ctx, &dynamodb.PutItemInput{
			TableName: aws.String(s.table),
			Item: s.with(k, item{"failures": signed(1), "endsAtNanos": signed(endsAt.UnixNano()),
				"ttlEpoch": signed(endsAt.Add(loginWindowGrace).Unix())}),
			ConditionExpression:       aws.String("attribute_not_exists(PK) OR endsAtNanos <= :now"),
			ExpressionAttributeValues: item{":now": nowNanos},
		})
		if err == nil {
			return ports.LoginWindow{Failures: 1, EndsAt: endsAt.UTC()}, nil
		}
		if !conditionFailed(err) {
			return ports.LoginWindow{}, err
		}
	}
	return ports.LoginWindow{}, errors.New("login window contention did not settle")
}

func (s *AuthStore) ClearLoginFailures(ctx context.Context, name string) error {
	_, err := s.db.DeleteItem(ctx, &dynamodb.DeleteItemInput{TableName: aws.String(s.table), Key: loginWindowKey(name).item()})
	return err
}

func (s *AuthStore) AppendAuthAudit(ctx context.Context, event domain.AuthAuditEvent) error {
	if event.ID == "" || event.Kind == "" || event.OccurredAt.IsZero() {
		return errors.New("invalid auth audit event")
	}
	at := event.OccurredAt.UTC()
	attrs := item{"eventId": str(event.ID), "kind": str(string(event.Kind)), "occurredAt": str(authTime(at))}
	if event.ActorID != "" {
		attrs["actorId"] = str(event.ActorID)
	}
	if event.SubjectID != "" {
		attrs["subjectId"] = str(event.SubjectID)
	}
	_, err := s.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(s.table), Item: s.with(key{"AUTH_AUDIT#" + at.Format("200601"), timeKey(at) + "#" + event.ID}, attrs),
		ConditionExpression: aws.String("attribute_not_exists(PK)"),
	})
	if conditionFailed(err) {
		return nil // the same event was already recorded
	}
	return err
}

func conditionFailed(err error) bool {
	var failed *db.ConditionalCheckFailedException
	return errors.As(err, &failed)
}
