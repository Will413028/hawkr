package mq

import (
	"context"
	"encoding/json"
	"fmt"

	"go.uber.org/zap"
)

func BindTypedHandler[T any](logger *zap.Logger, fn func(ctx context.Context, routingKey string, event *T) error) HandlerFunc {
	return func(ctx context.Context, routingKey string, body []byte) error {
		var event T
		if err := json.Unmarshal(body, &event); err != nil {
			logger.Error("failed to unmarshal event", zap.String("routing_key", routingKey), zap.Error(err))
			return fmt.Errorf("unmarshal event (routing key %q): %w", routingKey, err)
		}
		return fn(ctx, routingKey, &event)
	}
}
