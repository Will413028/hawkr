package model

import (
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var openingLocales = []uitext.Locale{uitext.ZhTW, uitext.EN}

func TestStoreRetireHoursMatchTheDuration(t *testing.T) {
	if StoreRetireAfter != 720*time.Hour || StoreRetireAfterHours != 720 {
		t.Fatalf("after=%s hours=%d", StoreRetireAfter, StoreRetireAfterHours)
	}
}

func TestEveryOpeningBlockerHasTextInEveryLocale(t *testing.T) {
	for _, l := range openingLocales {
		for _, b := range OpeningBlockerValues() {
			if b.Text(l).String() == "" {
				t.Errorf("%s：OpeningBlocker %s 沒有文字", l, b)
			}
		}
	}
	for _, b := range OpeningBlockerValues() {
		zh, got := b.Text(uitext.ZhTW), b.Text(uitext.EN)
		if zh.Lang() != uitext.ZhTW {
			t.Errorf("opening %s：zh-TW 的 Message.Locale = %q", b, zh.Lang())
		}
		if got.String() == zh.String() && got.Lang() != uitext.ZhTW {
			t.Errorf("opening %s：en 退回 zh-TW 的文字，locale 卻標成 %q", b, got.Lang())
		}
	}
	if OpeningBlocker("").Text(uitext.ZhTW).String() != "" {
		t.Error("空值或不認得的原因不得有文字")
	}
}

func TestOpeningBlockerMessagesAreTheApprovedSentences(t *testing.T) {
	for b, want := range map[OpeningBlocker]string{
		OpeningTerminated:      "此帳號因終止合作不能重新開店。如有異議，可對該終止提出申覆。",
		OpeningSuspended:       "帳號停權中，解除停權前不能開店。",
		OpeningAccountDeleting: "帳號正在刪除，不能申請開店",
		OpeningStoreExists:     "你已經是賣家，不需要重複申請",
	} {
		if got := b.Text(uitext.ZhTW).String(); got != want {
			t.Errorf("%s：%q，期望 %q", b, got, want)
		}
	}
}

func TestOpeningBlockSeparatesTerminationFromSuspension(t *testing.T) {
	suspension := EffectiveRestriction{SourceID: ids.New[ids.MeasureID](uuid.NewV7), Kind: RestrictionSuspended}
	termination := EffectiveRestriction{SourceID: ids.New[ids.MeasureID](uuid.NewV7), Kind: RestrictionTerminated}
	if OpeningBlock(uitext.ZhTW, OpeningState{AccountActive: true, Sanctions: NoSanctions()}) != nil {
		t.Fatal("沒有措施可以開店")
	}
	for _, tc := range []struct {
		name string
		s    *Sanctions
		want apperr.Reason
		text string
	}{
		{"停權", SanctionedBy(suspension), apperr.ReasonStoreOpeningSuspended, "account is suspended"},
		{"終止", SanctionedBy(termination), apperr.ReasonStoreOpeningTerminated, "account has an effective termination"},
		{"停權加終止", SanctionedBy(suspension, termination), apperr.ReasonStoreOpeningTerminated, "account has an effective termination"},
		{"沒有推導過（fail-closed）", nil, apperr.ReasonStoreOpeningSuspended, "account is suspended"},
	} {
		var ae *apperr.Error
		err := OpeningBlock(uitext.ZhTW, OpeningState{AccountActive: true, Sanctions: tc.s})
		if !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition || ae.Reason != tc.want || ae.DeveloperMessage() != tc.text {
			t.Errorf("%s：%v", tc.name, err)
		}
	}
}

func TestOpeningBlockersAreOrderedAndExact(t *testing.T) {
	suspension := EffectiveRestriction{SourceID: ids.New[ids.MeasureID](uuid.NewV7), Kind: RestrictionSuspended}
	termination := EffectiveRestriction{SourceID: ids.New[ids.MeasureID](uuid.NewV7), Kind: RestrictionTerminated}
	for name, tc := range map[string]struct {
		in   OpeningState
		want []OpeningBlocker
	}{
		"沒有任何原因":          {OpeningState{AccountActive: true, Sanctions: NoSanctions()}, nil},
		"停權":              {OpeningState{AccountActive: true, Sanctions: SanctionedBy(suspension)}, []OpeningBlocker{OpeningSuspended}},
		"帳號被 identity 停權": {OpeningState{AccountActive: true, AccountSuspended: true, Sanctions: NoSanctions()}, []OpeningBlocker{OpeningSuspended}},
		"帳號停權又有停權措施":      {OpeningState{AccountActive: true, AccountSuspended: true, Sanctions: SanctionedBy(suspension)}, []OpeningBlocker{OpeningSuspended}},
		"只有終止":            {OpeningState{AccountActive: true, Sanctions: SanctionedBy(termination)}, []OpeningBlocker{OpeningTerminated}},
		"終止加停權":           {OpeningState{AccountActive: true, Sanctions: SanctionedBy(suspension, termination)}, []OpeningBlocker{OpeningTerminated, OpeningSuspended}},
		"沒有推導過":           {OpeningState{AccountActive: true}, []OpeningBlocker{OpeningSuspended}},
		"帳號正在刪除":          {OpeningState{Sanctions: NoSanctions()}, []OpeningBlocker{OpeningAccountDeleting}},
		"買家受限":            {OpeningState{AccountActive: true, BuyerRestricted: true, Sanctions: NoSanctions()}, []OpeningBlocker{OpeningBuyerRestricted}},
		"已有店家又受限":         {OpeningState{AccountActive: true, BuyerRestricted: true, HasStore: true, Sanctions: NoSanctions()}, []OpeningBlocker{OpeningStoreExists}},
		"刪除中又受限":          {OpeningState{BuyerRestricted: true, Sanctions: NoSanctions()}, []OpeningBlocker{OpeningAccountDeleting, OpeningBuyerRestricted}},
		"已有店家":            {OpeningState{AccountActive: true, HasStore: true, Sanctions: NoSanctions()}, []OpeningBlocker{OpeningStoreExists}},
		"全部":              {OpeningState{HasStore: true, Sanctions: SanctionedBy(suspension, termination)}, []OpeningBlocker{OpeningTerminated, OpeningSuspended, OpeningAccountDeleting, OpeningStoreExists}},
	} {
		got := OpeningBlockers(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("%s：%v，要 %v", name, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s：%v，要 %v", name, got, tc.want)
				break
			}
		}
		if (OpeningBlock(uitext.ZhTW, tc.in) == nil) != (len(tc.want) == 0) {
			t.Errorf("%s：OpeningBlock 與清單不一致", name)
		}
	}
}

func TestUnknownOpeningBlockerIsNotAValidReason(t *testing.T) {
	for _, b := range []OpeningBlocker{"", "SOMETHING_ELSE"} {
		err := b.Err(uitext.ZhTW)
		if err == nil || apperr.KindOf(err) == apperr.KindAlreadyExists || apperr.KindOf(err) == apperr.KindFailedPrecondition {
			t.Errorf("%q：%v", b, err)
		}
	}
}

func TestOpeningErrorMessageEqualsTheAvailabilityMessage(t *testing.T) {
	seen := map[string]OpeningBlocker{}
	for _, b := range OpeningBlockerValues() {
		msg := b.Text(uitext.ZhTW).String()
		if prev, dup := seen[msg]; dup {
			t.Errorf("%s 與 %s 是同一句：%q", b, prev, msg)
		}
		seen[msg] = b
		err := b.Err(uitext.ZhTW)
		var ae *apperr.Error
		if !errors.As(err, &ae) {
			t.Errorf("%s：沒有錯誤", b)
		} else if ae.Reason != (apperr.Reason{}) {
			if strings.Contains(err.Error(), msg) || errsentence.Of(err) != "" {
				t.Errorf("%s：帶 reason 的錯誤 %v 的訊息要是英文開發者訊息，不含使用者句子 %q", b, err, msg)
			}
		} else if !strings.Contains(errsentence.Of(err), msg) {
			t.Errorf("%s：錯誤 %v 不含可用性句子 %q", b, err, msg)
		}
	}
}
