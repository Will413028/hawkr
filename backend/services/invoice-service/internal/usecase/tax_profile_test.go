package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

const (
	tStoreA  int64 = 2685914682
	tStoreB  int64 = 2632049831
	tIssuerA int64 = 5101
	tProfile int64 = 7101
	tAdmin   int64 = 9001
	tSeller  int64 = 4001
)

var tNow = time.Date(2026, 3, 2, 6, 0, 0, 0, time.UTC)

type tIssuers struct {
	domain.IssuerRepository
	byRef       map[int64]domain.Issuer
	created     []domain.NewIssuer
	displayName []string
}

func newIssuers(refs ...int64) *tIssuers {
	r := &tIssuers{byRef: map[int64]domain.Issuer{}}
	for i, ref := range refs {
		r.byRef[ref] = domain.Issuer{ID: tIssuerA + int64(i), IssuerType: "SELLER", IssuerRefID: ref}
	}
	return r
}

func (r *tIssuers) GetByRef(_ context.Context, _ string, refID int64) (domain.Issuer, error) {
	row, ok := r.byRef[refID]
	if !ok {
		return domain.Issuer{}, pkgerrors.NewBusiness(bizcode.InvoiceProviderAccountNotFound, "not found")
	}
	return row, nil
}

func (r *tIssuers) Create(_ context.Context, in domain.NewIssuer) (domain.Issuer, bool, error) {
	r.created = append(r.created, in)
	if _, dup := r.byRef[in.IssuerRefID]; dup {
		return domain.Issuer{}, false, nil
	}
	row := domain.Issuer{ID: in.ID, IssuerType: in.IssuerType, IssuerRefID: in.IssuerRefID, DisplayName: in.DisplayName}
	r.byRef[in.IssuerRefID] = row
	return row, true, nil
}

func (r *tIssuers) UpdateDisplayName(_ context.Context, _ int64, name string, _ time.Time) (bool, error) {
	r.displayName = append(r.displayName, name)
	return true, nil
}

type tProfiles struct {
	domain.SellerTaxProfileRepository
	byIssuer    map[int64]domain.SellerTaxProfile
	created     int
	casFails    bool
	submitCalls int
	resetCalls  int
}

func newProfiles(rows ...domain.SellerTaxProfile) *tProfiles {
	r := &tProfiles{byIssuer: map[int64]domain.SellerTaxProfile{}}
	for _, row := range rows {
		r.byIssuer[row.IssuerID] = row
	}
	return r
}

func (r *tProfiles) GetByIssuer(_ context.Context, issuerID int64) (domain.SellerTaxProfile, error) {
	row, ok := r.byIssuer[issuerID]
	if !ok {
		return domain.SellerTaxProfile{}, pkgerrors.NewBusiness(bizcode.SellerTaxProfileNotFound, "not found")
	}
	return row, nil
}

func (r *tProfiles) GetByID(_ context.Context, id int64) (domain.SellerTaxProfile, error) {
	for _, row := range r.byIssuer {
		if row.ID == id {
			return row, nil
		}
	}
	return domain.SellerTaxProfile{}, pkgerrors.NewBusiness(bizcode.SellerTaxProfileNotFound, "not found")
}

func (r *tProfiles) ConfirmReceiptAuthorization(_ context.Context, in domain.ConfirmReceiptAuthorization) (bool, error) {
	if r.casFails {
		return false, nil
	}
	for issuerID, row := range r.byIssuer {
		if row.ID != in.ID {
			continue
		}
		if row.ReviewStatus != codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value {
			return false, nil
		}
		if row.Version != in.ExpectedVersion {
			return false, nil
		}
		row.ReceiptAuthorizedAt = in.AuthorizedAt
		row.ReceiptConsentVersion = in.ConsentVersion
		row.Version++
		r.byIssuer[issuerID] = row
		return true, nil
	}
	return false, nil
}

func (r *tProfiles) Create(_ context.Context, id, issuerID int64, now time.Time) (domain.SellerTaxProfile, bool, error) {
	if _, dup := r.byIssuer[issuerID]; dup {
		return domain.SellerTaxProfile{}, false, nil
	}
	r.created++
	row := domain.SellerTaxProfile{
		ID: id, IssuerID: issuerID,
		ReviewStatus:            codemeta.SellerTaxReviewStatusDraft.Value,
		ClaimedObligation:       codemeta.SellerTaxObligationUnknown.Value,
		EvidenceObjectKeys:      json.RawMessage(`[]`),
		DefaultTaxCategory:      1,
		PendingOrderLimitCount:  50,
		PendingOrderLimitAmount: 100000,
		CreatedAt:               now, UpdatedAt: now,
	}
	r.byIssuer[issuerID] = row
	return row, true, nil
}

func (r *tProfiles) mutate(id int64, guard func(domain.SellerTaxProfile) bool, fn func(*domain.SellerTaxProfile)) bool {
	if r.casFails {
		return false
	}
	for k, row := range r.byIssuer {
		if row.ID != id {
			continue
		}
		if !guard(row) {
			return false
		}
		fn(&row)
		row.Version++
		r.byIssuer[k] = row
		return true
	}
	return false
}

func (r *tProfiles) ResetToDraft(_ context.Context, id int64, now time.Time) (bool, error) {
	r.resetCalls++
	return r.mutate(id, func(p domain.SellerTaxProfile) bool {
		return (p.ReviewStatus == "REJECTED" || p.ReviewStatus == "EXPIRED") &&
			(p.CooldownUntil == nil || !p.CooldownUntil.After(now))
	}, func(p *domain.SellerTaxProfile) {
		p.ReviewStatus = "DRAFT"
		p.SubmittedAt, p.PendingValidUntil, p.CooldownUntil = nil, nil, nil
		p.ExtensionCount = 0
	}), nil
}

func (r *tProfiles) UpdateDraft(_ context.Context, in domain.UpdateSellerTaxDraft) (bool, error) {
	keys, _ := json.Marshal(in.EvidenceObjectKeys)
	return r.mutate(in.ID, func(p domain.SellerTaxProfile) bool {
		return p.ReviewStatus == "DRAFT" && p.Version == in.ExpectedVersion
	}, func(p *domain.SellerTaxProfile) {
		p.ClaimedObligation = in.ClaimedObligation
		p.EntityTaxType, p.LegalName = snil(in.EntityTaxType), snil(in.LegalName)
		p.TaxID, p.ResponsiblePerson = snil(in.TaxID), snil(in.ResponsiblePerson)
		p.BusinessAddress = snil(in.BusinessAddress)
		p.EvidenceObjectKeys = keys
	}), nil
}

func (r *tProfiles) Submit(_ context.Context, id, ver int64, attestationVersion string, attestedBy int64, until, now time.Time) (bool, error) {
	r.submitCalls++
	return r.mutate(id, func(p domain.SellerTaxProfile) bool {
		return p.ReviewStatus == "DRAFT" && p.Version == ver
	}, func(p *domain.SellerTaxProfile) {
		p.ReviewStatus = "SUBMITTED"
		n, u := now, until
		p.SubmittedAt, p.PendingValidUntil = &n, &u
		if attestationVersion != "" {
			v, at := attestationVersion, now
			p.AttestationVersion, p.AttestedAt = &v, &at
			if attestedBy != 0 {
				by := attestedBy
				p.AttestedByAccountID = &by
			}
		}
	}), nil
}

func (r *tProfiles) Attest(_ context.Context, id, ver int64, version string, attestedBy int64, now time.Time) (bool, error) {
	return r.mutate(id, func(p domain.SellerTaxProfile) bool {
		return p.ReviewStatus == "SUBMITTED" && p.Version == ver
	}, func(p *domain.SellerTaxProfile) {
		p.ReviewStatus = "SELF_ISSUE_PENDING"
		v, n := version, now
		p.AttestationVersion, p.AttestedAt = &v, &n
		if attestedBy != 0 {
			by := attestedBy
			p.AttestedByAccountID = &by
		}
	}), nil
}

