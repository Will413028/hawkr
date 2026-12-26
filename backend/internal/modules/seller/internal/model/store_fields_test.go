package model

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func completeStoreProfile() Profile {
	return Profile{
		Address:     &postaladdr.Address{RegionCode: "TW", PostalCode: "100", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}},
		ContactName: ptrTo("王小明"), ContactMobile: ptrTo("0912345678"), SupportEmail: ptrTo("a@example.com"), ContactPhone: ptrTo("0229010572"),
	}
}

func TestMissingStoreFieldsOnlyRequiresAddressAndSupportEmail(t *testing.T) {
	if got := MissingStoreFields(completeStoreProfile()); len(got) != 0 {
		t.Fatalf("齊全的店家缺 %v", got)
	}
	cases := map[string]struct {
		edit func(*Profile)
		want []string
	}{
		"沒有地址":       {func(p *Profile) { p.Address = nil }, []string{StoreFieldAddress}},
		"只有鄉鎮市區":     {func(p *Profile) { p.Address.Lines = nil }, []string{StoreFieldAddress}},
		"沒有客服信箱":     {func(p *Profile) { p.SupportEmail = nil }, []string{StoreFieldSupportEmail}},
		"聯絡人姓名是選填":   {func(p *Profile) { p.ContactName = nil }, []string{}},
		"聯絡人手機是選填":   {func(p *Profile) { p.ContactMobile = nil }, []string{}},
		"商店電話是選填":    {func(p *Profile) { p.ContactPhone = nil }, []string{}},
		"什麼都沒有依欄位順序": {func(p *Profile) { *p = Profile{} }, []string{StoreFieldAddress, StoreFieldSupportEmail}},
	}
	for name, tc := range cases {
		p := completeStoreProfile()
		tc.edit(&p)
		if got := MissingStoreFields(p); !slices.Equal(got, tc.want) {
			t.Errorf("%s：缺 %v，要 %v", name, got, tc.want)
		}
	}
}

func TestNewlyMissingOnlyCountsRequiredFieldsClearedNow(t *testing.T) {
	cleared := completeStoreProfile()
	cleared.SupportEmail, cleared.Address = nil, nil
	if got := NewlyMissing(completeStoreProfile(), cleared); !slices.Equal(got, []string{StoreFieldAddress, StoreFieldSupportEmail}) {
		t.Errorf("got %v", got)
	}
	if got := NewlyMissing(cleared, cleared); len(got) != 0 {
		t.Errorf("原本就缺的不算：%v", got)
	}
	if got := NewlyMissing(cleared, completeStoreProfile()); len(got) != 0 {
		t.Errorf("補齊不算：%v", got)
	}
	optional := completeStoreProfile()
	optional.ContactName, optional.ContactMobile = nil, nil
	if got := NewlyMissing(completeStoreProfile(), optional); len(got) != 0 {
		t.Errorf("清掉選填欄位不算：%v", got)
	}
}

func TestClearedLockedFieldsDependsOnApplicationStatus(t *testing.T) {
	clearedAll := completeStoreProfile()
	clearedAll.Address, clearedAll.SupportEmail = nil, nil
	clearedAll.ContactName, clearedAll.ContactMobile = nil, nil
	locked := []string{StoreFieldAddress, StoreFieldSupportEmail}
	cases := []struct {
		status KYCStatus
		want   []string
	}{
		{"", nil},
		{KYCStatusDraft, nil},
		{KYCStatusSubmitted, locked},
		{KYCStatusApproved, locked},
		{KYCStatusRejected, nil},
		{KYCStatusCancelled, nil},
	}
	for _, tc := range cases {
		got := ClearedLockedFields(completeStoreProfile(), clearedAll, tc.status)
		if !slices.Equal(got, tc.want) {
			t.Errorf("狀態 %q：不能清掉的是 %v，要 %v", tc.status, got, tc.want)
		}
	}
	optionalOnly := completeStoreProfile()
	optionalOnly.ContactName, optionalOnly.ContactMobile = nil, nil
	for _, status := range KYCStatusValues() {
		if got := ClearedLockedFields(completeStoreProfile(), optionalOnly, status); len(got) != 0 {
			t.Errorf("狀態 %q：聯絡人姓名與手機任何時候都能清掉：%v", status, got)
		}
	}
	if got := ClearedLockedFields(clearedAll, clearedAll, KYCStatusApproved); len(got) != 0 {
		t.Errorf("原本就缺的不算：%v", got)
	}
}

