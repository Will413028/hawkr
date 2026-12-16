package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	DefaultIdempotencyTTL = 24 * time.Hour

	IdempotencyKeyPrefix = "idempotent:mq"
)

type IdempotencyService struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewIdempotencyService(rdb *redis.Client, ttl time.Duration) *IdempotencyService {
	if ttl == 0 {
		ttl = DefaultIdempotencyTTL
	}
	return &IdempotencyService{
		rdb: rdb,
		ttl: ttl,
	}
}

func (s *IdempotencyService) buildKey(eventType, eventId string) string {
	return fmt.Sprintf("%s:%s:%s", IdempotencyKeyPrefix, eventType, eventId)
}

func (s *IdempotencyService) IsProcessed(ctx context.Context, eventType, eventId string) (bool, error) {
	key := s.buildKey(eventType, eventId)
	exists, err := s.rdb.Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("idempotency check failed: %w", err)
	}
	return exists > 0, nil
}

func (s *IdempotencyService) MarkProcessed(ctx context.Context, eventType, eventId string) error {
	key := s.buildKey(eventType, eventId)
	return s.rdb.Set(ctx, key, "1", s.ttl).Err()
}

func (s *IdempotencyService) TryProcess(ctx context.Context, eventType, eventId string) (bool, error) {
	key := s.buildKey(eventType, eventId)

	set, err := s.rdb.SetNX(ctx, key, "1", s.ttl).Result() //nolint:staticcheck
	if err != nil {
		return false, fmt.Errorf("idempotency set failed: %w", err)
	}

	return set, nil
}

func (s *IdempotencyService) WithIdempotency(ctx context.Context, eventType, eventId string, handler func() error) error {
	shouldProcess, err := s.TryProcess(ctx, eventType, eventId)
	if err != nil {
		return err
	}

	if !shouldProcess {
		return nil
	}

	if err := handler(); err != nil {
		s.rdb.Del(ctx, s.buildKey(eventType, eventId))
		return err
	}

	return nil
}

func WithIdempotencyResult[T any](s *IdempotencyService, ctx context.Context, eventType, eventId string, handler func() (T, error)) (T, bool, error) {
	var zero T

	shouldProcess, err := s.TryProcess(ctx, eventType, eventId)
	if err != nil {
		return zero, false, err
	}

	if !shouldProcess {
		return zero, false, nil
	}

	result, err := handler()
	if err != nil {
		s.rdb.Del(ctx, s.buildKey(eventType, eventId))
		return zero, true, err
	}

	return result, true, nil
}
