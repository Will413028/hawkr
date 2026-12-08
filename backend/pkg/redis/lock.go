package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	DefaultLockTTL = 30 * time.Second

	DefaultRetryDelay = 100 * time.Millisecond

	DefaultMaxRetries = 10

	LockKeyPrefix = "lock"
)

var (
	ErrLockNotAcquired = errors.New("failed to acquire lock")

	ErrLockNotOwned = errors.New("lock not owned by this instance")
)

const releaseLockScript = `
if redis.call("GET", KEYS[1]) == ARGV[1] then
    return redis.call("DEL", KEYS[1])
else
    return 0
end
`

const extendLockScript = `
if redis.call("GET", KEYS[1]) == ARGV[1] then
    return redis.call("PEXPIRE", KEYS[1], ARGV[2])
else
    return 0
end
`

type LockService struct {
	rdb        *redis.Client
	ttl        time.Duration
	retryDelay time.Duration
	maxRetries int
}

type LockOption func(*LockService)

func WithLockTTL(ttl time.Duration) LockOption {
	return func(s *LockService) {
		s.ttl = ttl
	}
}

func WithRetryDelay(delay time.Duration) LockOption {
	return func(s *LockService) {
		s.retryDelay = delay
	}
}

func WithMaxRetries(retries int) LockOption {
	return func(s *LockService) {
		s.maxRetries = retries
	}
}

func NewLockService(rdb *redis.Client, opts ...LockOption) *LockService {
	s := &LockService{
		rdb:        rdb,
		ttl:        DefaultLockTTL,
		retryDelay: DefaultRetryDelay,
		maxRetries: DefaultMaxRetries,
	}

	for _, opt := range opts {
		opt(s)
	}

	return s
}

type Lock struct {
	key     string
	value   string
	service *LockService
}

func (s *LockService) buildKey(resource, id string) string {
	return fmt.Sprintf("%s:%s:%s", LockKeyPrefix, resource, id)
}

func (s *LockService) Acquire(ctx context.Context, resource, id string) (*Lock, error) {
	return s.AcquireWithTTL(ctx, resource, id, s.ttl)
}

func (s *LockService) AcquireWithTTL(ctx context.Context, resource, id string, ttl time.Duration) (*Lock, error) {
	key := s.buildKey(resource, id)
	value := uuid.New().String()

	for i := 0; i <= s.maxRetries; i++ {
		set, err := s.rdb.SetNX(ctx, key, value, ttl).Result() //nolint:staticcheck
		if err != nil {
			return nil, fmt.Errorf("failed to acquire lock: %w", err)
		}

		if set {
			return &Lock{
				key:     key,
				value:   value,
				service: s,
			}, nil
		}

		if i < s.maxRetries {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(s.retryDelay):
			}
		}
	}

	return nil, ErrLockNotAcquired
}

func (s *LockService) TryAcquire(ctx context.Context, resource, id string) (*Lock, error) {
	return s.TryAcquireWithTTL(ctx, resource, id, s.ttl)
}

func (s *LockService) TryAcquireWithTTL(ctx context.Context, resource, id string, ttl time.Duration) (*Lock, error) {
	key := s.buildKey(resource, id)
	value := uuid.New().String()

	set, err := s.rdb.SetNX(ctx, key, value, ttl).Result() //nolint:staticcheck
	if err != nil {
		return nil, fmt.Errorf("failed to acquire lock: %w", err)
	}

	if !set {
		return nil, ErrLockNotAcquired
	}

	return &Lock{
		key:     key,
		value:   value,
		service: s,
	}, nil
}

func (l *Lock) Release(ctx context.Context) error {
	result, err := l.service.rdb.Eval(ctx, releaseLockScript, []string{l.key}, l.value).Int64()
	if err != nil {
		return fmt.Errorf("failed to release lock: %w", err)
	}

	if result == 0 {
		return ErrLockNotOwned
	}

	return nil
}

func (l *Lock) Extend(ctx context.Context, ttl time.Duration) error {
	result, err := l.service.rdb.Eval(ctx, extendLockScript, []string{l.key}, l.value, ttl.Milliseconds()).Int64()
	if err != nil {
		return fmt.Errorf("failed to extend lock: %w", err)
	}

	if result == 0 {
		return ErrLockNotOwned
	}

	return nil
}

func (s *LockService) WithLock(ctx context.Context, resource, id string, fn func() error) error {
	lock, err := s.Acquire(ctx, resource, id)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Release(ctx) }()

	return fn()
}

func WithLockResult[T any](s *LockService, ctx context.Context, resource, id string, fn func() (T, error)) (T, error) {
	var zero T

	lock, err := s.Acquire(ctx, resource, id)
	if err != nil {
		return zero, err
	}
	defer func() { _ = lock.Release(ctx) }()

	return fn()
}