func (r *tProfiles) RequestSupplement(_ context.Context, id, ver int64, note string, _ time.Time) (bool, error) {
	return r.mutate(id, func(p domain.SellerTaxProfile) bool {
		return p.ReviewStatus == "UNDER_REVIEW" && p.Version == ver
	}, func(p *domain.SellerTaxProfile) {
		p.ReviewStatus = "SUPPLEMENT_REQUIRED"
		p.ReviewNote = snil(note)
	}), nil
}

func (r *tProfiles) Approve(_ context.Context, in domain.ApproveSellerTaxProfile) (bool, error) {
	for _, row := range r.byIssuer {
		if row.ID != in.ID {
			continue
		}
		switch in.NextStatus {
		case codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value:
			if row.TaxID == nil || row.LegalName == nil {
				return false, fmt.Errorf("tProfiles: 違反 chk_stp_required_needs_taxid "+
					"（真實 DB 回 SQLSTATE 23514 並讓整個交易 rollback）：tax_id=%v legal_name=%v",
					row.TaxID, row.LegalName)
			}
		case codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value:
			if row.TaxID != nil {
				return false, fmt.Errorf("tProfiles: 違反 chk_stp_exempt_no_taxid "+
					"（真實 DB 回 SQLSTATE 23514 並讓整個交易 rollback）：tax_id=%v", *row.TaxID)
			}
		}
	}
	return r.mutate(in.ID, func(p domain.SellerTaxProfile) bool {
		return (p.ReviewStatus == "UNDER_REVIEW" || p.ReviewStatus == "SELF_ISSUE_PENDING") &&
			p.Version == in.ExpectedVersion
	}, func(p *domain.SellerTaxProfile) {
		p.ReviewStatus = in.NextStatus
		n, u := in.Now, in.ApprovalValidUntil
		p.ApprovedAt, p.ApprovalValidUntil, p.CooldownUntil = &n, &u, nil
		p.ReceiptApprovalBasisKey, p.ReceiptApprovalBasisAssetID = in.ApprovalBasisKey, in.ApprovalBasisAssetID
	}), nil
}

func (r *tProfiles) Reject(_ context.Context, id, ver int64, note string, cooldown, _ time.Time) (bool, error) {
	return r.mutate(id, func(p domain.SellerTaxProfile) bool {
		return (p.ReviewStatus == "UNDER_REVIEW" || p.ReviewStatus == "SELF_ISSUE_PENDING") && p.Version == ver
	}, func(p *domain.SellerTaxProfile) {
		p.ReviewStatus = "REJECTED"
		c := cooldown
		p.CooldownUntil, p.ReviewNote = &c, snil(note)
	}), nil
}

func (r *tProfiles) ExtendPending(_ context.Context, id, ver int64, until time.Time, note string, _ time.Time) (bool, error) {
	return r.mutate(id, func(p domain.SellerTaxProfile) bool {
		return p.ReviewStatus == "SELF_ISSUE_PENDING" && p.ExtensionCount == 0 && p.Version == ver
	}, func(p *domain.SellerTaxProfile) {
		u := until
		p.PendingValidUntil, p.ExtensionCount, p.ReviewNote = &u, 1, snil(note)
	}), nil
}

func (r *tProfiles) ReopenReview(_ context.Context, id, ver int64, reason string, _ time.Time) (bool, error) {
	return r.mutate(id, func(p domain.SellerTaxProfile) bool {
		switch p.ReviewStatus {
		case "EXPIRED", "APPROVED_INVOICE_REQUIRED", "APPROVED_INVOICE_EXEMPT", "REVOKED":
			return p.Version == ver
		}
		return false
	}, func(p *domain.SellerTaxProfile) {
		p.ReviewStatus = "UNDER_REVIEW"
		p.RecheckReason, p.CooldownUntil = snil(reason), nil
	}), nil
}

func (r *tProfiles) Revoke(_ context.Context, id, ver int64, note string, _ time.Time) (bool, error) {
	return r.mutate(id, func(p domain.SellerTaxProfile) bool {
		return (p.ReviewStatus == "APPROVED_INVOICE_REQUIRED" || p.ReviewStatus == "APPROVED_INVOICE_EXEMPT") &&
			p.Version == ver
	}, func(p *domain.SellerTaxProfile) {
		p.ReviewStatus = "REVOKED"
		p.ReviewNote = snil(note)
	}), nil
}

func (r *tProfiles) KeepUnderReview(_ context.Context, id, ver int64, note string, _ time.Time) (bool, error) {
	return r.mutate(id, func(p domain.SellerTaxProfile) bool {
		return p.ReviewStatus == "UNDER_REVIEW" && p.Version == ver
	}, func(p *domain.SellerTaxProfile) { p.ReviewNote = snil(note) }), nil
}

type tAudit struct {
	domain.AuditRepository
	history []domain.NewStatusHistoryEntry
	admin   []domain.NewAdminAuditLogEntry
	nextID  int64
}

func (r *tAudit) AppendStatusHistory(_ context.Context, in domain.NewStatusHistoryEntry) error {
	r.history = append(r.history, in)
	return nil
}

func (r *tAudit) AppendAdminAuditLog(_ context.Context, in domain.NewAdminAuditLogEntry) (int64, error) {
	r.admin = append(r.admin, in)
	r.nextID++
	return r.nextID, nil
}

type tOutbox struct {
	domain.OutboxRepository
	events []domain.NewOutboxEvent
}

func (r *tOutbox) Insert(_ context.Context, in domain.NewOutboxEvent) (domain.OutboxEvent, error) {
	r.events = append(r.events, in)
	return domain.OutboxEvent{}, nil
}

type tEvidence struct {
	keys     []string
	assetIDs []string
	err      error
	calls    int
	released int
}

func (f *tEvidence) FinalizeEvidence(_ context.Context, tokens []string, _ int64) ([]string, []string, error) {
	if len(tokens) == 0 {
		return nil, nil, nil
	}
	f.calls++
	if f.err != nil {
		return nil, nil, f.err
	}
	return f.keys, f.assetIDs, nil
}

func (f *tEvidence) ReleaseEvidence(context.Context, int64, []string) error {
	f.released++
	return nil
}

func snil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type tEnv struct {
	uc       *TaxProfile
	issuers  *tIssuers
	profiles *tProfiles
	audit    *tAudit
	outbox   *tOutbox
	evidence *tEvidence
}

func newTaxEnv(t *testing.T, rows ...domain.SellerTaxProfile) *tEnv {
	t.Helper()
	e := &tEnv{
		issuers:  newIssuers(tStoreA),
		profiles: newProfiles(rows...),
		audit:    &tAudit{},
		outbox:   &tOutbox{},
		evidence: &tEvidence{},
	}
	seq := int64(0)
	e.uc = NewTaxProfile(directTx{}, e.issuers, e.profiles, e.audit, e.outbox, e.evidence,
		func() int64 { seq++; return 90000 + seq }, nil).
		WithClock(func() time.Time { return tNow })
	return e
}

func profileAt(status string) domain.SellerTaxProfile {
	entity, legal, taxID := "COMPANY", "範例生鮮股份有限公司", "12345678"
	person, addr := "王小明", "台北市信義區市府路1號"
	deadline := tNow.Add(30 * 24 * time.Hour)
	submitted := tNow.Add(-30 * 24 * time.Hour)
	return domain.SellerTaxProfile{
		ID: tProfile, IssuerID: tIssuerA, ReviewStatus: status,
		ClaimedObligation: codemeta.SellerTaxObligationRequired.Value,
		EntityTaxType:     &entity, LegalName: &legal, TaxID: &taxID,
		ResponsiblePerson: &person, BusinessAddress: &addr,
		DefaultTaxCategory: 1,
		EvidenceObjectKeys: json.RawMessage(`["secure/certification/1/a.pdf"]`),
		SubmittedAt:        &submitted, PendingValidUntil: &deadline,
		PendingOrderLimitCount: 50, PendingOrderLimitAmount: 100000,
	}
}

