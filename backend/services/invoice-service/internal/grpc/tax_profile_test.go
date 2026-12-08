package grpc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pb "github.com/Will413028/hawkr/go-pkg/proto/invoice"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const (
	yStoreA int64 = 2685914682
	yStoreB int64 = 2632049831
	yIssuer int64 = 5201
	yProfID int64 = 7201
	yAdmin  int64 = 9101
)

var yNow = time.Date(2026, 3, 2, 6, 0, 0, 0, time.UTC)

type yIssuers struct {
	domain.IssuerRepository
	ref int64
}

func (r yIssuers) GetByRef(_ context.Context, _ string, refID int64) (domain.Issuer, error) {
	if refID != r.ref {
		return domain.Issuer{}, pkgerrors.NewBusiness(bizcode.InvoiceProviderAccountNotFound,
			bizcode.Message(bizcode.InvoiceProviderAccountNotFound))
	}
	return domain.Issuer{ID: yIssuer, IssuerType: "SELLER", IssuerRefID: refID}, nil
}

type yProfiles struct {
	domain.SellerTaxProfileRepository
	row     domain.SellerTaxProfile
	present bool
}

func (r yProfiles) ResetToDraft(context.Context, int64, time.Time) (bool, error) {
	return false, nil
}

func (r yProfiles) Revoke(context.Context, int64, int64, string, time.Time) (bool, error) {
	return true, nil
}

func (r yProfiles) RequestSupplement(context.Context, int64, int64, string, time.Time) (bool, error) {
	return true, nil
}

func (r yProfiles) GetByIssuer(context.Context, int64) (domain.SellerTaxProfile, error) {
	if !r.present {
		return domain.SellerTaxProfile{}, pkgerrors.NewBusiness(bizcode.SellerTaxProfileNotFound,
			bizcode.Message(bizcode.SellerTaxProfileNotFound))
	}
	return r.row, nil
}

type yAudit struct{ domain.AuditRepository }

func (yAudit) AppendStatusHistory(context.Context, domain.NewStatusHistoryEntry) error { return nil }
func (yAudit) AppendAdminAuditLog(context.Context, domain.NewAdminAuditLogEntry) (int64, error) {
	return 42, nil
}

type yOutbox struct{ domain.OutboxRepository }

func (yOutbox) Insert(context.Context, domain.NewOutboxEvent) (domain.OutboxEvent, error) {
	return domain.OutboxEvent{}, nil
}

type yEvidence struct{}

func (yEvidence) FinalizeEvidence(context.Context, []string, int64) ([]string, []string, error) {
	return nil, nil, nil
}
func (yEvidence) ReleaseEvidence(context.Context, int64, []string) error { return nil }

type yTx struct{}

func (yTx) WithTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

