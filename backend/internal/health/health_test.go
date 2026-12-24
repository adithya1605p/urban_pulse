package health

import (
	"context"
	"errors"
	"testing"
)

func TestReadyWithSuccessfulChecker(t *testing.T) {

	service := NewService(func(ctx context.Context) error {
		return nil
	})

	if !service.Ready(context.Background()) {
		t.Error("expected service to be ready")
	}
}

func TestReadyWithFailedChecker(t *testing.T) {

	service := NewService(func(ctx context.Context) error {
		return errors.New("dependency unavailable")
	})

	if service.Ready(context.Background()) {
		t.Error("expected service to be not ready")
	}
}

func TestReadyWithoutChecker(t *testing.T) {

	service := NewService(nil)

	if service.Ready(context.Background()) {
		t.Error("service must not be ready without a checker")
	}
}

func TestReadyDuringShutdown(t *testing.T) {

	service := NewService(func(ctx context.Context) error {
		return nil
	})

	service.BeginShutdown()

	if service.Ready(context.Background()) {
		t.Error("service must not be ready during shutdown")
	}
}

func TestReadyWithCancelledContext(t *testing.T) {

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	service := NewService(func(ctx context.Context) error {
		return ctx.Err()
	})

	if service.Ready(ctx) {
		t.Error("service must not be ready with a cancelled context")
	}
}
