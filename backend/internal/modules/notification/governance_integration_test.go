//go:build integration

package notification

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type fakeReporters struct {
	items  []moderation.Reporter
	afters []int64
	sides  []moderation.ReporterSide
}

func (f *fakeReporters) CaseReporters(_ context.Context, _ uuid.UUID, side moderation.ReporterSide, after int64, size int32) (moderation.ReporterPage, error) {
	f.afters = append(f.afters, after)
	f.sides = append(f.sides, side)
	var ids []int64
	byID := map[int64]moderation.Reporter{}
	for _, r := range f.items {
		id := r.BuyerID
		if side == moderation.ReporterSideStore {
			id = r.StoreID
		}
		if id > after {
			ids = append(ids, id)
			byID[id] = r
		}
	}
	slices.Sort(ids)
	var page moderation.ReporterPage
	for i, id := range ids {
		if i == int(size) {
			page.Next = ids[i-1]
			break
		}
		page.Items = append(page.Items, byID[id])
	}
	return page, nil
}

func setupGovernance(t *testing.T, reporters caseReporters) *fixture {
	t.Helper()
	t.Parallel()
	if reporters == nil {
		reporters = &fakeReporters{}
	}
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		sellerfixture.MediaMigration(),
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		sellerfixture.PaymentMigration(),
		migrate.Module{Name: "notification", Dir: Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	clock := func() time.Time { return governanceAt }
	logs := &syncBuffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	bus := events.NewBus()
	sellerfixture.FillStoreSubscribers(bus)
	id := identity.New(identity.Deps{Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: clock, Logger: log})
	owners := sellerfixture.NewProviders(t, d, clock, log)
	buyers := buyer.New(buyer.Deps{DB: d, Events: bus, Now: clock, Logger: log, Media: owners.Media, Jobs: owners.Jobs})
	events.Subscribe(bus, buyers.OnAccountCreated)
	sl := seller.New(seller.Deps{Buyer: buyers, KYCMAC: sealtest.MAC(t), DB: d, Events: bus, Identity: id, Now: clock, Logger: log, Payment: payment.New(payment.Deps{Inbox: inbox.New(inbox.Deps{DB: d, Jobs: jobs.NewDiscard(), Now: clock, Logger: slog.Default()}), Identity: &identity.Module{}, DB: d, Audit: adminaudit.New(d, clock), Events: bus, Now: clock, Logger: log, Jobs: owners.Jobs}), Media: owners.Media, Jobs: owners.Jobs, Registry: owners.Registry})
	resolver := newResolver(buyers, sl, reporters)
	rec := &recorder{}
	push, mail, contacts := fcm.NewFake(nil), resend.NewFake(nil), &fakeContacts{m: map[int64]identity.ContactEmail{}}
	m := newModule(ports{
		StoreAccounts: partyfixture.DB(d).Stores,
		DB:            d, Identity: id, Buyer: buyers, Seller: sl, Resolver: resolver, Validity: noVouchers{}, Jobs: rec, Now: clock, NewID: uuid.NewV7, Logger: log,
		Contacts: contacts, Locales: id, Push: push, Mail: mail, ImageURL: testImageURL, SuppressionKeys: testSuppressionKeys,
	}, registry.Registry{})
	m.Subscribe(bus)
	return &fixture{db: d, identity: id, buyer: buyers, sellerMod: sl, bus: bus, jobs: rec, module: m, logs: logs, push: push, mail: mail, contacts: contacts, resolver: resolver}
}

func (f *fixture) governanceIntake(chunk int) *intake.Service {
	return intake.New(intake.Deps{
		StoreAccounts: partyfixture.DB(f.db).Stores,
		DB:            f.db, Accounts: f.identity, Buyers: f.buyer, Stores: f.sellerMod, Registry: registry.Registry{}, Resolver: f.resolver, Jobs: f.jobs,
		FanoutChunk: chunk, Now: func() time.Time { return governanceAt }, NewID: uuid.NewV7, Logger: slog.New(slog.DiscardHandler),
	})
}

func emit[E any](t *testing.T, f *fixture, e E) {
	t.Helper()
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error { return events.Publish(ctx, f.bus, e) }); err != nil {
		t.Fatal(err)
	}
	f.governanceRun(t)
}

func (f *fixture) governanceRun(t *testing.T) {
	t.Helper()
	f.runAll(t, f.governanceIntake(2))
}

