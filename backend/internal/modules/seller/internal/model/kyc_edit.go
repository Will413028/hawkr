package model

import (
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func CanEditKYC(status KYCStatus) bool {
	return status == KYCStatusDraft || status == KYCStatusRejected
}

func ErrKYCNotEditable(status KYCStatus, l uitext.Locale) error {
	var msg uitext.Message
	switch status {
	case KYCStatusSubmitted:
		msg = text.KycEditUnavailableUnderReview(l)
	case KYCStatusApproved:
		msg = text.KycEditUnavailableApproved(l)
	case KYCStatusDraft, KYCStatusRejected, KYCStatusCancelled:
		return fmt.Errorf("seller：申請狀態 %q 沒有不能編輯的原因", string(status))
	default:
		return fmt.Errorf("seller：申請狀態 %q 沒有不能編輯的原因", string(status))
	}
	return apperr.ForUser(apperr.KindFailedPrecondition, msg)
}
