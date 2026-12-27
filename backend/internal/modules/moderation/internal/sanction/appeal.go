package sanction

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const rulingReasonMaxRunes = 2000

func ValidateDecideAppeal(in DecideAppealInput) (DecideAppealInput, error) {
	if err := Positive(in.AdminID); err != nil {
		return in, err
	}
	if in.RequestID == (uuid.UUID{}) {
		return in, apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id is required").On("RequestID")
	}
	if in.Outcome != RequestAccepted && in.Outcome != RequestRejected {
		return in, apperr.DeveloperOnly(apperr.KindInvalidInput, "outcome must be accept or reject").On("Outcome")
	}
	var err error
	if in.Reason, err = Required(in.Reason, rulingReasonMaxRunes, "Reason", func(n int) uitext.Message {
		return text.MeasureRulingReasonLength(text.MeasureRulingReasonLengthArgs{Max: n})
	}); err != nil {
		return in, err
	}
	if in.RevokeFindings && in.Outcome != RequestAccepted {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.MeasureRevokeFindingsAcceptOnly()).On("RevokeFindings")
	}
	return in, nil
}