func wantBiz(t *testing.T, err error, code int32) {
	t.Helper()
	if err == nil {
		t.Fatalf("預期業務碼 %d，實際成功——rows=0 被當成成功往下走就是靜默失敗", code)
	}
	var de *pkgerrors.DomainError
	if !errors.As(err, &de) || int32(de.Code) != code {
		t.Fatalf("預期業務碼 %d，實際 %v", code, err)
	}
}

func TestTaxProfile_SaveDraft_CreatesIssuerAndProfile(t *testing.T) {
	e := newTaxEnv(t)
	delete(e.issuers.byRef, tStoreA)
	e.evidence.keys = []string{"secure/certification/1/a.pdf"}
	e.evidence.assetIDs = []string{"555"}

	view, err := e.uc.SaveDraft(context.Background(), SaveTaxDraftInput{
		StoreID: tStoreA, ExpectedVersion: 0,
		EntityType: "COMPANY", TaxID: "12345678", LegalName: "範例生鮮股份有限公司",
		ResponsibleName: "王小明", AddressCity: "台北市", AddressDistrict: "信義區", AddressDetail: "市府路1號",
		ClaimedStatus:        codemeta.SellerTaxObligationRequired.Value,
		EvidenceStagedTokens: []string{"tok-1"},
	})
	if err != nil {
		t.Fatalf("SaveDraft 失敗：%v", err)
	}
	if view.Profile.ReviewStatus != "DRAFT" {
		t.Fatalf("status = %s，want DRAFT", view.Profile.ReviewStatus)
	}
	if e.profiles.created != 1 || len(e.issuers.created) != 1 {
		t.Fatalf("issuer/profile 建列次數 = %d/%d，want 1/1", len(e.issuers.created), e.profiles.created)
	}
	if len(e.issuers.displayName) != 1 || e.issuers.displayName[0] != "範例生鮮股份有限公司" {
		t.Fatalf("display_name 沒有同步成法定名稱：%v", e.issuers.displayName)
	}
	if got := view.Profile.EvidenceKeys(); len(got) != 1 {
		t.Fatalf("evidence_object_keys = %v，want 換發後的 1 筆", got)
	}
	if e.evidence.released != 1 {
		t.Fatalf("ReleaseEvidence 呼叫 %d 次，want 1", e.evidence.released)
	}
}

func TestTaxProfile_SaveDraft_RejectsForeignEvidenceKeyBeforeFinalize(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))

	_, err := e.uc.SaveDraft(context.Background(), SaveTaxDraftInput{
		StoreID: tStoreA, ExpectedVersion: 0,
		EvidenceObjectKeys:   []string{"secure/certification/999/other.pdf"},
		EvidenceStagedTokens: []string{"tok-1"},
	})
	if !errors.Is(err, ErrTaxEvidenceNotOwned) {
		t.Fatalf("預期 ErrTaxEvidenceNotOwned，實際 %v", err)
	}
	if e.evidence.calls != 0 {
		t.Fatalf("越權請求不得觸發換發，實際呼叫 %d 次", e.evidence.calls)
	}
}

func TestTaxProfile_SaveDraft_StateInvalid(t *testing.T) {
	e := newTaxEnv(t, profileAt("SUBMITTED"))
	before := e.profiles.byIssuer[tIssuerA]

	_, err := e.uc.SaveDraft(context.Background(), SaveTaxDraftInput{
		StoreID: tStoreA, ExpectedVersion: 0, LegalName: "改個名字",
	})
	wantBiz(t, err, bizcode.SellerTaxProfileStateInvalid)
	after := e.profiles.byIssuer[tIssuerA]
	if after.Version != before.Version || derefString(after.LegalName) != derefString(before.LegalName) {
		t.Fatalf("守衛不成立時資料被改動了：%+v → %+v", before, after)
	}
}

func TestTaxProfile_SaveDraft_VersionConflict(t *testing.T) {
	row := profileAt("DRAFT")
	row.Version = 3
	e := newTaxEnv(t, row)

	_, err := e.uc.SaveDraft(context.Background(), SaveTaxDraftInput{StoreID: tStoreA, ExpectedVersion: 2})
	wantBiz(t, err, bizcode.SellerTaxProfileVersionConflict)
	if e.profiles.byIssuer[tIssuerA].Version != 3 {
		t.Fatal("版本衝突時不得寫入")
	}
}

func TestTaxProfile_SaveDraft_FinalizeFailureWritesNothing(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))
	e.evidence.err = errors.New("media down")
	before := e.profiles.byIssuer[tIssuerA]

	_, err := e.uc.SaveDraft(context.Background(), SaveTaxDraftInput{
		StoreID: tStoreA, ExpectedVersion: 0, EvidenceStagedTokens: []string{"tok-1"},
	})
	if err == nil {
		t.Fatal("換發失敗必須中止整個請求")
	}
	if e.profiles.byIssuer[tIssuerA].Version != before.Version {
		t.Fatal("換發失敗時不得寫 DB")
	}
}

func TestTaxProfile_Submit_DraftToSubmitted(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))

	res, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{StoreID: tStoreA, AcceptedTerms: true})
	if err != nil {
		t.Fatalf("Submit 失敗：%v", err)
	}
	if res.CooldownBlocked {
		t.Fatal("DRAFT 送審不該被冷卻擋下")
	}
	p := res.View.Profile
	if p.ReviewStatus != "SUBMITTED" {
		t.Fatalf("status = %s，want SUBMITTED", p.ReviewStatus)
	}
	if p.SubmittedAt == nil || !p.SubmittedAt.Equal(tNow) {
		t.Fatalf("submitted_at = %v，want %v", p.SubmittedAt, tNow)
	}
	if p.PendingValidUntil == nil || !p.PendingValidUntil.Equal(tNow.Add(taxSubmitWindow)) {
		t.Fatalf("pending_valid_until = %v，want %v", p.PendingValidUntil, tNow.Add(taxSubmitWindow))
	}
}

func TestTaxProfile_Submit_RequiresEvidence(t *testing.T) {
	row := profileAt("DRAFT")
	row.EvidenceObjectKeys = json.RawMessage(`[]`)
	e := newTaxEnv(t, row)

	_, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{StoreID: tStoreA, AcceptedTerms: true})
	if !errors.Is(err, ErrTaxEvidenceRequired) {
		t.Fatalf("預期 ErrTaxEvidenceRequired，實際 %v", err)
	}
	if e.profiles.byIssuer[tIssuerA].ReviewStatus != "DRAFT" {
		t.Fatal("守衛不成立時狀態不得改變")
	}
}

func TestTaxProfile_Submit_RequiresCompleteIdentity(t *testing.T) {
	row := profileAt("DRAFT")
	row.LegalName = nil
	e := newTaxEnv(t, row)

	_, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{StoreID: tStoreA, AcceptedTerms: true})
	if !errors.Is(err, ErrTaxIdentityIncomplete) {
		t.Fatalf("預期 ErrTaxIdentityIncomplete，實際 %v", err)
	}
}

func TestTaxProfile_Submit_ReapplyAfterCooldown(t *testing.T) {
	row := profileAt("REJECTED")
	past := tNow.Add(-time.Hour)
	row.CooldownUntil = &past
	e := newTaxEnv(t, row)

	res, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{StoreID: tStoreA, AcceptedTerms: true})
	if err != nil {
		t.Fatalf("重申失敗：%v", err)
	}
	if res.View.Profile.ReviewStatus != "SUBMITTED" {
		t.Fatalf("status = %s，want SUBMITTED", res.View.Profile.ReviewStatus)
	}
	if len(e.audit.history) != 2 {
		t.Fatalf("狀態歷程 %d 筆，want 2（T01 ＋ T02）", len(e.audit.history))
	}
}

