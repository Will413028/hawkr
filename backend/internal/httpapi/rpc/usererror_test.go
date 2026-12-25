package rpc

import (
	"context"
	"errors"
	"testing"
	"time"
	"unicode"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type wireError struct {
	message   string
	locale    string
	localized string
	fields    []*errdetails.BadRequest_FieldViolation
}

func wireOf(t *testing.T, ctx context.Context, err error) wireError {
	t.Helper()
	ce := toConnect(ctx, err).err
	out := wireError{message: ce.Message()}
	for _, d := range ce.Details() {
		v, err := d.Value()
		if err != nil {
			t.Fatal(err)
		}
		switch v := v.(type) {
		case *errdetails.LocalizedMessage:
			out.locale, out.localized = v.GetLocale(), v.GetMessage()
		case *errdetails.BadRequest:
			out.fields = v.GetFieldViolations()
		}
	}
	return out
}

func paths(err error) error {
	return WithFieldPaths(err, FieldPaths{"A": "a", "B": "b"})
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestADeveloperErrorHasNoUserSentenceAndItsFieldsGetTheGenericOne(t *testing.T) {
	for locale, ctx := range map[uitext.Locale]context.Context{
		uitext.ZhTW: context.Background(),
		uitext.EN:   uitext.WithLocale(context.Background(), uitext.EN),
	} {
		generic := CommonText(ctx, connect.CodeInvalidArgument)
		for name, err := range map[string]error{
			"整個錯誤的欄位": paths(apperr.DeveloperOnly(apperr.KindInvalidInput, "a is required").On("A")),
			"個別欄位":    paths(apperr.DeveloperOnly(apperr.KindInvalidInput, "bad request").WithViolations(apperr.DeveloperViolation("A", "a is required"))),
			"rpc 欄位":  DeveloperFieldError("a", "a is required"),
		} {
			got := wireOf(t, ctx, err)
			if got.localized != "" {
				t.Errorf("%s %s：頂層不得有使用者句：%q", locale, name, got.localized)
			}
			if len(got.fields) != 1 {
				t.Fatalf("%s %s：欄位 = %v", locale, name, got.fields)
			}
			f := got.fields[0]
			if f.GetLocalizedMessage().GetMessage() != generic.String() || generic.String() == "" {
				t.Errorf("%s %s：欄位句 = %q，要通用句 %q", locale, name, f.GetLocalizedMessage().GetMessage(), generic)
			}
			if f.GetLocalizedMessage().GetLocale() != string(locale) {
				t.Errorf("%s %s：欄位句語系 = %q", locale, name, f.GetLocalizedMessage().GetLocale())
			}
			if f.GetDescription() != "a is required" {
				t.Errorf("%s %s：description = %q", locale, name, f.GetDescription())
			}
			if locale == uitext.EN && hasHan(f.GetLocalizedMessage().GetMessage()) {
				t.Errorf("英文請求拿到中文：%q", f.GetLocalizedMessage().GetMessage())
			}
		}
	}
}

func TestAUserSentenceKeepsItsOwnLocale(t *testing.T) {
	m := uitext.TestMessage(uitext.EN, "Pick a title")
	for name, err := range map[string]error{
		"整個錯誤":   paths(apperr.ForUser(apperr.KindInvalidInput, m).On("A")),
		"個別欄位":   paths(apperr.ForUser(apperr.KindInvalidInput, m).WithViolations(apperr.UserViolation("A", m))),
		"rpc 欄位": UserFieldError("a", m),
		"轉送":     paths(apperr.ForUser(apperr.KindNotFound, m).ForwardAsInvalidInput(apperr.ForUser(apperr.KindNotFound, m).ViolationFor("A"))),
		"包在原因鏈上": paths(apperr.WithCause(apperr.ForUser(apperr.KindInvalidInput, m).On("A"), errors.New("cause"))),
	} {
		got := wireOf(t, context.Background(), err)
		if got.localized != "Pick a title" || got.locale != "en" {
			t.Errorf("%s：頂層 = %q（%s）", name, got.localized, got.locale)
		}
		if len(got.fields) != 1 || got.fields[0].GetLocalizedMessage().GetMessage() != "Pick a title" || got.fields[0].GetLocalizedMessage().GetLocale() != "en" {
			t.Errorf("%s：欄位 = %v", name, got.fields)
		}
	}
	ce := UserError(connect.CodeFailedPrecondition, m)
	if l, s := localizedOf(t, ce); l != "en" || s != "Pick a title" {
		t.Errorf("UserError = %q %q", l, s)
	}
}

func TestAForwardedDeveloperErrorNeverBecomesAUserSentence(t *testing.T) {
	inner := apperr.DeveloperOnly(apperr.KindNotFound, "no such upload")
	got := wireOf(t, context.Background(), paths(inner.ForwardAsInvalidInput(inner.ViolationFor("A"))))
	if got.localized != "" {
		t.Errorf("頂層 = %q", got.localized)
	}
	if len(got.fields) != 1 || got.fields[0].GetLocalizedMessage().GetMessage() != CommonText(context.Background(), connect.CodeInvalidArgument).String() {
		t.Errorf("欄位 = %v", got.fields)
	}
}

func TestAReasonErrorWithFieldsUsesTheReasonSentenceOnEveryField(t *testing.T) {
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	err := paths(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product has an active measure").WithReason(apperr.ReasonProductHasActiveMeasure).On("A"))
	got := wireOf(t, ctx, err)
	if got.localized == "" || hasHan(got.localized) {
		t.Fatalf("頂層 = %q", got.localized)
	}
	if len(got.fields) != 1 || got.fields[0].GetLocalizedMessage().GetMessage() != got.localized {
		t.Errorf("欄位 = %v，要和頂層同一句 %q", got.fields, got.localized)
	}
}

func TestAUserSentenceWithAReasonIsShownAsGiven(t *testing.T) {
	m := uitext.TestMessage(uitext.ZhTW, "這筆資料已經變了")
	got := wireOf(t, context.Background(), apperr.ForUser(apperr.KindFailedPrecondition, m).WithReason(apperr.ReasonProductHasActiveMeasure))
	if got.localized != "這筆資料已經變了" {
		t.Errorf("頂層 = %q", got.localized)
	}
	ce := toConnect(context.Background(), apperr.ForUser(apperr.KindVersionConflict, m)).err
	if reason, localized, _ := detailsOf(t, ce); reason != apperr.ReasonVersionConflict.String() || localized != "這筆資料已經變了" {
		t.Errorf("版本衝突 = %q %q", reason, localized)
	}
}

func TestATypedSentenceKeepsReasonMetadataAndRetryAfter(t *testing.T) {
	ae := apperr.DeveloperOnly(apperr.KindResourceExhausted, "quota used up").On("A").
		WithReason(apperr.ReasonInsufficientStock).WithMetadata("availableQuantity", "3").WithRetryAfter(time.Minute)
	got := userCopy(ae, uitext.TestMessage(uitext.EN, "Try later"))
	message, ok := got.UserSentence()
	sentence, locale := message.String(), message.Lang()
	if !ok || sentence != "Try later" || locale != uitext.EN {
		t.Errorf("使用者句 = %q %q %v", sentence, locale, ok)
	}
	if got.Kind() != apperr.KindResourceExhausted || got.Reason != apperr.ReasonInsufficientStock || got.Metadata["availableQuantity"] != "3" || got.RetryAfter != time.Minute {
		t.Errorf("kind %v reason %v metadata %v retry %v", got.Kind(), got.Reason, got.Metadata, got.RetryAfter)
	}
	if fields := got.FieldViolations(); len(fields) != 1 || fields[0].Field != "A" {
		t.Errorf("欄位 = %+v", fields)
	}
}

func TestMessageAndDescriptionDoNotFollowTheRequestLocale(t *testing.T) {
	for name, build := range map[string]func(uitext.Locale) error{
		"模組錯誤": func(l uitext.Locale) error {
			return paths(apperr.ForUser(apperr.KindInvalidInput, text.CommonDateInvalid(l)).On("A"))
		},
		"傳輸層錯誤": func(l uitext.Locale) error {
			return userError(connect.CodeUnauthenticated, CommonText(uitext.WithLocale(context.Background(), l), connect.CodeUnauthenticated))
		},
	} {
		got := map[uitext.Locale]wireError{}
		for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			got[l] = wireOf(t, uitext.WithLocale(context.Background(), l), build(l))
		}
		zh, en := got[uitext.ZhTW], got[uitext.EN]
		if zh.message == "" || zh.message != en.message || hasHan(zh.message) {
			t.Errorf("%s：message zh-TW=%q en=%q，要是同一個代號", name, zh.message, en.message)
		}
		if zh.localized == "" || zh.localized == en.localized {
			t.Errorf("%s：LocalizedMessage zh-TW=%q en=%q，要依語系不同", name, zh.localized, en.localized)
		}
		if len(zh.fields) != len(en.fields) {
			t.Fatalf("%s：欄位 %v / %v", name, zh.fields, en.fields)
		}
		for i, f := range zh.fields {
			if f.GetDescription() != zh.message || en.fields[i].GetDescription() != zh.message {
				t.Errorf("%s：description zh-TW=%q en=%q", name, f.GetDescription(), en.fields[i].GetDescription())
			}
			if f.GetLocalizedMessage().GetMessage() == en.fields[i].GetLocalizedMessage().GetMessage() {
				t.Errorf("%s：欄位的 LocalizedMessage 沒有依語系不同：%q", name, f.GetLocalizedMessage().GetMessage())
			}
		}
	}
}