func TestNormalizeContactFields(t *testing.T) {
	ok := Profile{StoreName: "店", ContactName: ptrTo(" 王小明 "), ContactMobile: ptrTo("0912-345-678"), SupportEmail: ptrTo(" A@Example.COM ")}
	if err := Normalize(uitext.ZhTW, &ok); err != nil || *ok.ContactName != "王小明" || *ok.ContactMobile != "0912345678" || *ok.SupportEmail != "a@example.com" {
		t.Fatalf("err=%v %+v", err, ok)
	}
	for name, edit := range map[string]func(*Profile){
		"姓名超過 50 字": func(p *Profile) { p.ContactName = ptrTo(strings.Repeat("字", ContactNameMaxRunes+1)) },
		"手機是市話":     func(p *Profile) { p.ContactMobile = ptrTo("0229010572") },
		"信箱沒有網域":    func(p *Profile) { p.SupportEmail = ptrTo("user@localhost") },
		"信箱超過 254 字": func(p *Profile) {
			p.SupportEmail = ptrTo(strings.Repeat("a", SupportEmailMaxRunes-len("@example.com")+1) + "@example.com")
		},
	} {
		p := Profile{StoreName: "店"}
		edit(&p)
		if err := Normalize(uitext.ZhTW, &p); err == nil {
			t.Errorf("%s 應該被拒絕", name)
		}
	}
	if ContactNameMaxRunes != 50 || SupportEmailMaxRunes != 254 {
		t.Errorf("上限是姓名 50 字、信箱 254：%d、%d", ContactNameMaxRunes, SupportEmailMaxRunes)
	}
	boundary := Profile{StoreName: "店", ContactName: ptrTo(strings.Repeat("字", ContactNameMaxRunes)),
		SupportEmail: ptrTo(strings.Repeat("a", SupportEmailMaxRunes-len("@example.com")) + "@example.com")}
	if err := Normalize(uitext.ZhTW, &boundary); err != nil {
		t.Errorf("上限剛好應該通過：%v", err)
	}
}

func TestNormalizeAnswersInTheRequestedLocale(t *testing.T) {
	var ae *apperr.Error
	if err := Normalize(uitext.EN, &Profile{}); !errors.As(err, &ae) {
		t.Fatalf("err=%v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	want := text.ProfileStoreNameLength(uitext.EN, text.ProfileStoreNameLengthArgs{Max: 100})
	if !ok || sentence != want.String() || locale != uitext.EN || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "StoreName" {
		t.Fatalf("sentence=%q locale=%q violations=%+v", sentence, locale, ae.FieldViolations())
	}
}

func TestChangedProfileFieldsNamesOnlyTheFieldsThatDiffer(t *testing.T) {
	before := completeStoreProfile()
	if got := ChangedProfileFields(before, completeStoreProfile()); len(got) != 0 {
		t.Fatalf("unchanged profile = %v", got)
	}
	after := completeStoreProfile()
	after.StoreName, after.Address, after.SupportEmail = after.StoreName+"新", nil, nil
	if got := ChangedProfileFields(before, after); !slices.Equal(got, []string{StoreFieldStoreName, StoreFieldSupportEmail, StoreFieldAddress}) {
		t.Fatalf("changed = %v", got)
	}
}

func ptrTo(s string) *string { return &s }