func TestTaxProfile_Submit_CooldownBlocked(t *testing.T) {
	row := profileAt("REJECTED")
	future := tNow.Add(3 * 24 * time.Hour)
	row.CooldownUntil = &future
	e := newTaxEnv(t, row)

	res, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{StoreID: tStoreA, AcceptedTerms: true})
	if err != nil {
		t.Fatalf("冷卻不是錯誤，應回 9324 ＋ data：%v", err)
	}
	if !res.CooldownBlocked {
		t.Fatal("冷卻未到卻沒有被擋下——被駁回的賣家可以立刻無限重送")
	}
	if res.View.Profile.CooldownUntil == nil {
		t.Fatal("9324 的 data 必須帶得出 reapplyCooldownUntil，否則賣家不知道何時可再試")
	}
	if e.profiles.byIssuer[tIssuerA].ReviewStatus != "REJECTED" {
		t.Fatal("冷卻擋下時狀態不得改變")
	}
}

func TestTaxProfile_Submit_ForeignStoreIsNotFound(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))
	_, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{StoreID: tStoreB, AcceptedTerms: true})
	wantBiz(t, err, bizcode.SellerTaxProfileNotFound)
}

func TestTaxProfile_Submit_AcceptedTermsRecordsAttestation(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))

	res, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{
		StoreID: tStoreA, AcceptedTerms: true,
	})
	if err != nil {
		t.Fatalf("Submit 失敗：%v", err)
	}
	p := res.View.Profile
	if p.ReviewStatus != "SUBMITTED" {
		t.Fatalf("status = %s，want SUBMITTED", p.ReviewStatus)
	}
	if p.AttestationVersion == nil || *p.AttestationVersion != SelfIssueTermsVersion {
		t.Fatalf("attestation_version = %v，want %q——送審成功但條款沒簽，"+
			"§6.1.7／§8 的保證是假的", p.AttestationVersion, SelfIssueTermsVersion)
	}
	if p.AttestedAt == nil || !p.AttestedAt.Equal(tNow) {
		t.Fatalf("attested_at = %v，want %v", p.AttestedAt, tNow)
	}
	if len(e.audit.history) != 1 || e.audit.history[0].ReasonDetail == nil ||
		*e.audit.history[0].ReasonDetail != SelfIssueTermsVersion {
		t.Fatalf("送審歷程沒有留下條款版本，稽核事後查不到簽了哪一版：%+v", e.audit.history)
	}
}

func TestTaxProfile_Submit_RecordsSigningAccount(t *testing.T) {
	const actor int64 = 4242
	e := newTaxEnv(t, profileAt("DRAFT"))

	if _, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{
		StoreID: tStoreA, AcceptedTerms: true, AcceptedByAccountID: actor,
	}); err != nil {
		t.Fatalf("Submit 失敗：%v", err)
	}
	if len(e.audit.history) != 1 {
		t.Fatalf("歷程筆數 = %d，want 1：%+v", len(e.audit.history), e.audit.history)
	}
	got := e.audit.history[0].ActorAccountID
	if got == nil || *got != actor {
		t.Fatalf("送審歷程的 actor_account_id = %v，want %d —— 條款是自然人的意思表示，"+
			"查不到人的簽署記錄在爭議時舉不出主體", got, actor)
	}

	e2 := newTaxEnv(t, profileAt("DRAFT"))
	if _, err := e2.uc.Submit(context.Background(), SubmitTaxProfileInput{
		StoreID: tStoreA, AcceptedTerms: true,
	}); err != nil {
		t.Fatalf("Submit 失敗：%v", err)
	}
	if a := e2.audit.history[0].ActorAccountID; a != nil {
		t.Fatalf("無身分時 actor 應為 NULL，實際 %d（像是被 store_id 頂替了）", *a)
	}
}

func TestTaxProfile_Submit_AttestationIsWrittenInTheSameStatement(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))

	if _, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{
		StoreID: tStoreA, AcceptedTerms: true,
	}); err != nil {
		t.Fatalf("Submit 失敗：%v", err)
	}
	if e.profiles.submitCalls != 1 {
		t.Fatalf("profiles.Submit 被呼叫 %d 次，want 1（拆成兩句就不是同一句了）",
			e.profiles.submitCalls)
	}
	row := e.profiles.byIssuer[tIssuerA]
	if row.ReviewStatus == "SUBMITTED" && (row.AttestationVersion == nil || row.AttestedAt == nil) {
		t.Fatal("列已是 SUBMITTED 但條款兩欄為空——不變式破了：" +
			"這正是「同一交易內兩句」在中途失敗時會留下的狀態")
	}
}

func TestTaxProfile_Submit_RejectsUnacceptedTerms(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))
	before := e.profiles.byIssuer[tIssuerA]

	_, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{
		StoreID: tStoreA, AcceptedTerms: false,
	})
	wantBiz(t, err, bizcode.SellerSelfIssueTermsNotAccepted)

	after := e.profiles.byIssuer[tIssuerA]
	if after.ReviewStatus != before.ReviewStatus || after.Version != before.Version {
		t.Fatalf("9325 擋下時狀態不得改變：%s(v%d) → %s(v%d)",
			before.ReviewStatus, before.Version, after.ReviewStatus, after.Version)
	}
	if after.AttestationVersion != nil || after.AttestedAt != nil {
		t.Fatalf("未同意卻寫了條款記錄：%+v", after)
	}
	if e.profiles.submitCalls != 0 || e.profiles.resetCalls != 0 {
		t.Fatalf("未同意的請求不得觸及 repo：submit=%d reset=%d",
			e.profiles.submitCalls, e.profiles.resetCalls)
	}
	if len(e.audit.history) != 0 {
		t.Fatalf("未同意的請求不得留下狀態歷程：%+v", e.audit.history)
	}
}

func TestTaxProfile_Submit_UnacceptedTermsDoesNotResetRejected(t *testing.T) {
	row := profileAt("REJECTED")
	past := tNow.Add(-time.Hour)
	row.CooldownUntil = &past
	e := newTaxEnv(t, row)

	_, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{
		StoreID: tStoreA, AcceptedTerms: false,
	})
	wantBiz(t, err, bizcode.SellerSelfIssueTermsNotAccepted)

	if e.profiles.resetCalls != 0 {
		t.Fatalf("未同意條款卻已執行 T01 ResetToDraft（%d 次）——"+
			"9325 的判定被挪進交易內了", e.profiles.resetCalls)
	}
	if e.profiles.byIssuer[tIssuerA].ReviewStatus != "REJECTED" {
		t.Fatal("狀態不得改變")
	}
}

func TestTaxProfile_Submit_ThenAttestStillReachesSelfIssuePending(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))

	if _, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{
		StoreID: tStoreA, AcceptedTerms: true,
	}); err != nil {
		t.Fatalf("Submit 失敗：%v", err)
	}
	view, err := e.uc.AcceptAttestation(context.Background(), AcceptAttestationInput{
		StoreID: tStoreA, AcceptedByAccountID: tSeller,
		TermsVersion: SelfIssueTermsVersion, Accepted: true,
	})
	if err != nil {
		t.Fatalf("端點 19 之後 T04 應仍可用（補簽路徑）：%v", err)
	}
	if view.Profile.ReviewStatus != "SELF_ISSUE_PENDING" {
		t.Fatalf("status = %s，want SELF_ISSUE_PENDING", view.Profile.ReviewStatus)
	}
}

func TestTaxProfile_AcceptAttestation_RejectsStaleTermsVersion(t *testing.T) {
	e := newTaxEnv(t, profileAt("SUBMITTED"))

	_, err := e.uc.AcceptAttestation(context.Background(), AcceptAttestationInput{
		StoreID: tStoreA, TermsVersion: "2000-01-01", Accepted: true,
	})
	if !errors.Is(err, ErrTaxTermsVersionStale) {
		t.Fatalf("預期 ErrTaxTermsVersionStale，實際 %v", err)
	}
	if e.profiles.byIssuer[tIssuerA].AttestedAt != nil {
		t.Fatal("版本不符時不得寫入 attested_at")
	}
}

