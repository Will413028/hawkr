package model

import (
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestRestrictedBuyerIsDeniedNotHidden(t *testing.T) {
	var e *apperr.Error
	if !errors.As(RestrictedError(), &e) || e.Kind() != apperr.KindPermissionDenied || e.Reason != apperr.ReasonBuyerRestricted {
		t.Fatalf("受限的錯誤要是 PermissionDenied 與 BUYER_RESTRICTED：%v", RestrictedError())
	}
}
