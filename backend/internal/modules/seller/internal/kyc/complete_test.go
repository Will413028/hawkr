package kyc

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func text(s string) *string { return &s }

func TestRequirementsAreMarketplaceDataOnly(t *testing.T) {
	var fields []string
	for _, r := range requirements {
		fields = append(fields, r.field)
	}
	if want := []string{"business.company_name", "business.tax_id"}; !slices.Equal(fields, want) {
		t.Fatalf("requirements=%v，預期 %v", fields, want)
	}
	if err := complete(uitext.ZhTW, store.SellerKycApplication{SellerType: string(model.KYCIndividual)}); err != nil {
		t.Fatalf("空的個人申請：%v", err)
	}
	company := store.SellerKycApplication{SellerType: string(model.KYCCompany)}
	if got, want := missingFields(company), []string{"business.company_name", "business.tax_id"}; !slices.Equal(got, want) {
		t.Fatalf("企業缺：%v", got)
	}
	company.CompanyName, company.TaxID = text("範例小農有限公司"), text("12345678")
	if err := complete(uitext.ZhTW, company); err != nil {
		t.Fatalf("沒有身分、銀行與證件的企業申請：%v", err)
	}
}

type fakeIdentity struct {
	email identity.ContactEmail
	ok    bool
	err   error
}

func (f fakeIdentity) ContactEmail(context.Context, ids.AccountID) (identity.ContactEmail, bool, error) {
	return f.email, f.ok, f.err
}

func TestContactEmailIsRequiredAndTakenFromIdentity(t *testing.T) {
	_, err := (&Service{d: Deps{Logger: slog.New(slog.DiscardHandler), Identity: fakeIdentity{}}}).requireContactEmail(context.Background(), idfixture.Account(1))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition || ae.Reason != apperr.ReasonContactEmailRequired {
		t.Errorf("none：err=%v，預期 FailedPrecondition 與 CONTACT_EMAIL_REQUIRED", err)
	}
	got, err := (&Service{d: Deps{Logger: slog.New(slog.DiscardHandler), Identity: fakeIdentity{email: identity.ContactEmail{Address: "pay.out@example.com", Source: identity.ContactEmailSelfEntered}, ok: true}}}).requireContactEmail(context.Background(), idfixture.Account(1))
	if err != nil || got != "pay.out@example.com" {
		t.Fatalf("identity 的值原樣：%q, %v", got, err)
	}
	boom := errors.New("boom")
	if _, err := (&Service{d: Deps{Logger: slog.New(slog.DiscardHandler), Identity: fakeIdentity{err: boom}}}).requireContactEmail(context.Background(), idfixture.Account(1)); !errors.Is(err, boom) {
		t.Fatalf("identity 的錯誤要原樣回傳：%v", err)
	}
}
