package orderno

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	Alphabet           = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	Prefix             = "O"
	CodeLen            = 12
	DefaultMaxAttempts = 8
	orderNoConstraint  = "orders_order_no_key"
)

type SavepointRunner interface {
	InSavepoint(ctx context.Context, fn func(context.Context) error) error
}

func Generate() (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("ordering：產生訂單號失敗：%w", err)
	}
	v := binary.BigEndian.Uint64(buf[:])
	var out [1 + CodeLen]byte
	out[0] = Prefix[0]
	for i := range CodeLen {
		shift := uint(5 * (CodeLen - 1 - i))
		out[1+i] = Alphabet[(v>>shift)&0x1f]
	}
	return string(out[:]), nil
}

func IsOrderNoConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == orderNoConstraint
}

func InsertWithOrderNo(ctx context.Context, runner SavepointRunner, maxAttempts int, gen func() (string, error), insert func(ctx context.Context, orderNo string) error) (string, error) {
	if insert == nil {
		return "", errors.New("ordering：InsertWithOrderNo 需要 gen 與 insert")
	}
	nos, err := InsertWithOrderNos(ctx, runner, maxAttempts, 1, gen, func(ctx context.Context, orderNos []string) error {
		return insert(ctx, orderNos[0])
	})
	if err != nil {
		return "", err
	}
	return nos[0], nil
}

func InsertWithOrderNos(ctx context.Context, runner SavepointRunner, maxAttempts, count int, gen func() (string, error), insert func(ctx context.Context, orderNos []string) error) ([]string, error) {
	if runner == nil {
		return nil, errors.New("ordering：InsertWithOrderNos 需要 SavepointRunner")
	}
	if maxAttempts <= 0 {
		return nil, errors.New("ordering：訂單號重試次數必須大於 0")
	}
	if count <= 0 {
		return nil, errors.New("ordering：訂單號數量必須大於 0")
	}
	if gen == nil || insert == nil {
		return nil, errors.New("ordering：InsertWithOrderNos 需要 gen 與 insert")
	}
	var lastErr error
	for range maxAttempts {
		orderNos, err := generateUniqueBatch(count, maxAttempts, gen)
		if err != nil {
			return nil, err
		}
		err = runner.InSavepoint(ctx, func(ctx context.Context) error {
			return insert(ctx, orderNos)
		})
		if err == nil {
			return orderNos, nil
		}
		if !IsOrderNoConflict(err) {
			return nil, err
		}
		lastErr = err
	}
	return nil, fmt.Errorf("ordering：訂單號碰撞重試 %d 次仍失敗：%w", maxAttempts, lastErr)
}

func generateUniqueBatch(count, maxDuplicates int, gen func() (string, error)) ([]string, error) {
	out := make([]string, 0, count)
	seen := make(map[string]struct{}, count)
	dups := 0
	for len(out) < count {
		orderNo, err := gen()
		if err != nil {
			return nil, err
		}
		if _, exists := seen[orderNo]; exists {
			dups++
			if dups > count*maxDuplicates {
				return nil, fmt.Errorf("ordering：連續產生重複訂單號 %d 次", dups)
			}
			continue
		}
		seen[orderNo] = struct{}{}
		out = append(out, orderNo)
	}
	return out, nil
}