func TestTaxProfile_SaveDraft_RecordsActorOnCreation(t *testing.T) {
	const actor int64 = 5151
	e := newTaxEnv(t)
	delete(e.issuers.byRef, tStoreA)

	if _, err := e.uc.SaveDraft(context.Background(), SaveTaxDraftInput{
		StoreID: tStoreA, ExpectedVersion: 0,
		EntityType: "COMPANY", TaxID: "12345678", LegalName: "範例生鮮股份有限公司",
		ResponsibleName: "王小明", AddressCity: "台北市", AddressDistrict: "信義區",
		AddressDetail:    "市府路1號",
		ClaimedStatus:    codemeta.SellerTaxObligationRequired.Value,
		SavedByAccountID: actor,
	}); err != nil {
		t.Fatalf("SaveDraft 失敗：%v", err)
	}
	if len(e.audit.history) == 0 {
		t.Fatal("建列沒留歷程")
	}
	got := e.audit.history[0].ActorAccountID
	if got == nil || *got != actor {
		t.Fatalf("SELLER_TAX_DRAFT_CREATED 的 actor_account_id = %v，want %d"+
			"——稅籍資料被誰改過是 5 年稽核軌跡的一部分", got, actor)
	}

	e2 := newTaxEnv(t)
	delete(e2.issuers.byRef, tStoreA)
	if _, err := e2.uc.SaveDraft(context.Background(), SaveTaxDraftInput{
		StoreID: tStoreA, ExpectedVersion: 0,
		EntityType: "COMPANY", TaxID: "12345678", LegalName: "範例生鮮股份有限公司",
		ResponsibleName: "王小明", AddressCity: "台北市", AddressDistrict: "信義區",
		AddressDetail: "市府路1號",
		ClaimedStatus: codemeta.SellerTaxObligationRequired.Value,
	}); err != nil {
		t.Fatalf("SaveDraft 失敗：%v", err)
	}
	if len(e2.audit.history) > 0 && e2.audit.history[0].ActorAccountID != nil {
		t.Fatalf("沒有可信身分時應記 NULL，實得 %v", *e2.audit.history[0].ActorAccountID)
	}
}

func TestTaxProfile_RequestExtension_RecordsActor(t *testing.T) {
	const actor int64 = 5252
	e := newTaxEnv(t, profileAt("SELF_ISSUE_PENDING"))

	if _, err := e.uc.RequestExtension(context.Background(), RequestTaxExtensionInput{
		StoreID: tStoreA, Reason: "會計師還在準備文件", RequestedByAccountID: actor,
	}); err != nil {
		t.Fatalf("RequestExtension 失敗：%v", err)
	}
	if len(e.audit.history) != 1 {
		t.Fatalf("歷程筆數 = %d，want 1", len(e.audit.history))
	}
	got := e.audit.history[0].ActorAccountID
	if got == nil || *got != actor {
		t.Fatalf("SELLER_TAX_EXTENSION_REQUESTED 的 actor_account_id = %v，want %d"+
			"——延長把補件期限往後推最多 30 天，是誰推的必須查得到", got, actor)
	}
}

func TestTaxProfile_RequestExtension_RecordsHistoryWithoutStateChange(t *testing.T) {
	e := newTaxEnv(t, profileAt("SELF_ISSUE_PENDING"))
	before := e.profiles.byIssuer[tIssuerA]

	view, err := e.uc.RequestExtension(context.Background(), RequestTaxExtensionInput{
		StoreID: tStoreA, Reason: "會計師還在準備文件",
	})
	if err != nil {
		t.Fatalf("RequestExtension 失敗：%v", err)
	}
	after := e.profiles.byIssuer[tIssuerA]
	if after.Version != before.Version || after.ExtensionCount != 0 ||
		!after.PendingValidUntil.Equal(*before.PendingValidUntil) {
		t.Fatalf("賣家申請不得改動 profile：%+v → %+v", before, after)
	}
	if len(e.audit.history) != 1 || e.audit.history[0].ReasonCode == nil ||
		*e.audit.history[0].ReasonCode != taxReasonExtensionRequested {
		t.Fatalf("申請沒有留痕，ADM 看不到這件事：%+v", e.audit.history)
	}
	if view.Profile.ReviewStatus != "SELF_ISSUE_PENDING" {
		t.Fatalf("status = %s", view.Profile.ReviewStatus)
	}
}

func TestTaxProfile_RequestExtension_AlreadyUsed(t *testing.T) {
	row := profileAt("SELF_ISSUE_PENDING")
	row.ExtensionCount = 1
	e := newTaxEnv(t, row)

	_, err := e.uc.RequestExtension(context.Background(), RequestTaxExtensionInput{
		StoreID: tStoreA, Reason: "再給我一次",
	})
	wantBiz(t, err, bizcode.SellerTaxExtensionAlreadyUsed)
}

func TestTaxProfile_RequestExtension_StateInvalid(t *testing.T) {
	e := newTaxEnv(t, profileAt("UNDER_REVIEW"))
	_, err := e.uc.RequestExtension(context.Background(), RequestTaxExtensionInput{
		StoreID: tStoreA, Reason: "想延長",
	})
	wantBiz(t, err, bizcode.SellerTaxProfileStateInvalid)
}

func TestTaxProfile_RequestExtension_RequiresReason(t *testing.T) {
	e := newTaxEnv(t, profileAt("SELF_ISSUE_PENDING"))
	_, err := e.uc.RequestExtension(context.Background(), RequestTaxExtensionInput{StoreID: tStoreA})
	if !errors.Is(err, ErrTaxReasonRequired) {
		t.Fatalf("預期 ErrTaxReasonRequired，實際 %v", err)
	}
}

func TestTaxProfile_AcceptAttestation_SubmittedToSelfIssuePending(t *testing.T) {
	e := newTaxEnv(t, profileAt("SUBMITTED"))
	before := e.profiles.byIssuer[tIssuerA]

	view, err := e.uc.AcceptAttestation(context.Background(), AcceptAttestationInput{
		StoreID: tStoreA, AcceptedByAccountID: tSeller, TermsVersion: SelfIssueTermsVersion, Accepted: true,
	})
	if err != nil {
		t.Fatalf("AcceptAttestation 失敗：%v", err)
	}
	if view.Profile.ReviewStatus != "SELF_ISSUE_PENDING" {
		t.Fatalf("status = %s，want SELF_ISSUE_PENDING", view.Profile.ReviewStatus)
	}
	if !view.Profile.PendingValidUntil.Equal(*before.PendingValidUntil) {
		t.Fatalf("pending_valid_until 被重算了：%v → %v", before.PendingValidUntil, view.Profile.PendingValidUntil)
	}
	if len(e.audit.history) != 1 || e.audit.history[0].ActorAccountID == nil ||
		*e.audit.history[0].ActorAccountID != tSeller {
		t.Fatalf("條款接受人沒有留痕：%+v", e.audit.history)
	}
}

func TestTaxProfile_AcceptAttestation_StateInvalid(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))
	before := e.profiles.byIssuer[tIssuerA]

	_, err := e.uc.AcceptAttestation(context.Background(), AcceptAttestationInput{
		StoreID: tStoreA, TermsVersion: SelfIssueTermsVersion, Accepted: true,
	})
	wantBiz(t, err, bizcode.SellerTaxProfileStateInvalid)
	after := e.profiles.byIssuer[tIssuerA]
	if after.Version != before.Version || after.AttestedAt != nil {
		t.Fatalf("守衛不成立時不得寫入 attested_at：%+v", after)
	}
}

func TestTaxProfile_AcceptAttestation_RejectsUnaccepted(t *testing.T) {
	e := newTaxEnv(t, profileAt("SUBMITTED"))
	_, err := e.uc.AcceptAttestation(context.Background(), AcceptAttestationInput{
		StoreID: tStoreA, TermsVersion: SelfIssueTermsVersion, Accepted: false,
	})
	if !errors.Is(err, ErrTaxTermsNotAccepted) {
		t.Fatalf("預期 ErrTaxTermsNotAccepted，實際 %v", err)
	}
	_, err = e.uc.AcceptAttestation(context.Background(), AcceptAttestationInput{
		StoreID: tStoreA, Accepted: true,
	})
	if !errors.Is(err, ErrTaxTermsVersionInvalid) {
		t.Fatalf("預期 ErrTaxTermsVersionInvalid，實際 %v", err)
	}
}

