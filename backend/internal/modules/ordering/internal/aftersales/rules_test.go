package aftersales

import (
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestCheckReturnRefundEnforcesTheFloorAndRequiresProofForADeduction(t *testing.T) {
	t.Parallel()
	photo := []media.ConfirmedAsset{{}}
	for name, tc := range map[string]struct {
		amount int64
		reason string
		assets []media.ConfirmedAsset
		want   apperr.Reason
		ok     bool
	}{
		"full":                    {amount: 101, ok: true},
		"full with a reason":      {amount: 101, reason: "x"},
		"over":                    {amount: 102, want: apperr.ReasonRefundAmountExceeded},
		"at the floor":            {amount: 51, reason: "缺件", assets: photo, ok: true},
		"below the floor":         {amount: 50, reason: "缺件", assets: photo, want: apperr.ReasonRefundAmountTooLow},
		"deduction without why":   {amount: 80, assets: photo, want: apperr.ReasonRefundShortReasonRequired},
		"deduction without photo": {amount: 80, reason: "缺件", want: apperr.ReasonAfterSaleEvidenceRequired},
	} {
		err := checkReturnRefund(uitext.ZhTW, "TWD", tc.amount, 101, tc.reason, tc.assets)
		if tc.ok {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		var e *apperr.Error
		if !errors.As(err, &e) || apperr.KindOf(err) != apperr.KindInvalidInput || e.Reason != tc.want {
			t.Errorf("%s: err = %v, want reason %s", name, err, tc.want)
		}
	}
}

func TestStoreReturnAddressNeedsAnAddressLine(t *testing.T) {
	t.Parallel()
	contact, mobile, phone := "倉管", "0987654321", "0223456789"
	full := &postaladdr.Address{RegionCode: "TW", Lines: []string{"信義路 2 號"}}
	for name, tc := range map[string]struct {
		profile seller.Profile
		ok      bool
		name    string
		phone   string
	}{
		"no address":        {profile: seller.Profile{StoreName: "店"}},
		"region only":       {profile: seller.Profile{StoreName: "店", Address: &postaladdr.Address{RegionCode: "TW"}}},
		"empty line":        {profile: seller.Profile{StoreName: "店", Address: &postaladdr.Address{Lines: []string{""}}}},
		"contact and phone": {profile: seller.Profile{StoreName: "店", Address: full, ContactName: &contact, ContactMobile: &mobile, ContactPhone: &phone}, ok: true, name: contact, phone: mobile},
		"store name":        {profile: seller.Profile{StoreName: "店", Address: full, ContactPhone: &phone}, ok: true, name: "店", phone: phone},
	} {
		got, ok := storeReturnAddress(tc.profile)
		if ok != tc.ok || got.ReceiverName != tc.name || got.ReceiverPhone != tc.phone {
			t.Errorf("%s: got %+v ok=%v", name, got, ok)
		}
	}
}

func TestEvidenceTokensAreBoundedAndDistinct(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		tokens []string
		ok     bool
	}{
		"none":      {ok: true},
		"three":     {tokens: []string{"a", "b", "c"}, ok: true},
		"four":      {tokens: []string{"a", "b", "c", "d"}},
		"blank":     {tokens: []string{" "}},
		"duplicate": {tokens: []string{"a", "a"}},
	} {
		if err := checkEvidenceTokens(uitext.ZhTW, tc.tokens); (err == nil) != tc.ok {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
