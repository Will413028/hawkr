package grpc

import (
	"context"
	"time"

	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
)

func withDeadline(ctx context.Context, deadlineMs int) (context.Context, context.CancelFunc) {
	if deadlineMs <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, time.Duration(deadlineMs)*time.Millisecond)
}

func (c *AccountClient) GetDelegationSessionSummary(ctx context.Context, sessionID string, deadlineMs int) (*accountpb.GetSessionSummaryResponse, error) {
	ctx, cancel := withDeadline(ctx, deadlineMs)
	defer cancel()
	return c.delegation.GetSessionSummary(ctx, &accountpb.GetSessionSummaryRequest{SessionId: sessionID})
}