func TestTaxProfile_Decide_CompatibilityMatrix(t *testing.T) {
	statuses := []string{
		"DRAFT", "SUBMITTED", "UNDER_REVIEW", "SUPPLEMENT_REQUIRED", "SELF_ISSUE_PENDING",
		"APPROVED_INVOICE_REQUIRED", "APPROVED_INVOICE_EXEMPT", "REJECTED", "EXPIRED", "REVOKED",
	}
	for decision, allowed := range taxDecisionAllowedFrom {
		for _, st := range statuses {
			p := profileAt(st)
			if decision == codemeta.SellerTaxReviewDecisionApproveInvoiceExempt.Value {
				p.TaxID = nil
				authorized := tNow.Add(-24 * time.Hour)
				consent := "v1"
				p.ReceiptAuthorizedAt, p.ReceiptConsentVersion = &authorized, &consent
			}
			e := newTaxEnv(t, p)
			_, err := e.uc.Decide(context.Background(), TaxDecisionInput{
				ActorAccountID: tAdmin, StoreID: tStoreA, Decision: decision,
				Reason: "理由", Confirmed: true,
			})
			ok := containsString(allowed, st)
			if ok && err != nil {
				t.Fatalf("%s 在 %s 應該合法，卻回 %v", decision, st, err)
			}
			if !ok {
				wantBiz(t, err, bizcode.InvoiceTaxDecisionInvalid)
				if e.profiles.byIssuer[tIssuerA].ReviewStatus != st {
					t.Fatalf("%s 在 %s 被擋下後狀態仍被改動", decision, st)
				}
			}
		}
	}
}

func TestTaxProfile_Decide_ApproveWritesAllFourArtifacts(t *testing.T) {
	e := newTaxEnv(t, profileAt("UNDER_REVIEW"))

	res, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionApproveInvoiceRequired.Value,
		Reason:   "文件齊全",
	})
	if err != nil {
		t.Fatalf("Decide 失敗：%v", err)
	}
	if res.ReviewStatus != "APPROVED_INVOICE_REQUIRED" {
		t.Fatalf("status = %s", res.ReviewStatus)
	}
	p := e.profiles.byIssuer[tIssuerA]
	if p.ApprovalValidUntil == nil || !p.ApprovalValidUntil.Equal(tNow.Add(taxApprovalValidity)) {
		t.Fatalf("approval_valid_until = %v，want %v", p.ApprovalValidUntil, tNow.Add(taxApprovalValidity))
	}
	if len(e.audit.admin) != 1 || res.AuditLogID == 0 {
		t.Fatalf("ADM 稽核沒寫（5 年保存義務）：%+v", e.audit.admin)
	}
	if len(e.audit.history) != 1 {
		t.Fatalf("狀態歷程沒寫：%+v", e.audit.history)
	}
	if len(e.outbox.events) != 1 {
		t.Fatalf("P11 沒發：%+v", e.outbox.events)
	}
}

func TestTaxProfile_Decide_ApproveRequiredWithoutTaxIDIsBusinessError(t *testing.T) {
	p := profileAt("SELF_ISSUE_PENDING")
	p.ClaimedObligation = codemeta.SellerTaxObligationExempt.Value
	p.TaxID = nil
	e := newTaxEnv(t, p)

	_, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionApproveInvoiceRequired.Value,
		Reason:   "查得到營業登記",
	})
	wantBiz(t, err, bizcode.InvoiceTaxApprovalIdentityIncomplete)
	if got := e.profiles.byIssuer[tIssuerA].ReviewStatus; got != "SELF_ISSUE_PENDING" {
		t.Fatalf("被擋下後狀態仍被改動：%s", got)
	}
}

func TestTaxProfile_Decide_ApproveRequiredWithoutLegalNameIsBusinessError(t *testing.T) {
	p := profileAt("UNDER_REVIEW")
	p.LegalName = nil
	e := newTaxEnv(t, p)

	_, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionApproveInvoiceRequired.Value,
		Reason:   "文件齊全",
	})
	wantBiz(t, err, bizcode.InvoiceTaxApprovalIdentityIncomplete)
}

func TestTaxProfile_Decide_ApproveRequiredSucceedsOnceIdentityComplete(t *testing.T) {
	p := profileAt("SELF_ISSUE_PENDING")
	p.ClaimedObligation = codemeta.SellerTaxObligationExempt.Value
	e := newTaxEnv(t, p)

	res, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionApproveInvoiceRequired.Value,
		Reason:   "查得到營業登記",
	})
	if err != nil {
		t.Fatalf("資料齊備仍被擋下：%v", err)
	}
	if res.ReviewStatus != "APPROVED_INVOICE_REQUIRED" {
		t.Fatalf("status = %s", res.ReviewStatus)
	}
}

func TestTaxProfile_Decide_ApproveExemptWithoutTaxIDStillSucceeds(t *testing.T) {
	p := profileAt("SELF_ISSUE_PENDING")
	p.ClaimedObligation = codemeta.SellerTaxObligationExempt.Value
	p.TaxID = nil
	authorized := tNow.Add(-24 * time.Hour)
	consent := "v1"
	p.ReceiptAuthorizedAt, p.ReceiptConsentVersion = &authorized, &consent
	e := newTaxEnv(t, p)

	res, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision:  codemeta.SellerTaxReviewDecisionApproveInvoiceExempt.Value,
		Reason:    "自然人賣家",
		Confirmed: true,
	})
	if err != nil {
		t.Fatalf("EXEMPT 這條路不該被新守衛波及：%v", err)
	}
	if res.ReviewStatus != "APPROVED_INVOICE_EXEMPT" {
		t.Fatalf("status = %s", res.ReviewStatus)
	}
}

func TestTaxProfile_Decide_RejectSetsCooldown(t *testing.T) {
	e := newTaxEnv(t, profileAt("UNDER_REVIEW"))
	if _, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionReject.Value, Reason: "統編不符",
	}); err != nil {
		t.Fatalf("Decide 失敗：%v", err)
	}
	p := e.profiles.byIssuer[tIssuerA]
	if p.CooldownUntil == nil || !p.CooldownUntil.Equal(tNow.Add(taxReapplyCooldown)) {
		t.Fatalf("cooldown_until = %v，want %v", p.CooldownUntil, tNow.Add(taxReapplyCooldown))
	}
}

func TestTaxProfile_Decide_KeepUnderReviewTouchesNoClock(t *testing.T) {
	e := newTaxEnv(t, profileAt("UNDER_REVIEW"))
	before := e.profiles.byIssuer[tIssuerA]

	res, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionKeepUnderReview.Value, Reason: "等補充說明",
	})
	if err != nil {
		t.Fatalf("Decide 失敗：%v", err)
	}
	if res.ReviewStatus != "UNDER_REVIEW" {
		t.Fatalf("status = %s，want 不變", res.ReviewStatus)
	}
	after := e.profiles.byIssuer[tIssuerA]
	if !after.PendingValidUntil.Equal(*before.PendingValidUntil) || after.ExtensionCount != before.ExtensionCount {
		t.Fatal("T16 不得改動任何時鐘欄位")
	}
	if len(e.outbox.events) != 0 {
		t.Fatalf("自轉移不得發 status_changed：%+v", e.outbox.events)
	}
	if len(e.audit.admin) != 1 {
		t.Fatal("T16 的價值就是留痕，稽核必須寫")
	}
}

