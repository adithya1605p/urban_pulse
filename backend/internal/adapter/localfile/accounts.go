// Package localfile persists APP_ENV=local accounts between restarts. The
// file holds Argon2id hashes, never plaintext, and belongs under the
// Git-ignored .local/ directory. It is not a production store.
package localfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/domain"
)

const accountsSchemaVersion = "1"

// maxAccountsFileBytes bounds what the API reads at startup.
const maxAccountsFileBytes = 1 << 20

type accountsFile struct {
	SchemaVersion string        `json:"schemaVersion"`
	Users         []userRecord  `json:"users"`
	Audit         []auditRecord `json:"audit"`
}

type userRecord struct {
	ID             string    `json:"id"`
	Username       string    `json:"username"`
	PasswordHash   string    `json:"passwordHash"`
	Role           string    `json:"role"`
	AssignedWardID string    `json:"assignedWardId,omitempty"`
	Active         bool      `json:"active"`
	AuthVersion    int64     `json:"authVersion"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type auditRecord struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	ActorID    string    `json:"actorId"`
	SubjectID  string    `json:"subjectId"`
	OccurredAt time.Time `json:"occurredAt"`
}

// Accounts is the decoded content of a local accounts file.
type Accounts struct {
	Users []domain.User
	Audit []domain.AuthAuditEvent
}

// LoadAccounts reads a local accounts file. A missing file is empty.
func LoadAccounts(path string) (Accounts, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return Accounts{}, nil
	}
	if err != nil {
		return Accounts{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxAccountsFileBytes+1))
	if err != nil {
		return Accounts{}, err
	}
	if len(data) > maxAccountsFileBytes {
		return Accounts{}, errors.New("local accounts file is too large")
	}
	var decoded accountsFile
	if err := json.Unmarshal(data, &decoded); err != nil {
		return Accounts{}, fmt.Errorf("decode local accounts file: %w", err)
	}
	if decoded.SchemaVersion != accountsSchemaVersion {
		return Accounts{}, fmt.Errorf("unsupported local accounts schemaVersion %q", decoded.SchemaVersion)
	}
	var accounts Accounts
	for _, record := range decoded.Users {
		user := domain.User{
			ID: record.ID, Username: record.Username, PasswordHash: record.PasswordHash, Role: domain.Role(record.Role),
			AssignedWardID: record.AssignedWardID, Active: record.Active, AuthVersion: record.AuthVersion,
			CreatedAt: record.CreatedAt.UTC(), UpdatedAt: record.UpdatedAt.UTC(),
		}
		if err := user.Validate(); err != nil {
			return Accounts{}, fmt.Errorf("local account %q: %w", record.ID, err)
		}
		accounts.Users = append(accounts.Users, user)
	}
	for _, record := range decoded.Audit {
		accounts.Audit = append(accounts.Audit, domain.AuthAuditEvent{
			ID: record.ID, Kind: domain.AuthAuditKind(record.Kind), ActorID: record.ActorID,
			SubjectID: record.SubjectID, OccurredAt: record.OccurredAt.UTC(),
		})
	}
	return accounts, nil
}

// SaveAccounts writes the file atomically with owner-only permissions.
func SaveAccounts(path string, accounts Accounts) error {
	encoded := accountsFile{SchemaVersion: accountsSchemaVersion, Users: []userRecord{}, Audit: []auditRecord{}}
	for _, user := range accounts.Users {
		if err := user.Validate(); err != nil {
			return fmt.Errorf("local account %q: %w", user.ID, err)
		}
		encoded.Users = append(encoded.Users, userRecord{
			ID: user.ID, Username: user.Username, PasswordHash: user.PasswordHash, Role: string(user.Role),
			AssignedWardID: user.AssignedWardID, Active: user.Active, AuthVersion: user.AuthVersion,
			CreatedAt: user.CreatedAt.UTC(), UpdatedAt: user.UpdatedAt.UTC(),
		})
	}
	for _, event := range accounts.Audit {
		encoded.Audit = append(encoded.Audit, auditRecord{
			ID: event.ID, Kind: string(event.Kind), ActorID: event.ActorID, SubjectID: event.SubjectID, OccurredAt: event.OccurredAt.UTC(),
		})
	}
	data, err := json.MarshalIndent(encoded, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".accounts-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
