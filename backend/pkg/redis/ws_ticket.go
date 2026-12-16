package redis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

const wsTicketPrefix = "ws_ticket:"

func wsTicketKey(token string) string { return wsTicketPrefix + token }

type WSTicket struct {
	AccountID   int64 `json:"accountId"`
	AccountType int32 `json:"accountType"`
	ActiveRole  int32 `json:"activeRole"`
}

func PutWSTicket(ctx context.Context, rdb *redis.Client, token string, t *WSTicket, ttl time.Duration) error {
	payload, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return rdb.Set(ctx, wsTicketKey(token), payload, ttl).Err()
}

func ConsumeWSTicket(ctx context.Context, rdb *redis.Client, token string) (*WSTicket, error) {
	val, err := rdb.GetDel(ctx, wsTicketKey(token)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t WSTicket
	if err := json.Unmarshal(val, &t); err != nil {
		return nil, err
	}
	return &t, nil
}
