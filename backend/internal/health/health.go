package health

import (
	"context"
	"sync/atomic"
	"time"
)

type Checker func(context.Context) error

type Service struct {
	checker  Checker
	draining atomic.Bool
}

func NewService(checker Checker) *Service {

	return &Service{
		checker: checker,
	}
}

func (s *Service) Ready(ctx context.Context) bool {

	if s.draining.Load() || s.checker == nil {
		return false
	}

	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	err := s.checker(checkCtx)

	return err == nil &&
		checkCtx.Err() == nil &&
		!s.draining.Load()
}

func (s *Service) BeginShutdown() {

	s.draining.Store(true)
}
