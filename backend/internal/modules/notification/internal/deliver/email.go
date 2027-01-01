package deliver

import (
	"context"
	"errors"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/resend"
)

func (s *Service) sendEmail(ctx context.Context, p plan, final bool) error {
	err := s.d.Mail.Send(ctx, resend.Email{To: p.address, Subject: p.rendered.Title, Text: p.rendered.Body, IdempotencyKey: p.delivery.ID.String()})
	switch {
	case err == nil:
		return s.settle(ctx, p, true, "")
	case errors.Is(err, resend.ErrPermanent):
		s.d.Logger.WarnContext(ctx, "notification.email_rejected", "delivery_id", p.delivery.ID, "error", err)
		return s.settle(ctx, p, false, ReasonEmailRejected)
	default:
		if errors.Is(err, resend.ErrAuth) {
			s.d.Logger.ErrorContext(ctx, "notification.email_key_rejected", "delivery_id", p.delivery.ID)
		}
		return s.retryOrFail(ctx, p, final, fmt.Errorf("寄信暫時性失敗：%w", err))
	}
}
