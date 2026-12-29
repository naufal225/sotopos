package health

import (
	"context"
	"fmt"
)

const ServiceName = "sotopos-api"

type Status struct {
	Status  string
	Service string
}

type ReadinessChecker interface {
	Ping(ctx context.Context) error
}

type Service interface {
	Status(ctx context.Context) (Status, error)
	Readiness(ctx context.Context) error
}

type service struct {
	checker ReadinessChecker
}

func NewService(checker ReadinessChecker) Service {
	return &service{checker: checker}
}

func (s *service) Status(ctx context.Context) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	return Status{
		Status:  "ok",
		Service: ServiceName,
	}, nil
}

func (s *service) Readiness(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.checker == nil {
		return ErrServiceUnavailable
	}
	if err := s.checker.Ping(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrServiceUnavailable, err)
	}
	return nil
}
