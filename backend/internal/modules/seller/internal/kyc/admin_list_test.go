package kyc

import (
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestListingDraftApplicationsNamesTheStatusField(t *testing.T) {
	t.Parallel()
	draft := model.KYCStatusDraft
	_, err := (&Service{}).AdminList(t.Context(), model.KYCListInput{Status: &draft})
	var ae *apperr.Error
	if !errors.As(err, &ae) || apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("err = %v", err)
	}
	violations := ae.FieldViolations()
	if len(violations) != 1 || violations[0].Field != "Status" {
		t.Fatalf("violations = %+v", violations)
	}
}
