package usecase

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

type TaxExtensionRequest struct {
	RequestedAt time.Time
	Reason      string
}

func (u *Query) PendingTaxExtensionRequest(ctx context.Context, p domain.SellerTaxProfile) *TaxExtensionRequest {
	if p.ID == 0 || p.ExtensionCount != 0 {
		return nil
	}
	if u.audit == nil {
		u.logger().Warn("invoice.query.tax_extension_history_unavailable",
			zap.Int64("profile_id", p.ID),
			zap.String("degrade", "audit repository 未注入，待裁決的展延申請無法呈現"))
		return nil
	}
	rows, err := u.audit.ListStatusHistory(ctx, taxSubjectType, p.ID)
	if err != nil {
		u.logger().Warn("invoice.query.tax_extension_history_unavailable",
			zap.Int64("profile_id", p.ID),
			zap.String("degrade", "待裁決的展延申請無法呈現，A03 會退回看不見申請的狀態"),
			zap.Error(err))
		return nil
	}
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		if r.ReasonCode == nil || *r.ReasonCode != taxReasonExtensionRequested {
			continue
		}
		out := &TaxExtensionRequest{RequestedAt: r.OccurredAt}
		if r.ReasonDetail != nil {
			out.Reason = *r.ReasonDetail
		}
		return out
	}
	return nil
}
