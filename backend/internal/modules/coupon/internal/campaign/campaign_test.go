package campaign

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestCreateRejectsAdminMemberTarget(t *testing.T) {
	_, _, _, err := validateCreateInput(context.Background(), CreateInput{
		CampaignSpec: model.CampaignSpec{
			Title: "平台活動", DiscountType: model.DiscountCash, DiscountAmount: 1,
			StartAt: time.Unix(1, 0), EndAt: time.Unix(2, 0),
		},
		TargetType: model.TargetMember,
		Issuer:     model.Issuer{AdminID: idfixture.Admin(1)},
	})
	var ae *apperr.Error
	if !errors.As(err, &ae) || apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("admin MEMBER should be invalid input, got %v", err)
	}
	if got := ae.FieldViolations(); len(got) != 1 || got[0].Field != "TargetType" {
		t.Fatalf("invalid fields = %+v, want TargetType", got)
	}
}

func TestValidateCreateAcceptsSellerMemberTarget(t *testing.T) {
	_, _, seller, err := validateCreateInput(context.Background(), CreateInput{
		CampaignSpec: model.CampaignSpec{
			Title: "店家活動", DiscountType: model.DiscountCash, DiscountAmount: 1,
			StartAt: time.Unix(1, 0), EndAt: time.Unix(2, 0),
		},
		TargetType: model.TargetMember,
		Currency:   "TWD",
		Issuer:     model.Issuer{StoreID: idfixture.Store(10)},
	})
	if err != nil || !seller {
		t.Fatalf("seller MEMBER should be accepted, seller=%t err=%v", seller, err)
	}
}

func TestValidateCreateRejectsAdminStoreScope(t *testing.T) {
	_, _, _, err := validateCreateInput(context.Background(), CreateInput{
		CampaignSpec: model.CampaignSpec{
			Title: "平台活動", DiscountType: model.DiscountCash, DiscountAmount: 1,
			StartAt: time.Unix(1, 0), EndAt: time.Unix(2, 0),
		},
		TargetType: model.TargetAll,
		StoreID:    idfixture.Store(10),
		Issuer:     model.Issuer{AdminID: idfixture.Admin(1)},
	})
	var ae *apperr.Error
	if !errors.As(err, &ae) || apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("admin store scope should be invalid input, got %v", err)
	}
	if got := ae.FieldViolations(); len(got) != 1 || got[0].Field != "StoreID" {
		t.Fatalf("invalid fields = %+v, want StoreID", got)
	}
}
