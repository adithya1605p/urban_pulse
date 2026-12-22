// Package accounts creates and lists backend accounts. There is no public
// signup: accounts are created by an authorized operator through adminctl
// (and later the admin API), and plaintext passwords are never returned.
package accounts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/adithya1605p/urban_pulse/internal/auth"
	"github.com/adithya1605p/urban_pulse/internal/domain"
	"github.com/adithya1605p/urban_pulse/internal/ports"
)

var ErrWardNotVerified = errors.New("ward is not a verified ward in the approved catalog")

// WardVerifier reports whether a ward ID is verified in the approved catalog.
type WardVerifier func(wardID string) bool

type Service struct {
	store  ports.AuthStore
	wards  WardVerifier
	params auth.Argon2Params
	now    func() time.Time
}

func NewService(store ports.AuthStore, wards WardVerifier, params auth.Argon2Params, now func() time.Time) (*Service, error) {
	if store == nil || wards == nil || now == nil {
		return nil, errors.New("invalid accounts service configuration")
	}
	return &Service{store: store, wards: wards, params: params, now: now}, nil
}

type CreateRequest struct {
	Username       string
	Password       string
	Role           domain.Role
	AssignedWardID string
	// ActorID identifies who created the account, for audit. Seeding from
	// adminctl uses a fixed "adminctl" actor.
	ActorID string
}

// Summary is the safe view of an account: no hash, no session data.
type Summary struct {
	ID             string
	Username       string
	Role           domain.Role
	AssignedWardID string
	Active         bool
}

func (s *Service) Create(ctx context.Context, request CreateRequest) (Summary, error) {
	username, err := domain.NormalizeUsername(request.Username)
	if err != nil {
		return Summary{}, err
	}
	if err := domain.ValidateRoleScope(request.Role, request.AssignedWardID); err != nil {
		return Summary{}, err
	}
	if request.Role == domain.RoleWardOperator && !s.wards(request.AssignedWardID) {
		return Summary{}, ErrWardNotVerified
	}
	if request.ActorID == "" {
		return Summary{}, errors.New("account creation requires an actor")
	}
	hash, err := auth.HashPassword(request.Password, s.params)
	if err != nil {
		return Summary{}, err
	}
	id, err := auth.NewEventID()
	if err != nil {
		return Summary{}, err
	}
	now := s.now().UTC()
	user := domain.User{
		ID: "usr_" + id, Username: username, PasswordHash: hash, Role: request.Role,
		AssignedWardID: request.AssignedWardID, Active: true, AuthVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.store.CreateUser(ctx, user); err != nil {
		return Summary{}, err
	}
	eventID, err := auth.NewEventID()
	if err != nil {
		return Summary{}, err
	}
	if err := s.store.AppendAuthAudit(ctx, domain.AuthAuditEvent{
		ID: eventID, Kind: domain.AuditAccountCreated, ActorID: request.ActorID, SubjectID: user.ID, OccurredAt: now,
	}); err != nil {
		return Summary{}, fmt.Errorf("account created but audit failed: %w", err)
	}
	return summarize(user), nil
}

// List returns at most limit safe account summaries.
func (s *Service) List(ctx context.Context, limit int) ([]Summary, error) {
	users, err := s.store.ListUsers(ctx, limit)
	if err != nil {
		return nil, err
	}
	summaries := make([]Summary, 0, len(users))
	for _, user := range users {
		summaries = append(summaries, summarize(user))
	}
	return summaries, nil
}

func summarize(user domain.User) Summary {
	return Summary{ID: user.ID, Username: user.Username, Role: user.Role, AssignedWardID: user.AssignedWardID, Active: user.Active}
}
