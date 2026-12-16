package handler

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAvatarDTOs_OutwardJSONKeyIsFlatAvatarKey(t *testing.T) {
	const key = "public/buyer_avatar/2623900520/a.png"
	const url = "https://cdn.test/i/original/public/buyer_avatar/2623900520/a.png"

	cases := []struct {
		name     string
		v        any
		alsoWant []string
	}{
		{"OrderDetailResponse", OrderDetailResponse{
			BuyerAvatarKey: key, BuyerAvatarUrl: url,
			SellerLogoKey: "public/user_avatar/1/logo.png", SellerLogoUrl: url,
		}, []string{`"logoKey"`, `"logoUrl"`}},
		{"OrderSummaryResponse", OrderSummaryResponse{
			BuyerAvatarKey: key, BuyerAvatarUrl: url,
			SellerLogoKey: "public/user_avatar/1/logo.png", SellerLogoUrl: url,
		}, []string{`"logoKey"`, `"logoUrl"`}},
		{"AfterSaleCaseSummaryResponse", AfterSaleCaseSummaryResponse{
			BuyerAvatarKey: key, BuyerAvatarUrl: url,
		}, nil},
		{"AppealSummaryResponse", AppealSummaryResponse{
			BuyerAvatarKey: key, BuyerAvatarUrl: url,
			SellerAvatarKey: "public/user_avatar/1/logo.png", SellerAvatarUrl: url,
		}, []string{`"logoKey"`, `"logoUrl"`}},
		{"AdminContextResponse", AdminContextResponse{
			BuyerAvatarKey: key, BuyerAvatarUrl: url,
			SellerAvatarKey: "public/user_avatar/1/logo.png", SellerAvatarUrl: url,
		}, []string{`"logoKey"`, `"logoUrl"`}},
	}

	banned := []string{
		`"buyerAvatarKey"`, `"buyerAvatarUrl"`,
		`"userAvatarKey"`, `"userAvatarUrl"`,
		`"targetAvatarKey"`, `"targetAvatarUrl"`,
		`"sellerAvatarKey"`, `"sellerAvatarUrl"`,
		`"senderAvatar"`, `"userAvatar"`, `"avatar"`,
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := json.Marshal(tc.v)
			if err != nil {
				t.Fatalf("json.Marshal failed: %v", err)
			}
			got := string(b)

			for _, want := range append([]string{`"avatarKey"`, `"avatarUrl"`}, tc.alsoWant...) {
				if !strings.Contains(got, want) {
					t.Errorf("%s 缺少 %s；got %s", tc.name, want, got)
				}
			}
			for _, bad := range banned {
				if strings.Contains(got, bad) {
					t.Errorf("%s 回退到舊欄位 %s（49 §6.6：頭像欄不帶主體前綴）；got %s", tc.name, bad, got)
				}
			}
		})
	}
}