func TestTaxProfile_Decide_RevokeNeedsConfirmation(t *testing.T) {
	e := newTaxEnv(t, profileAt("APPROVED_INVOICE_REQUIRED"))
	_, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionRevoke.Value, Reason: "資格不符",
	})
	if !errors.Is(err, ErrTaxConfirmRequired) {
		t.Fatalf("預期 ErrTaxConfirmRequired，實際 %v", err)
	}
	if e.profiles.byIssuer[tIssuerA].ReviewStatus != "APPROVED_INVOICE_REQUIRED" {
		t.Fatal("未二次確認時不得撤銷")
	}

	res, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionRevoke.Value, Reason: "資格不符", Confirmed: true,
	})
	if err != nil {
		t.Fatalf("二次確認後應成功：%v", err)
	}
	if res.RevokedEffectiveAt == nil || !res.RevokedEffectiveAt.Equal(tNow) {
		t.Fatalf("revokedEffectiveAt = %v，want %v", res.RevokedEffectiveAt, tNow)
	}
}

func TestTaxProfile_Decide_ApproveExemptNeedsConfirmation(t *testing.T) {
	e := newTaxEnv(t, profileAt("UNDER_REVIEW"))
	_, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionApproveInvoiceExempt.Value, Reason: "免用統一發票",
	})
	if !errors.Is(err, ErrTaxConfirmRequired) {
		t.Fatalf("預期 ErrTaxConfirmRequired，實際 %v", err)
	}
}

func TestTaxProfile_Decide_UnknownDecisionAndMissingReason(t *testing.T) {
	e := newTaxEnv(t, profileAt("UNDER_REVIEW"))
	if _, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA, Decision: "APPROVE_TAXABLE", Reason: "x",
	}); !errors.Is(err, ErrTaxDecisionUnknown) {
		t.Fatalf("預期 ErrTaxDecisionUnknown，實際 %v", err)
	}
	if _, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionRequestSupplement.Value,
	}); !errors.Is(err, ErrTaxReasonRequired) {
		t.Fatalf("預期 ErrTaxReasonRequired，實際 %v", err)
	}
}

func TestTaxProfile_Decide_VersionConflict(t *testing.T) {
	row := profileAt("UNDER_REVIEW")
	row.Version = 7
	e := newTaxEnv(t, row)

	_, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionRequestSupplement.Value,
		Reason:   "請補件", ExpectedVersion: 6,
	})
	wantBiz(t, err, bizcode.SellerTaxProfileVersionConflict)
	if e.profiles.byIssuer[tIssuerA].ReviewStatus != "UNDER_REVIEW" {
		t.Fatal("版本衝突時不得寫入")
	}
}

func TestTaxProfile_DecideExtension_Approve(t *testing.T) {
	e := newTaxEnv(t, profileAt("SELF_ISSUE_PENDING"))
	before := e.profiles.byIssuer[tIssuerA]

	res, err := e.uc.DecideExtension(context.Background(), TaxExtensionDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA, Decision: "APPROVE", Reason: "賣家已提供進度",
	})
	if err != nil {
		t.Fatalf("DecideExtension 失敗：%v", err)
	}
	if res.ReviewStatus != "SELF_ISSUE_PENDING" {
		t.Fatalf("T11 不得改變狀態，實際 %s", res.ReviewStatus)
	}
	p := e.profiles.byIssuer[tIssuerA]
	want := before.PendingValidUntil.AddDate(0, 0, taxExtensionDefaultDays)
	if p.PendingValidUntil == nil || !p.PendingValidUntil.Equal(want) {
		t.Fatalf("pending_valid_until = %v，want %v（原到期日 + 30 天）", p.PendingValidUntil, want)
	}
	if p.ExtensionCount != 1 {
		t.Fatalf("extension_count = %d，want 1", p.ExtensionCount)
	}
	if len(e.audit.admin) != 1 || e.audit.admin[0].ReasonCode != codemeta.SellerTaxReviewDecisionExtend.Value {
		t.Fatalf("稽核的 reason_code = %+v，want EXTEND", e.audit.admin)
	}
}

func TestTaxProfile_DecideExtension_AlreadyUsed(t *testing.T) {
	row := profileAt("SELF_ISSUE_PENDING")
	row.ExtensionCount = 1
	e := newTaxEnv(t, row)
	before := *row.PendingValidUntil

	_, err := e.uc.DecideExtension(context.Background(), TaxExtensionDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA, Decision: "APPROVE", Reason: "再延一次",
	})
	wantBiz(t, err, bizcode.SellerTaxExtensionAlreadyUsed)
	if !e.profiles.byIssuer[tIssuerA].PendingValidUntil.Equal(before) {
		t.Fatal("守衛不成立時期限不得改動")
	}
}

func TestTaxProfile_DecideExtension_StateInvalid(t *testing.T) {
	e := newTaxEnv(t, profileAt("UNDER_REVIEW"))
	_, err := e.uc.DecideExtension(context.Background(), TaxExtensionDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA, Decision: "APPROVE", Reason: "延長",
	})
	wantBiz(t, err, bizcode.SellerTaxProfileStateInvalid)
}

func TestTaxProfile_DecideExtension_RejectStillAudits(t *testing.T) {
	e := newTaxEnv(t, profileAt("SELF_ISSUE_PENDING"))
	before := e.profiles.byIssuer[tIssuerA]

	res, err := e.uc.DecideExtension(context.Background(), TaxExtensionDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA, Decision: "REJECT", Reason: "理由不足",
	})
	if err != nil {
		t.Fatalf("DecideExtension 失敗：%v", err)
	}
	if res.ReviewStatus != "SELF_ISSUE_PENDING" {
		t.Fatalf("REJECT 不得改狀態，實際 %s", res.ReviewStatus)
	}
	after := e.profiles.byIssuer[tIssuerA]
	if after.Version != before.Version || after.ExtensionCount != 0 {
		t.Fatal("REJECT 不得改動 profile")
	}
	if len(e.audit.admin) != 1 {
		t.Fatal("駁回延長申請本身就是需要留痕的 ADM 行為")
	}
	if len(e.audit.history) != 0 {
		t.Fatalf("REJECT 不寫決策歷程：%+v", e.audit.history)
	}
}

func TestTaxProfile_DecideExtension_InvalidDays(t *testing.T) {
	e := newTaxEnv(t, profileAt("SELF_ISSUE_PENDING"))
	_, err := e.uc.DecideExtension(context.Background(), TaxExtensionDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA, Decision: "APPROVE",
		ExtendDays: 400, Reason: "延一年多",
	})
	if !errors.Is(err, ErrTaxExtendDaysInvalid) {
		t.Fatalf("預期 ErrTaxExtendDaysInvalid，實際 %v", err)
	}
}

func TestTaxProfile_Decide_CASRowsZeroIsNotSuccess(t *testing.T) {
	e := newTaxEnv(t, profileAt("UNDER_REVIEW"))
	e.profiles.casFails = true

	_, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision: codemeta.SellerTaxReviewDecisionRequestSupplement.Value, Reason: "請補件",
	})
	wantBiz(t, err, bizcode.InvoiceTaxDecisionInvalid)
	if len(e.audit.admin) != 0 || len(e.outbox.events) != 0 {
		t.Fatalf("CAS 失敗時不得寫稽核／事件：admin=%d outbox=%d", len(e.audit.admin), len(e.outbox.events))
	}
}

func TestTaxProfile_Submit_CASRowsZeroIsNotSuccess(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))
	e.profiles.casFails = true

	_, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{StoreID: tStoreA, AcceptedTerms: true})
	wantBiz(t, err, bizcode.SellerTaxProfileStateInvalid)
	if len(e.audit.history) != 0 {
		t.Fatalf("CAS 失敗時不得寫狀態歷程：%+v", e.audit.history)
	}
}

func TestTaxProfile_DecideExtension_CASRowsZeroIsNotSuccess(t *testing.T) {
	e := newTaxEnv(t, profileAt("SELF_ISSUE_PENDING"))
	e.profiles.casFails = true

	_, err := e.uc.DecideExtension(context.Background(), TaxExtensionDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA, Decision: "APPROVE", Reason: "延長",
	})
	wantBiz(t, err, bizcode.SellerTaxExtensionAlreadyUsed)
	if len(e.audit.admin) != 0 {
		t.Fatalf("CAS 失敗時不得寫稽核：%+v", e.audit.admin)
	}
}