func newTaxServer(present bool, row domain.SellerTaxProfile) *InvoiceServer {
	uc := usecase.NewTaxProfile(
		yTx{}, yIssuers{ref: yStoreA}, yProfiles{row: row, present: present},
		yAudit{}, yOutbox{}, yEvidence{},
		func() int64 { return 99001 }, nil,
	).WithClock(func() time.Time { return yNow })
	return NewInvoiceServer(nil, nil, nil, nil, uc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
}

func yProfile(status string) domain.SellerTaxProfile {
	entity, legal, taxID := "COMPANY", "範例生鮮股份有限公司", "12345678"
	person, addr := "王小明", "台北市信義區市府路1號"
	deadline := yNow.Add(30 * 24 * time.Hour)
	submitted := yNow.Add(-30 * 24 * time.Hour)
	return domain.SellerTaxProfile{
		ID: yProfID, IssuerID: yIssuer, ReviewStatus: status,
		ClaimedObligation: codemeta.SellerTaxObligationRequired.Value,
		EntityTaxType:     &entity, LegalName: &legal, TaxID: &taxID,
		ResponsiblePerson: &person, BusinessAddress: &addr,
		DefaultTaxCategory: 1,
		EvidenceObjectKeys: json.RawMessage(`["secure/certification/1/a.pdf"]`),
		SubmittedAt:        &submitted, PendingValidUntil: &deadline,
		PendingOrderLimitCount: 50, PendingOrderLimitAmount: 100000,
	}
}

func TestTaxProfile_TierA_ForeignStoreIsByteIdenticalToMissing(t *testing.T) {
	cases := []struct {
		name string
		call func(*InvoiceServer, int64) (proto.Message, int32, error)
	}{
		{"SubmitSellerTaxProfile", func(s *InvoiceServer, store int64) (proto.Message, int32, error) {
			r, err := s.SubmitSellerTaxProfile(context.Background(), &pb.SubmitSellerTaxProfileRequest{
				StoreId: store, AcceptedTerms: true,
			})
			return r, r.GetCode(), err
		}},
		{"RequestSellerTaxExtension", func(s *InvoiceServer, store int64) (proto.Message, int32, error) {
			r, err := s.RequestSellerTaxExtension(context.Background(), &pb.RequestSellerTaxExtensionRequest{
				StoreId: store, Reason: "需要更多時間",
			})
			return r, r.GetCode(), err
		}},
		{"AcceptSelfIssueAttestation", func(s *InvoiceServer, store int64) (proto.Message, int32, error) {
			r, err := s.AcceptSelfIssueAttestation(context.Background(), &pb.AcceptSelfIssueAttestationRequest{
				StoreId: store, TermsVersion: usecase.SelfIssueTermsVersion, Accepted: true,
			})
			return r, r.GetCode(), err
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			foreignSrv := newTaxServer(true, yProfile("SUBMITTED"))
			foreign, code, err := tc.call(foreignSrv, yStoreB)
			if err != nil {
				t.Fatalf("越權應回 envelope 不是 gRPC error：%v", err)
			}
			if code != bizcode.SellerTaxProfileNotFound {
				t.Fatalf("code = %d, want 9320", code)
			}
			missingSrv := newTaxServer(false, domain.SellerTaxProfile{})
			missing, _, err := tc.call(missingSrv, yStoreA)
			if err != nil {
				t.Fatalf("查無應回 envelope 不是 gRPC error：%v", err)
			}

			a, err := proto.Marshal(foreign)
			if err != nil {
				t.Fatal(err)
			}
			b, err := proto.Marshal(missing)
			if err != nil {
				t.Fatal(err)
			}
			if string(a) != string(b) {
				t.Fatalf("越權與查無的回應不同（洩漏了「這家店有沒有稅務資格」）：\n越權 %+v\n查無 %+v",
					foreign, missing)
			}
		})
	}
}

func TestTaxProfile_TierA_AdminMissingStore(t *testing.T) {
	s := newTaxServer(false, domain.SellerTaxProfile{})

	dec, err := s.DecideTaxReviewForAdmin(context.Background(), &pb.DecideTaxReviewForAdminRequest{
		ActorAccountId: yAdmin, StoreId: "2685914682",
		Decision: codemeta.SellerTaxReviewDecisionRequestSupplement.Value, Reason: "請補件",
	})
	if err != nil {
		t.Fatalf("查無應回 envelope：%v", err)
	}
	ext, err := s.DecideTaxExtensionForAdmin(context.Background(), &pb.DecideTaxExtensionForAdminRequest{
		ActorAccountId: yAdmin, StoreId: "2685914682", Decision: "APPROVE", Reason: "延長",
	})
	if err != nil {
		t.Fatalf("查無應回 envelope：%v", err)
	}
	a, _ := proto.Marshal(dec)
	b, _ := proto.Marshal(ext)
	if string(a) != string(b) || dec.GetCode() != bizcode.SellerTaxProfileNotFound {
		t.Fatalf("兩支 ADM RPC 的查無出口不一致：%+v / %+v", dec, ext)
	}
}

func TestTaxProfile_StateInvalidReturnsEnvelope(t *testing.T) {
	s := newTaxServer(true, yProfile("SUBMITTED"))
	resp, err := s.SaveSellerTaxProfileDraft(context.Background(), &pb.SaveSellerTaxProfileDraftRequest{
		StoreId: yStoreA, TaxIdentity: &pb.SellerTaxIdentity{LegalName: "改名"},
	})
	if err != nil {
		t.Fatalf("業務錯誤必須走 envelope（GetCode 是 Gateway 唯一的判定依據）：%v", err)
	}
	if resp.GetCode() != bizcode.SellerTaxProfileStateInvalid {
		t.Fatalf("code = %d, want 9321", resp.GetCode())
	}
	if resp.GetData() != nil {
		t.Fatalf("9321 不在 preserveData 清單內，不得帶 data：%+v", resp.GetData())
	}

	s2 := newTaxServer(true, yProfile("DRAFT"))
	dec, err := s2.DecideTaxReviewForAdmin(context.Background(), &pb.DecideTaxReviewForAdminRequest{
		ActorAccountId: yAdmin, StoreId: "2685914682",
		Decision: codemeta.SellerTaxReviewDecisionApproveInvoiceRequired.Value, Reason: "核准",
	})
	if err != nil {
		t.Fatalf("業務錯誤必須走 envelope：%v", err)
	}
	if dec.GetCode() != bizcode.InvoiceTaxDecisionInvalid {
		t.Fatalf("code = %d, want 9348", dec.GetCode())
	}
}

func TestTaxProfile_Submit_CooldownCarriesData(t *testing.T) {
	row := yProfile("REJECTED")
	future := yNow.Add(72 * time.Hour)
	row.CooldownUntil = &future
	s := newTaxServer(true, row)

	resp, err := s.SubmitSellerTaxProfile(context.Background(), &pb.SubmitSellerTaxProfileRequest{
		StoreId: yStoreA, AcceptedTerms: true,
	})
	if err != nil {
		t.Fatalf("冷卻不是錯誤：%v", err)
	}
	if resp.GetCode() != bizcode.SellerTaxReapplyCooldown {
		t.Fatalf("code = %d, want 9324", resp.GetCode())
	}
	if resp.GetData() == nil || resp.GetData().GetReapplyCooldownUntil() == "" {
		t.Fatalf("9324 必須帶 data.reapplyCooldownUntil：%+v", resp.GetData())
	}
}

func TestTaxProfile_Submit_UnacceptedTermsIsEnvelope9325(t *testing.T) {
	s := newTaxServer(true, yProfile("DRAFT"))

	resp, err := s.SubmitSellerTaxProfile(context.Background(), &pb.SubmitSellerTaxProfileRequest{
		StoreId: yStoreA, AcceptedTerms: false,
	})
	if err != nil {
		t.Fatalf("9325 必須走 envelope；回 gRPC error 會被 gateway 變成 5xx：%v", err)
	}
	if resp.GetCode() != bizcode.SellerSelfIssueTermsNotAccepted {
		t.Fatalf("code = %d, want 9325", resp.GetCode())
	}
	if resp.GetMessage() == "" {
		t.Fatal("9325 必須帶 message，前端要顯示它")
	}
}

func TestTaxProfile_Attestation_ExposesCurrentTermsVersion(t *testing.T) {
	d := toSelfIssueAttestation(yProfile("DRAFT"))
	if d.GetCurrentTermsVersion() != usecase.SelfIssueTermsVersion {
		t.Fatalf("current_terms_version = %q，want %q（端點 22 要靠它回送）",
			d.GetCurrentTermsVersion(), usecase.SelfIssueTermsVersion)
	}
	if d.GetTermsVersion() != "" || d.GetEffective() {
		t.Fatalf("未簽過的賣家不得顯示成已簽：%+v", d)
	}

	signed := yProfile("SUBMITTED")
	old, at := "2000-01-01", yNow
	signed.AttestationVersion, signed.AttestedAt = &old, &at
	d2 := toSelfIssueAttestation(signed)
	if d2.GetTermsVersion() != old {
		t.Fatalf("terms_version = %q，want %q（已簽的版本）", d2.GetTermsVersion(), old)
	}
	if d2.GetCurrentTermsVersion() != usecase.SelfIssueTermsVersion {
		t.Fatalf("current_terms_version 被已簽版本蓋掉了：%q", d2.GetCurrentTermsVersion())
	}
}

func TestTaxProfile_AttestationEffective_AnchorsOnReviewStatus(t *testing.T) {
	at := yNow
	v := usecase.SelfIssueTermsVersion

	for _, status := range []string{"SUBMITTED", "UNDER_REVIEW", "SUPPLEMENT_REQUIRED",
		"APPROVED_INVOICE_REQUIRED", "APPROVED_INVOICE_EXEMPT", "REJECTED", "EXPIRED", "REVOKED"} {
		p := yProfile(status)
		p.AttestationVersion, p.AttestedAt = &v, &at
		d := toSelfIssueAttestation(p)
		if d.GetEffective() {
			t.Fatalf("%s：已簽但責任尚未生效，effective 必須是 false（判準是狀態值不是 attested_at）", status)
		}
		if d.GetTermsVersion() != v || d.GetAcceptedAt() == "" {
			t.Fatalf("%s：簽署事實不得因為 effective=false 而消失：%+v", status, d)
		}
	}

	p := yProfile("SELF_ISSUE_PENDING")
	p.AttestationVersion, p.AttestedAt = &v, &at
	if !toSelfIssueAttestation(p).GetEffective() {
		t.Fatal("SELF_ISSUE_PENDING 就是「自行開票責任生效中」，effective 必須是 true")
	}
}

func TestTaxProfile_ContractViolationsAreInvalidArgument(t *testing.T) {
	s := newTaxServer(true, yProfile("UNDER_REVIEW"))

	cases := []struct {
		name string
		run  func() error
	}{
		{"store_id 缺席", func() error {
			_, err := s.SubmitSellerTaxProfile(context.Background(), &pb.SubmitSellerTaxProfileRequest{})
			return err
		}},
		{"expected_version 非數字", func() error {
			_, err := s.SubmitSellerTaxProfile(context.Background(), &pb.SubmitSellerTaxProfileRequest{
				StoreId: yStoreA, ExpectedVersion: "abc",
			})
			return err
		}},
		{"decision 值域外", func() error {
			_, err := s.DecideTaxReviewForAdmin(context.Background(), &pb.DecideTaxReviewForAdminRequest{
				ActorAccountId: yAdmin, StoreId: "2685914682", Decision: "APPROVE_TAXABLE", Reason: "x",
			})
			return err
		}},
		{"REVOKE 缺 confirmed", func() error {
			s2 := newTaxServer(true, yProfile("APPROVED_INVOICE_REQUIRED"))
			_, err := s2.DecideTaxReviewForAdmin(context.Background(), &pb.DecideTaxReviewForAdminRequest{
				ActorAccountId: yAdmin, StoreId: "2685914682",
				Decision: codemeta.SellerTaxReviewDecisionRevoke.Value, Reason: "撤銷",
			})
			return err
		}},
		{"reason 缺席", func() error {
			_, err := s.DecideTaxReviewForAdmin(context.Background(), &pb.DecideTaxReviewForAdminRequest{
				ActorAccountId: yAdmin, StoreId: "2685914682",
				Decision: codemeta.SellerTaxReviewDecisionKeepUnderReview.Value,
			})
			return err
		}},
		{"approval_valid_until 非 RFC3339", func() error {
			_, err := s.DecideTaxReviewForAdmin(context.Background(), &pb.DecideTaxReviewForAdminRequest{
				ActorAccountId: yAdmin, StoreId: "2685914682",
				Decision:           codemeta.SellerTaxReviewDecisionApproveInvoiceRequired.Value,
				Reason:             "核准",
				ApprovalValidUntil: "2027-01-01",
			})
			return err
		}},
		{"送審缺佐證", func() error {
			row := yProfile("DRAFT")
			row.EvidenceObjectKeys = json.RawMessage(`[]`)
			s2 := newTaxServer(true, row)
			_, err := s2.SubmitSellerTaxProfile(context.Background(), &pb.SubmitSellerTaxProfileRequest{
				StoreId: yStoreA, AcceptedTerms: true,
			})
			return err
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("want InvalidArgument，實際 %v（借業務碼會讓前端把契約違規顯示成別的意思）", err)
			}
		})
	}
}

func TestTaxProfile_DecideReturnsStringTypedData(t *testing.T) {
	s := newTaxServer(true, yProfile("APPROVED_INVOICE_REQUIRED"))

	resp, err := s.DecideTaxReviewForAdmin(context.Background(), &pb.DecideTaxReviewForAdminRequest{
		ActorAccountId: yAdmin, StoreId: "2685914682",
		Decision: codemeta.SellerTaxReviewDecisionRevoke.Value, Reason: "撤銷資格", Confirmed: true,
	})
	if err != nil {
		t.Fatalf("Decide 失敗：%v", err)
	}
	d := resp.GetData()
	if d.GetStoreId() != "2685914682" || d.GetAuditLogId() != "42" {
		t.Fatalf("id 欄位必須是 string：%+v", d)
	}
	if d.GetRevokedEffectiveAt() == "" {
		t.Fatalf("REVOKE 必須帶 revokedEffectiveAt：%+v", d)
	}
}
