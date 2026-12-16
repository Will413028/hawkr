package payment

import "github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"

type PayoutAccountChanged = model.PayoutAccountChanged

type PaymentChanged = model.PaymentChanged

type MoneyAnomaly = model.MoneyAnomaly

type RefundChanged = model.RefundChanged

type AutoRefundCompleted = model.AutoRefundCompleted

type PayoutDeadlineApproaching = model.PayoutDeadlineApproaching

type DeadlineTier = model.DeadlineTier

const (
	DeadlineSevenDays = model.DeadlineSevenDays

	DeadlineOneDay = model.DeadlineOneDay
)