func (f *fixture) inboxTypes(t *testing.T, account int64) []string {
	t.Helper()
	rows, err := f.db.Pool().Query(context.Background(), `SELECT type FROM notification.inbox_items WHERE account_id = $1 ORDER BY type`, account)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (f *fixture) channels(t *testing.T, account int64) []string {
	t.Helper()
	rows, err := f.db.Pool().Query(context.Background(), `SELECT channel FROM notification.deliveries WHERE account_id = $1 ORDER BY channel`, account)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (f *fixture) storeOwner(t *testing.T) (account, storeID int64) {
	t.Helper()
	account, _ = f.newBuyer(t)
	return account, f.openStore(t, account)
}

var governanceAt = time.Date(2026, 11, 23, 4, 30, 0, 0, time.UTC)

func TestStoreSideEventsCreateOneInboxRowForTheStoreOwner(t *testing.T) {
	f := setupGovernance(t, nil)
	owner, storeID := f.storeOwner(t)
	measure, other := uuid.NewV7(), uuid.NewV7()
	for _, c := range []struct {
		name     string
		emit     func()
		wantType string
		channels []string
	}{
		{"停權", func() {
			emit(t, f, moderation.MeasureCreated{StoreID: storeID, AccountID: owner, MeasureID: uuid.NewV7(), Kind: moderation.MeasureSuspension, OccurredAt: governanceAt, AppealDeadline: governanceAt.Add(moderation.AppealWindow)})
		}, "store_suspended", []string{"EMAIL", "PUSH"}},
		{"商店關閉", func() {
			emit(t, f, seller.StoreClosed{StoreID: storeID, StoreCode: 7, AccountID: owner, EventID: uuid.NewV7(), OccurredAt: governanceAt})
		}, "store_closed", []string{"EMAIL", "PUSH"}},
		{"取消關閉", func() {
			emit(t, f, seller.StoreResumed{StoreID: storeID, StoreCode: 7, AccountID: owner, EventID: uuid.NewV7(), OccurredAt: governanceAt})
		}, "store_resumed", []string{"EMAIL", "PUSH"}},
		{"內容下架", func() {
			emit(t, f, moderation.MeasureCreated{StoreID: storeID, AccountID: owner, MeasureID: uuid.NewV7(), Kind: moderation.MeasureContentTakedown, Contents: make([]contentkind.ContentRef, 2), OccurredAt: governanceAt, AppealDeadline: governanceAt.Add(moderation.AppealWindow)})
		}, "store_content_taken_down", []string{"EMAIL", "PUSH"}},
		{"警告", func() {
			emit(t, f, moderation.MeasureCreated{StoreID: storeID, AccountID: owner, MeasureID: measure, Kind: moderation.MeasureWarning, OccurredAt: governanceAt, AppealDeadline: governanceAt.Add(moderation.AppealWindow)})
		}, "store_measure_issued", []string{"EMAIL", "PUSH"}},
		{"措施更新", func() {
			emit(t, f, moderation.MeasureRevised{StoreID: storeID, AccountID: owner, MeasureID: measure, Revision: 2, OccurredAt: governanceAt})
		}, "store_measure_revised", []string{"PUSH"}},
		{"措施結束", func() {
			emit(t, f, moderation.MeasureEnded{StoreID: storeID, AccountID: owner, MeasureID: uuid.NewV7(), OccurredAt: governanceAt})
		}, "store_measure_ended", []string{"EMAIL", "PUSH"}},
		{"措施撤銷", func() {
			emit(t, f, moderation.MeasureRevoked{StoreID: storeID, AccountID: owner, MeasureID: uuid.NewV7(), OccurredAt: governanceAt})
		}, "store_measure_revoked", []string{"EMAIL", "PUSH"}},
		{"請求被駁回", func() {
			emit(t, f, moderation.MeasureRequestDecided{StoreID: storeID, AccountID: owner, MeasureID: other, RequestID: uuid.NewV7(), Kind: moderation.RequestKindAppeal, Outcome: moderation.RequestRejected, OccurredAt: governanceAt})
		}, "store_measure_request_decided", []string{"EMAIL", "PUSH"}},
		{"KYC 核准", func() {
			emit(t, f, seller.KYCApproved{StoreID: storeID, AccountID: owner, ApplicationID: uuid.NewV7(), OccurredAt: governanceAt})
		}, "kyc_approved", []string{"EMAIL", "PUSH"}},
		{"KYC 退回", func() {
			emit(t, f, seller.KYCRejected{StoreID: storeID, AccountID: owner, ApplicationID: uuid.NewV7(), Reason: "自由文字理由", OccurredAt: governanceAt})
		}, "kyc_rejected", []string{"EMAIL", "PUSH"}},
		{"案件詢問", func() {
			emit(t, f, moderation.CaseInquiryCreated{StoreID: storeID, AccountID: owner, InquiryID: uuid.NewV7(), CaseID: uuid.NewV7(), Kind: moderation.InquiryKindRecords, DueAt: governanceAt.Add(72 * time.Hour), OccurredAt: governanceAt})
		}, "store_case_inquiry", []string{"EMAIL", "PUSH"}},
	} {
		before := f.inboxTypes(t, owner)
		beforeChannels := len(f.channels(t, owner))
		c.emit()
		got := f.inboxTypes(t, owner)
		if len(got) != len(before)+1 || !slices.Contains(got, c.wantType) {
			t.Errorf("%s：收件匣 %v → %v，預期多一列 %s", c.name, before, got, c.wantType)
		}
		if n := len(f.channels(t, owner)) - beforeChannels; n != len(c.channels) {
			t.Errorf("%s：新增 %d 筆投遞紀錄，預期 %v", c.name, n, c.channels)
		}
	}
	var audience string
	var rowStore *int64
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT audience, store_id FROM notification.inbox_items WHERE account_id = $1 LIMIT 1`, owner).Scan(&audience, &rowStore); err != nil || audience != "STORE" || rowStore == nil || *rowStore != storeID {
		t.Fatalf("收件匣列的受眾與店 = %s %v（%v）", audience, rowStore, err)
	}

	before := f.inboxTypes(t, owner)
	emit(t, f, seller.StoreSuspended{StoreID: storeID, AccountID: owner, SuspensionID: uuid.NewV7(), EventID: uuid.NewV7(), OccurredAt: governanceAt})
	emit(t, f, seller.StoreUnsuspended{StoreID: storeID, AccountID: owner, SuspensionID: uuid.NewV7(), EventID: uuid.NewV7(), OccurredAt: governanceAt})
	if got := f.inboxTypes(t, owner); !slices.Equal(got, before) {
		t.Errorf("店家進出停權不另發通知：%v → %v", before, got)
	}
	closedOwner, closedStore := f.storeOwner(t)
	if _, err := sellerfixture.Close(context.Background(), f.db, f.sellerMod, closedOwner); err != nil {
		t.Fatal(err)
	}
	emit(t, f, moderation.MeasureCreated{StoreID: closedStore, AccountID: closedOwner, MeasureID: uuid.NewV7(), Kind: moderation.MeasureSuspension, OccurredAt: governanceAt, AppealDeadline: governanceAt.Add(moderation.AppealWindow)})
	if got := f.inboxTypes(t, closedOwner); !slices.Equal(got, []string{"store_closed"}) {
		t.Errorf("已關閉的店只收關閉通知，之後的店家通知不寫收件匣：%v", got)
	}
}

func TestASuspendedStoreIsNotToldItResumedAfterCancellingOrARevokedTermination(t *testing.T) {
	f := setupGovernance(t, nil)
	owner, storeID := f.storeOwner(t)
	if err := sellerfixture.Suspend(context.Background(), f.db, f.sellerMod, storeID, governanceAt); err != nil {
		t.Fatal(err)
	}
	f.governanceRun(t)
	emit(t, f, seller.StoreResumed{StoreID: storeID, StoreCode: 7, AccountID: owner, EventID: uuid.NewV7(), OccurredAt: governanceAt})
	emit(t, f, seller.StoreReopened{StoreID: storeID, StoreCode: 7, AccountID: owner, EventID: uuid.NewV7(), OccurredAt: governanceAt})
	if got := f.inboxTypes(t, owner); slices.Contains(got, "store_resumed") {
		t.Errorf("停權中的店不寄恢復營業：%v", got)
	}
}

func TestAStoreClosedAfterItsAccountWasDeletedNotifiesNobody(t *testing.T) {
	f := setupGovernance(t, nil)
	owner, storeID := f.storeOwner(t)
	if err := f.identity.DeleteAccount(context.Background(), owner); err != nil {
		t.Fatal(err)
	}
	emit(t, f, seller.StoreClosed{StoreID: storeID, StoreCode: 7, AccountID: owner, EventID: uuid.NewV7(), OccurredAt: governanceAt})
	if got := f.inboxTypes(t, owner); len(got) != 0 {
		t.Errorf("帳號已刪除不寫收件匣：%v", got)
	}
	if got := f.channels(t, owner); len(got) != 0 {
		t.Errorf("帳號已刪除不排投遞：%v", got)
	}
}

func TestAcceptedDecisionIsTheOnlyNoticeForTheDisposition(t *testing.T) {
	f := setupGovernance(t, nil)
	ctx := context.Background()
	owner, storeID := f.storeOwner(t)
	appealed, lifted := uuid.NewV7(), uuid.NewV7()
	appealReq, liftReq := uuid.NewV7(), uuid.NewV7()
	emit(t, f, moderation.MeasureRevoked{StoreID: storeID, AccountID: owner, MeasureID: appealed, Reason: moderation.RevokeAppealAccepted, OccurredAt: governanceAt})
	emit(t, f, moderation.MeasureRequestDecided{StoreID: storeID, AccountID: owner, MeasureID: appealed, RequestID: appealReq, Kind: moderation.RequestKindAppeal, Outcome: moderation.RequestAccepted, OccurredAt: governanceAt})
	emit(t, f, moderation.MeasureEnded{StoreID: storeID, AccountID: owner, MeasureID: lifted, RequestID: liftReq, OccurredAt: governanceAt})
	emit(t, f, moderation.MeasureRequestDecided{StoreID: storeID, AccountID: owner, MeasureID: lifted, RequestID: liftReq, Kind: moderation.RequestKindRemediation, Outcome: moderation.RequestAccepted, OccurredAt: governanceAt})
	if got := f.inboxTypes(t, owner); !slices.Equal(got, []string{"store_measure_request_decided", "store_measure_request_decided"}) {
		t.Fatalf("兩次接受的處置各一則裁定：%v", got)
	}
	var outcomes []string
	rows, err := f.db.Pool().Query(ctx, `SELECT params->>'outcome' FROM notification.inbox_items WHERE account_id = $1 ORDER BY params->>'request_kind'`, owner)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			t.Fatal(err)
		}
		outcomes = append(outcomes, o)
	}
	if !slices.Equal(outcomes, []string{"ACCEPTED", "ACCEPTED"}) {
		t.Fatalf("裁定要帶進參數：%v", outcomes)
	}
	emit(t, f, moderation.MeasureRevoked{StoreID: storeID, AccountID: owner, MeasureID: uuid.NewV7(), Reason: moderation.RevokeAdminCorrection, OccurredAt: governanceAt})
	emit(t, f, moderation.MeasureEnded{StoreID: storeID, AccountID: owner, MeasureID: uuid.NewV7(), OccurredAt: governanceAt})
	if got := f.inboxTypes(t, owner); len(got) != 4 || !slices.Contains(got, "store_measure_revoked") || !slices.Contains(got, "store_measure_ended") {
		t.Fatalf("管理員直接撤銷與結束各一則：%v", got)
	}
}

func TestConfirmationEmailsNeverPutTheAddressInAnyJobParams(t *testing.T) {
	f := setupGovernance(t, nil)
	ctx := context.Background()
	owner, storeID := f.storeOwner(t)
	buyerAccount, buyerID := f.newBuyer(t)
	const storeAddress, buyerAddr = "store-owner@example.com", "deleting-buyer@example.com"
	f.contacts.set(owner, storeAddress, identity.ContactEmailVerified)
	f.contacts.set(buyerAccount, buyerAddr, identity.ContactEmailVerified)

	emit(t, f, offboarding.StoreDeletionPending{StoreID: storeID, AccountID: owner, EventID: uuid.NewV7(), OccurredAt: governanceAt})
	emit(t, f, buyer.BuyerDeletionRequested{BuyerID: buyerID, AccountID: buyerAccount, EventID: uuid.NewV7(), OccurredAt: governanceAt})

	for _, account := range []int64{owner, buyerAccount} {
		if got := f.inboxTypes(t, account); len(got) != 0 {
			t.Errorf("確認信不寫收件匣：%d → %v", account, got)
		}
		if got := f.channels(t, account); !slices.Equal(got, []string{"EMAIL"}) {
			t.Fatalf("帳號 %d 的投遞紀錄 %v，預期只有 EMAIL", account, got)
		}
		if err := f.deliver(f.deliveryID(t, account, "EMAIL"), false); err != nil {
			t.Fatal(err)
		}
	}
	sent := f.mail.Sent()
	if len(sent) != 2 {
		t.Fatalf("寄出 %d 封，預期 2", len(sent))
	}
	for _, s := range sent {
		if (s.Email.To != storeAddress && s.Email.To != buyerAddr) || s.Email.Subject == "" {
			t.Errorf("寄出的信 %+v", s)
		}
	}
	var params []string
	rows, err := f.db.Pool().Query(ctx, `SELECT params::text FROM notification.intents`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		params = append(params, p)
	}
	deliveries, _ := f.jobs.deliverJobs()
	for _, d := range deliveries {
		raw, _ := json.Marshal(d)
		params = append(params, string(raw))
	}
	if len(params) < 4 {
		t.Fatalf("要檢查的參數只有 %d 筆", len(params))
	}
	for _, p := range params {
		if strings.Contains(p, "@") || strings.Contains(p, "example.com") {
			t.Errorf("job 或意圖參數含位址：%s", p)
		}
	}
}

func TestReportReceivedConfirmationEmailsReadTheAddressAtDelivery(t *testing.T) {
	f := setupGovernance(t, nil)
	ctx := context.Background()
	storeAccount, storeID := f.storeOwner(t)
	buyerAccount, buyerID := f.newBuyer(t)
	const storeAddress, buyerAddr = "reporting-store@example.com", "reporting-buyer@example.com"
	f.contacts.set(storeAccount, storeAddress, identity.ContactEmailVerified)
	f.contacts.set(buyerAccount, buyerAddr, identity.ContactEmailVerified)

	emit(t, f, moderation.ReportReceived{EventID: uuid.NewV7(), OccurredAt: governanceAt, ReportID: uuid.NewV7(), CaseID: uuid.NewV7(), ReporterBuyerID: buyerID, Category: policy.Spam})
	emit(t, f, moderation.ReportReceived{EventID: uuid.NewV7(), OccurredAt: governanceAt, ReportID: uuid.NewV7(), CaseID: uuid.NewV7(), ReporterStoreID: storeID, Category: policy.Spam})

	for _, account := range []int64{storeAccount, buyerAccount} {
		if got := f.channels(t, account); !slices.Contains(got, "EMAIL") {
			t.Fatalf("帳號 %d 的投遞紀錄 %v，預期含 EMAIL", account, got)
		}
		if err := f.deliver(f.deliveryID(t, account, "EMAIL"), false); err != nil {
			t.Fatal(err)
		}
	}
	sent := f.mail.Sent()
	if len(sent) != 2 || sent[0].Email.To == sent[1].Email.To {
		t.Fatalf("寄出 %+v，預期兩位檢舉人各一封", sent)
	}
	for _, m := range sent {
		if (m.Email.To != storeAddress && m.Email.To != buyerAddr) || m.Email.Subject == "" {
			t.Errorf("寄出的信 %+v", m)
		}
	}
	var params []string
	rows, err := f.db.Pool().Query(ctx, `SELECT params::text FROM notification.intents`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		params = append(params, p)
	}
	deliveries, _ := f.jobs.deliverJobs()
	for _, d := range deliveries {
		raw, _ := json.Marshal(d)
		params = append(params, string(raw))
	}
	if len(params) < 2 {
		t.Fatalf("要檢查的參數只有 %d 筆", len(params))
	}
	for _, p := range params {
		if strings.Contains(p, "@") || strings.Contains(p, "example.com") {
			t.Errorf("job 或意圖參數含位址：%s", p)
		}
	}
}

func TestAuthorNoticesGoToBuyerAuthorsOnly(t *testing.T) {
	f := setupGovernance(t, nil)
	account, buyerID := f.newBuyer(t)
	strangerAccount, strangerBuyer := f.newBuyer(t)
	sanction := func() uuid.UUID { return uuid.NewV7() }
	emit(t, f, social.ContentHidden{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: sanction(), Target: social.Target{Kind: social.TargetComment, ID: uuid.NewV7()}, Author: social.Actor{Kind: social.ActorBuyer, ID: buyerID}, Category: policy.Spam, EnforcementID: uuid.NewV7(), AppealDeadline: governanceAt.AddDate(0, 0, 184)})
	emit(t, f, social.ContentRestored{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: sanction(), Target: social.Target{Kind: social.TargetComment, ID: uuid.NewV7()}, Author: social.Actor{Kind: social.ActorBuyer, ID: buyerID}, Category: policy.Spam, EnforcementID: uuid.NewV7()})
	emit(t, f, moderation.BuyerMeasureCreated{EventID: uuid.NewV7(), OccurredAt: governanceAt, MeasureID: uuid.NewV7(), BuyerID: buyerID, AccountID: account, Kind: moderation.BuyerWarning, Category: policy.Harassment})
	emit(t, f, review.ReviewHidden{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: sanction(), ReviewID: uuid.NewV7(), BuyerID: buyerID, Category: policy.Spam, EnforcementID: uuid.NewV7(), AppealDeadline: governanceAt.AddDate(0, 0, 184)})
	emit(t, f, review.ReviewRestored{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: sanction(), ReviewID: uuid.NewV7(), BuyerID: buyerID, Category: policy.Spam, EnforcementID: uuid.NewV7()})
	emit(t, f, im.MessageHidden{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: sanction(), ConversationID: uuid.NewV7(), MessageID: uuid.NewV7(), AuthorKind: im.PartyBuyer, AuthorID: buyerID, Category: policy.Spam, EnforcementID: uuid.NewV7(), AppealDeadline: governanceAt.AddDate(0, 0, 184)})
	emit(t, f, im.MessageRestored{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: sanction(), ConversationID: uuid.NewV7(), MessageID: uuid.NewV7(), AuthorKind: im.PartyBuyer, AuthorID: buyerID, Category: policy.Spam, EnforcementID: uuid.NewV7()})
	if got, want := f.inboxTypes(t, account), []string{"buyer_measure_issued", "content_hidden", "content_hidden", "content_hidden", "content_restored", "content_restored", "content_restored"}; !slices.Equal(got, want) {
		t.Fatalf("買家作者的收件匣 %v，預期 %v", got, want)
	}

	emit(t, f, social.ContentHidden{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: sanction(), Target: social.Target{Kind: social.TargetComment, ID: uuid.NewV7()}, Author: social.Actor{Kind: social.ActorStore, ID: strangerBuyer}, Category: policy.Spam, EnforcementID: uuid.NewV7(), AppealDeadline: governanceAt.AddDate(0, 0, 184)})
	emit(t, f, im.MessageHidden{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: sanction(), ConversationID: uuid.NewV7(), MessageID: uuid.NewV7(), AuthorKind: im.PartyStore, AuthorID: strangerBuyer, Category: policy.Spam, EnforcementID: uuid.NewV7(), AppealDeadline: governanceAt.AddDate(0, 0, 184)})
	if got := f.inboxTypes(t, strangerAccount); len(got) != 0 {
		t.Errorf("店家作者不通知：%v", got)
	}
}

func TestReporterNoticesCoverBuyersAndStores(t *testing.T) {
	f := setupGovernance(t, nil)
	buyerAccount, buyerID := f.newBuyer(t)
	storeAccount, storeID := f.storeOwner(t)

	report := uuid.NewV7()
	for seq := range int32(2) {
		emit(t, f, moderation.ReportReceived{EventID: uuid.NewV7(), OccurredAt: governanceAt, ReportID: report, SubmissionSeq: seq, CaseID: uuid.NewV7(), ReporterBuyerID: buyerID, Category: policy.Spam})
	}
	if got := f.inboxTypes(t, buyerAccount); !slices.Equal(got, []string{"report_received", "report_received"}) {
		t.Fatalf("買家檢舉人的送出與補充各通知一次：%v", got)
	}
	emit(t, f, moderation.ReportReceived{EventID: uuid.NewV7(), OccurredAt: governanceAt, ReportID: uuid.NewV7(), CaseID: uuid.NewV7(), ReporterStoreID: storeID, Category: policy.Spam})
	if got := f.inboxTypes(t, storeAccount); !slices.Equal(got, []string{"store_report_received"}) {
		t.Fatalf("店家檢舉人 %v", got)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND audience = 'STORE' AND store_id = $2`, storeAccount, storeID); n != 1 {
		t.Fatalf("店家檢舉人的列要帶店：%d", n)
	}
}

func TestInsufficientReportersAreToldAtOnceAndAgainAfterASupplement(t *testing.T) {
	f := setupGovernance(t, nil)
	buyerAccount, buyerID := f.newBuyer(t)
	storeAccount, storeID := f.storeOwner(t)
	report, storeReport := uuid.NewV7(), uuid.NewV7()
	marked := func(id uuid.UUID, seq int32, buyer, store int64) moderation.ReportMarkedInsufficient {
		return moderation.ReportMarkedInsufficient{EventID: uuid.NewV7(), OccurredAt: governanceAt, ReportID: id, SubmissionSeq: seq, ReporterBuyerID: buyer, ReporterStoreID: store}
	}

	emit(t, f, marked(report, 0, buyerID, 0))
	emit(t, f, marked(report, 0, buyerID, 0))
	if got := f.inboxTypes(t, buyerAccount); !slices.Equal(got, []string{"report_insufficient"}) {
		t.Fatalf("同一次送出只通知一次：%v", got)
	}
	emit(t, f, marked(report, 1, buyerID, 0))
	if got := f.inboxTypes(t, buyerAccount); !slices.Equal(got, []string{"report_insufficient", "report_insufficient"}) {
		t.Fatalf("補充後再次標記要再通知：%v", got)
	}
	emit(t, f, marked(storeReport, 0, 0, storeID))
	if got := f.inboxTypes(t, storeAccount); !slices.Equal(got, []string{"store_report_insufficient"}) {
		t.Fatalf("店家檢舉人 %v", got)
	}
}

func TestCaseClosedFansOutToBuyerAndStoreReportersAcrossPages(t *testing.T) {
	var items []moderation.Reporter
	reporters := &fakeReporters{}
	f := setupGovernance(t, reporters)
	type account struct{ account, id int64 }
	var buyers, stores []account
	for range 3 {
		a, b := f.newBuyer(t)
		buyers = append(buyers, account{a, b})
	}
	for range 2 {
		a, s := f.storeOwner(t)
		stores = append(stores, account{a, s})
	}
	order := []struct {
		isStore bool
		idx     int
		mark    moderation.ReportMark
	}{{false, 0, ""}, {true, 0, moderation.MarkAbusive}, {false, 1, moderation.MarkDuplicate}, {true, 1, ""}, {false, 2, moderation.MarkInsufficient}}
	for _, o := range order {
		r := moderation.Reporter{ReportID: uuid.NewV7(), Mark: o.mark}
		if o.isStore {
			r.StoreID = stores[o.idx].id
		} else {
			r.BuyerID = buyers[o.idx].id
		}
		items = append(items, r)
	}
	reporters.items = items

	closed := moderation.CaseClosedEvent{EventID: uuid.NewV7(), OccurredAt: governanceAt, CaseID: uuid.NewV7(), TargetKind: moderation.TargetComment, Outcome: moderation.OutcomeViolation}
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error { return events.Publish(ctx, f.bus, closed) }); err != nil {
		t.Fatal(err)
	}
	svc := f.governanceIntake(2)
	pages, _ := f.runAll(t, svc)
	if len(pages) < 4 {
		t.Fatalf("兩個母意圖各 3 頁以上才能涵蓋 5 位檢舉人（每頁 2 位）：%d 頁", len(pages))
	}
	for _, b := range buyers {
		if got := f.inboxTypes(t, b.account); !slices.Equal(got, []string{"report_resolved"}) {
			t.Errorf("買家檢舉人 %d：%v", b.account, got)
		}
	}
	for _, s := range stores {
		if got := f.inboxTypes(t, s.account); !slices.Equal(got, []string{"store_report_resolved"}) {
			t.Errorf("店家檢舉人 %d：%v", s.account, got)
		}
	}
	total := f.count(t, `SELECT count(*) FROM notification.inbox_items`)
	if total != 5 {
		t.Fatalf("共 %d 列，預期 5", total)
	}
	for account, want := range map[int64][2]string{
		buyers[0].account: {"ACTION_TAKEN", ""}, buyers[1].account: {"DUPLICATE", "ACTION_TAKEN"}, buyers[2].account: {"INSUFFICIENT", ""},
		stores[0].account: {"ABUSIVE", "ACTION_TAKEN"}, stores[1].account: {"ACTION_TAKEN", ""},
	} {
		var outcome, caseOutcome string
		if err := f.db.Pool().QueryRow(context.Background(), `SELECT params->>'outcome', coalesce(params->>'case_outcome', '') FROM notification.inbox_items WHERE account_id = $1`, account).Scan(&outcome, &caseOutcome); err != nil {
			t.Fatal(err)
		}
		if got := [2]string{outcome, caseOutcome}; got != want {
			t.Errorf("帳號 %d 的結果 %v，預期 %v", account, got, want)
		}
	}
	fromStart := 0
	for _, a := range reporters.afters {
		if a == 0 {
			fromStart++
		}
	}
	if fromStart != 2 || len(reporters.afters) < 4 {
		t.Fatalf("每個母意圖只有第一頁從頭讀，之後從上一頁最後一位的號碼接著讀：%v", reporters.afters)
	}
	if !slices.Contains(reporters.sides, moderation.ReporterSideBuyer) || !slices.Contains(reporters.sides, moderation.ReporterSideStore) {
		t.Fatalf("兩個母意圖各讀自己那一邊的檢舉人：%v", reporters.sides)
	}
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error { return events.Publish(ctx, f.bus, closed) }); err != nil {
		t.Fatal(err)
	}
	f.runAll(t, svc)
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items`); n != 5 {
		t.Fatalf("事件重送後共 %d 列，不得重複", n)
	}
}

func TestPayoutNoticesFireOncePerActivationAndPerDeadlineTier(t *testing.T) {
	f := setupGovernance(t, nil)
	owner, storeID := f.storeOwner(t)
	changed := func(first bool) payment.PayoutAccountChanged {
		return payment.PayoutAccountChanged{OccurredAt: governanceAt, StoreID: storeID, Provider: "stripe", TransfersActive: true, FirstActivation: first}
	}
	emit(t, f, changed(false))
	if got := f.inboxTypes(t, owner); len(got) != 0 {
		t.Fatalf("不是第一次啟用不通知：%v", got)
	}
	emit(t, f, changed(true))
	emit(t, f, changed(true))
	if got := f.inboxTypes(t, owner); !slices.Equal(got, []string{"payout_account_activated"}) {
		t.Fatalf("第一次啟用只通知一次：%v", got)
	}

	deadline := governanceAt.Add(5 * 24 * time.Hour)
	approaching := func(at time.Time, tier payment.DeadlineTier) payment.PayoutDeadlineApproaching {
		return payment.PayoutDeadlineApproaching{OccurredAt: at, StoreID: storeID, Deadline: deadline, Tier: tier}
	}
	emit(t, f, approaching(governanceAt, payment.DeadlineSevenDays))
	emit(t, f, approaching(governanceAt.Add(24*time.Hour), payment.DeadlineSevenDays))
	emit(t, f, approaching(governanceAt.Add(4*24*time.Hour+time.Hour), payment.DeadlineOneDay))
	emit(t, f, approaching(governanceAt.Add(4*24*time.Hour+2*time.Hour), payment.DeadlineOneDay))
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND type = 'payout_account_deadline'`, owner); n != 2 {
		t.Fatalf("七天與一天各一則共 2 列，實際 %d", n)
	}
	moved := approaching(governanceAt, payment.DeadlineSevenDays)
	moved.Deadline = deadline.Add(48 * time.Hour)
	emit(t, f, moved)
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND type = 'payout_account_deadline'`, owner); n != 3 {
		t.Fatalf("期限改了是新的提醒，共 3 列，實際 %d", n)
	}
}

func TestRfqPublishedInvitesEachStoreOnce(t *testing.T) {
	f := setupGovernance(t, nil)
	var invites []procurement.RfqInvite
	var accounts []int64
	for range 3 {
		a, s := f.storeOwner(t)
		accounts = append(accounts, a)
		invites = append(invites, procurement.RfqInvite{InviteID: uuid.NewV7(), StoreID: s})
	}
	e := procurement.RfqPublished{PublicationID: uuid.NewV7(), RequestID: uuid.NewV7(), ApprovalID: uuid.NewV7(), PublishedAt: governanceAt, Invites: invites}
	emit(t, f, e)
	emit(t, f, e)
	for _, a := range accounts {
		if got := f.inboxTypes(t, a); !slices.Equal(got, []string{"rfq_invited"}) {
			t.Errorf("店主 %d：%v", a, got)
		}
	}
}

func TestABuyerMeasureEndedByExpiryAndLaterRevokedSendsBothNotices(t *testing.T) {
	f := setupGovernance(t, nil)
	account, buyerID := f.newBuyer(t)
	measure := uuid.NewV7()
	ended := moderation.BuyerMeasureEnded{
		EventID: uuid.NewV7(), OccurredAt: governanceAt, MeasureID: measure, BuyerID: buyerID, AccountID: account, Kind: moderation.BuyerRestriction, Cause: moderation.BuyerMeasureExpired,
	}
	emit(t, f, ended)
	ended.EventID, ended.Cause, ended.Reason = uuid.NewV7(), moderation.BuyerMeasureRevokedEnd, moderation.RevokeAdminCorrection
	emit(t, f, ended)
	if got, want := f.inboxTypes(t, account), []string{"buyer_measure_ended", "buyer_measure_ended"}; !slices.Equal(got, want) {
		t.Fatalf("到期與撤銷各一則 %v", got)
	}
}

func TestAnAcceptedAppealSendsOnlyTheAppealResult(t *testing.T) {
	f := setupGovernance(t, nil)
	account, buyerID := f.newBuyer(t)
	decided := func(kind moderation.EnforcementKind) moderation.EnforcementAppealDecided {
		return moderation.EnforcementAppealDecided{
			EventID: uuid.NewV7(), OccurredAt: governanceAt, RequestID: uuid.NewV7(), EnforcementID: uuid.NewV7(), BuyerID: buyerID, AccountID: account, Kind: kind, Outcome: moderation.RequestAccepted,
		}
	}
	for _, kind := range []moderation.BuyerMeasureKind{moderation.BuyerWarning, moderation.BuyerRestriction, moderation.AccountSuspension} {
		emit(t, f, moderation.BuyerMeasureEnded{
			EventID: uuid.NewV7(), OccurredAt: governanceAt, MeasureID: uuid.NewV7(), BuyerID: buyerID, AccountID: account, Kind: kind,
			Cause: moderation.BuyerMeasureRevokedEnd, Reason: moderation.RevokeAppealAccepted,
		})
		emit(t, f, decided(moderation.EnforcementKind(kind)))
	}
	emit(t, f, social.ContentRestored{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: uuid.NewV7(), Target: social.Target{Kind: social.TargetComment, ID: uuid.NewV7()}, Author: social.Actor{Kind: social.ActorBuyer, ID: buyerID}, Category: policy.Spam, EnforcementID: uuid.NewV7(), Cause: policy.RestoreAppealAccepted})
	emit(t, f, review.ReviewRestored{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: uuid.NewV7(), ReviewID: uuid.NewV7(), BuyerID: buyerID, Category: policy.Spam, EnforcementID: uuid.NewV7(), Cause: policy.RestoreAppealAccepted})
	emit(t, f, im.MessageRestored{EventID: uuid.NewV7(), OccurredAt: governanceAt, SanctionID: uuid.NewV7(), ConversationID: uuid.NewV7(), MessageID: uuid.NewV7(), AuthorKind: im.PartyBuyer, AuthorID: buyerID, Category: policy.Spam, EnforcementID: uuid.NewV7(), Cause: policy.RestoreAppealAccepted})
	emit(t, f, decided(moderation.EnforcementHiddenContent))
	want := []string{"enforcement_appeal_decided", "enforcement_appeal_decided", "enforcement_appeal_decided", "enforcement_appeal_decided"}
	if got := f.inboxTypes(t, account); !slices.Equal(got, want) {
		t.Fatalf("申覆成立各只有一則 %v", got)
	}
}

func TestEverySuspensionMeasureIsAnnouncedOnce(t *testing.T) {
	f := setupGovernance(t, nil)
	owner, storeID := f.storeOwner(t)
	suspension := func(measure uuid.UUID) moderation.MeasureCreated {
		return moderation.MeasureCreated{StoreID: storeID, AccountID: owner, MeasureID: measure, Kind: moderation.MeasureSuspension, OccurredAt: governanceAt, AppealDeadline: governanceAt.Add(moderation.AppealWindow)}
	}
	first, second := uuid.NewV7(), uuid.NewV7()
	for _, id := range []uuid.UUID{first, second, first} {
		emit(t, f, suspension(id))
	}
	if got := f.inboxTypes(t, owner); !slices.Equal(got, []string{"store_suspended", "store_suspended"}) {
		t.Errorf("兩筆停權各一則、重送不重複：%v", got)
	}
}