func TestSubmit_RecordsAttestedByAccountID(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))

	res, err := e.uc.Submit(context.Background(), SubmitTaxProfileInput{
		StoreID: tStoreA, AcceptedTerms: true, AcceptedByAccountID: 987654321,
	})
	if err != nil {
		t.Fatalf("Submit 失敗：%v", err)
	}
	p := res.View.Profile
	if p.AttestedByAccountID == nil || *p.AttestedByAccountID != 987654321 {
		t.Fatalf("🔴 簽署人沒落庫：%v —— 端點 21 的 acceptedByAccountId 會是空的", p.AttestedByAccountID)
	}
	if p.AttestationVersion == nil || p.AttestedAt == nil {
		t.Fatalf("三元組沒有一起寫：version=%v at=%v", p.AttestationVersion, p.AttestedAt)
	}
}

func TestTaxProfile_SaveDraft_RejectsMalformedTaxID(t *testing.T) {
	for _, tc := range []struct{ name, taxID string }{
		{"七碼", "1234567"},
		{"九碼", "123456789"},
		{"英文字母", "ABCDEFGH"},
		{"含空白", "1234 678"},
		{"全形數字", "１２３４５６７８"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTaxEnv(t, profileAt("DRAFT"))
			_, err := e.uc.SaveDraft(context.Background(), SaveTaxDraftInput{
				StoreID: tStoreA, ExpectedVersion: 0,
				EntityType: "COMPANY", TaxID: tc.taxID, LegalName: "範例生鮮股份有限公司",
				ClaimedStatus: codemeta.SellerTaxObligationRequired.Value,
			})
			if !errors.Is(err, ErrTaxIDInvalid) {
				t.Fatalf("taxID=%q 應回 ErrTaxIDInvalid（→400），實得 %v —— "+
					"少了這道守衛就是 chk_stp_tax_id 的 23514 冒泡成 500", tc.taxID, err)
			}
		})
	}
}

func TestTaxProfile_SaveDraft_AcceptsValidAndEmptyTaxID(t *testing.T) {
	for _, tc := range []struct{ name, taxID string }{
		{"合法八碼", "12345678"},
		{"空字串＝還沒填", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTaxEnv(t, profileAt("DRAFT"))
			if _, err := e.uc.SaveDraft(context.Background(), SaveTaxDraftInput{
				StoreID: tStoreA, ExpectedVersion: 0,
				EntityType: "COMPANY", TaxID: tc.taxID, LegalName: "範例生鮮股份有限公司",
				ClaimedStatus: codemeta.SellerTaxObligationRequired.Value,
			}); err != nil {
				t.Fatalf("taxID=%q 應被接受，實得 %v", tc.taxID, err)
			}
		})
	}
}

func TestTaxProfile_Decide_ApproveExemptWithTaxIDIsBusinessError(t *testing.T) {
	p := profileAt("UNDER_REVIEW")
	e := newTaxEnv(t, p)

	_, err := e.uc.Decide(context.Background(), TaxDecisionInput{
		ActorAccountID: tAdmin, StoreID: tStoreA,
		Decision:  codemeta.SellerTaxReviewDecisionApproveInvoiceExempt.Value,
		Reason:    "查得到免用統一發票核准",
		Confirmed: true,
	})
	wantBiz(t, err, bizcode.InvoiceTaxDecisionInvalid)
	if got := e.profiles.byIssuer[tIssuerA].ReviewStatus; got != "UNDER_REVIEW" {
		t.Fatalf("被擋下後狀態仍被改動：%s", got)
	}
}

func TestTaxProfile_SaveDraft_GuardsFieldLengthsAndEntityType(t *testing.T) {
	long := func(n int) string { return strings.Repeat("字", n) }
	for _, tc := range []struct {
		name string
		mut  func(*SaveTaxDraftInput)
		want error
	}{
		{"entityType 超過 32 字", func(i *SaveTaxDraftInput) { i.EntityType = long(33) }, ErrTaxEntityTypeInvalid},
		{"entityType 不在值域內", func(i *SaveTaxDraftInput) { i.EntityType = "SOMETHING" }, ErrTaxEntityTypeInvalid},
		{"負責人姓名超過 60 字", func(i *SaveTaxDraftInput) { i.ResponsibleName = long(61) }, ErrTaxResponsibleNameTooLong},
		{"縣市超過 32 字", func(i *SaveTaxDraftInput) { i.AddressCity = long(33) }, ErrTaxAddressPartTooLong},
		{"行政區超過 32 字", func(i *SaveTaxDraftInput) { i.AddressDistrict = long(33) }, ErrTaxAddressPartTooLong},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTaxEnv(t, profileAt("DRAFT"))
			in := SaveTaxDraftInput{
				StoreID: tStoreA, ExpectedVersion: 0,
				EntityType: "COMPANY", TaxID: "12345678", LegalName: "範例生鮮股份有限公司",
				ClaimedStatus: codemeta.SellerTaxObligationRequired.Value,
			}
			tc.mut(&in)
			if _, err := e.uc.SaveDraft(context.Background(), in); !errors.Is(err, tc.want) {
				t.Fatalf("期望 %v，實得 %v —— 少了這道守衛就是 22001 冒泡成 500", tc.want, err)
			}
		})
	}
}

func TestTaxProfile_SaveDraft_AcceptsBoundaryLengths(t *testing.T) {
	e := newTaxEnv(t, profileAt("DRAFT"))
	if _, err := e.uc.SaveDraft(context.Background(), SaveTaxDraftInput{
		StoreID: tStoreA, ExpectedVersion: 0,
		EntityType:      "COMPANY",
		TaxID:           "12345678",
		LegalName:       "範例生鮮股份有限公司",
		ResponsibleName: strings.Repeat("字", 60),
		AddressCity:     strings.Repeat("字", 32),
		AddressDistrict: "",
		ClaimedStatus:   codemeta.SellerTaxObligationRequired.Value,
	}); err != nil {
		t.Fatalf("邊界值應被接受，實得 %v", err)
	}
}

func TestSellerTaxProfileSQL_ReviewNoteAtOnlyMovesWhenNoteChanges(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "db", "queries", "seller_tax_profiles.sql"))
	if err != nil {
		t.Fatalf("讀不到 SQL（本測試已經在守一個不存在的東西）：%v", err)
	}
	src := string(raw)

	noteWrites := strings.Count(src, "review_note = sqlc.narg(review_note)")
	noteAtWrites := strings.Count(src, "review_note_at = CASE WHEN review_note IS DISTINCT FROM")
	if noteWrites == 0 {
		t.Fatal("一處 review_note 寫入都沒找到 —— SQL 的寫法變了，本測試已失效")
	}
	if noteAtWrites != noteWrites {
		t.Fatalf("寫 review_note 的地方有 %d 處，而推進 review_note_at 的只有 %d 處 —— "+
			"漏掉的那幾支會讓 A03 顯示一個永遠不動（或跟著別人跳）的備註時間",
			noteWrites, noteAtWrites)
	}

	if strings.Contains(src, "review_note_at = sqlc.arg(now)") {
		t.Error("review_note_at 被無條件寫成 now —— 那會讓同值重寫也算一次新備註")
	}

	i := strings.Index(src, "-- name: BumpSellerTaxProfilePendingOrderCounters")
	if i < 0 {
		t.Fatal("找不到 BumpSellerTaxProfilePendingOrderCounters —— 對照組失效")
	}
	stmt := src[i:]
	if j := strings.Index(stmt[10:], "-- name: "); j >= 0 {
		stmt = stmt[:j+10]
	}
	if strings.Contains(stmt, "review_note_at") {
		t.Error("接單累加那一支碰了 review_note_at —— 它是本缺陷的推動者，" +
			"跟著它走等於什麼都沒修")
	}
}
