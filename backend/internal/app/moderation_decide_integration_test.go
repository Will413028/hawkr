//go:build integration

package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/lockorder"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type moderationDecideFixture struct {
	offboardingWiring
	db      *db.DB
	social  *social.Module
	module  *moderation.Module
	checker *lockorder.Checker
}

func newModerationDecideFixture(t *testing.T) *moderationDecideFixture {
	t.Helper()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	w := newOffboardingWiring(t, d, bus)
	subscribeRepostQueue(bus, w.modules.RepostQueue)
	socialModule := w.modules.Social
	module := newTestServe(t, w.modules, fakeModel()).Moderation
	events.Subscribe(bus, w.buyers.OnAccountCreated)
	events.Subscribe(bus, socialModule.OnBuyerDeletionRequested)
	events.Subscribe(bus, socialModule.OnBuyerDeleted)
	events.Subscribe(bus, socialModule.OnStoreRetired)
	events.Subscribe(bus, module.Retention().OnBuyerErasable)
	return &moderationDecideFixture{offboardingWiring: w, db: d, social: socialModule, module: module, checker: checker}
}

func (f *moderationDecideFixture) newBuyer(t *testing.T) (buyerID ids.BuyerID, accountID ids.AccountID) {
	t.Helper()
	ctx := context.Background()
	if err := f.db.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts (id) VALUES ($1) RETURNING id", uuid.NewV7()).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	if err := f.buyers.OnAccountCreated(ctx, identity.AccountCreated{AccountID: accountID, Name: fmt.Sprintf("買家%s", accountID)}); err != nil {
		t.Fatal(err)
	}
	p, err := f.buyers.Profile(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	return p.BuyerID, accountID
}

func (f *moderationDecideFixture) post(t *testing.T, storeID ids.StoreID, body string) social.Post {
	t.Helper()
	ctx := context.Background()
	st, err := f.sellers.Store(ctx, storeID)
	if err != nil {
		t.Fatal(err)
	}
	var tiny bytes.Buffer
	if err := png.Encode(&tiny, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	staged, err := f.media.PutPublic(ctx, media.Uploader{AccountID: st.AccountID}, bytes.NewReader(tiny.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.social.CreatePost(ctx, st, social.CreatePostInput{Body: body, ImageToken: staged.Token, Publish: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *moderationDecideFixture) submit(t *testing.T, reporter ids.BuyerID, target moderation.Target, category policy.Category) moderation.SubmitResult {
	t.Helper()
	return moderationDecideMustV[moderation.SubmitResult](t)(f.module.SubmitReport(context.Background(), moderation.SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: target, Category: category}))
}

func (f *moderationDecideFixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
	return n
}

func moderationDecideMustV[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestTakedownAndAccountDeletionRunConcurrentlyWithoutDeadlock(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	_, ownerAccount := f.newBuyer(t)
	var err error
	storeID, err := sellerfixture.ExposableStore(context.Background(), f.db, ownerAccount, time.Now(), shippingfixture.DefaultProfile(f.db, func() time.Time { return time.Now() }))
	if err != nil {
		t.Fatal(err)
	}
	post := f.post(t, storeID, "貼文")
	reporter, _ := f.newBuyer(t)
	c := f.submit(t, reporter, moderation.Target{Kind: moderation.TargetPost, ContentID: post.ID}, policy.MisleadingInfo).Case
	var wg sync.WaitGroup
	start := make(chan struct{})
	var decideErr, deleteErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, decideErr = f.module.DecideCase(context.Background(), chosenDecision(f.module, moderation.DecideInput{
			CaseID: c.ID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: moderation.DecisionViolation, Category: policy.MisleadingInfo, Action: moderation.ActionTakedown,
			Text: "不實", Severity: string(moderation.SeverityValues()[0]),
		}))
	}()
	go func() {
		defer wg.Done()
		<-start
		_, deleteErr = f.deletion.Request(context.Background(), offboarding.RequestInput{AccountID: ownerAccount, Requester: offboarding.AccountOwner})
	}()
	close(start)
	wg.Wait()
	for _, err := range []error{decideErr, deleteErr} {
		if err != nil && apperr.KindOf(err) == apperr.KindInternal {
			t.Fatalf("不能有死結或內部錯誤：decide=%v delete=%v", decideErr, deleteErr)
		}
	}
	if deleteErr != nil {
		t.Fatalf("真帳號的刪帳申請要完成：%v", deleteErr)
	}
	if acct, err := f.accounts.Account(context.Background(), ownerAccount); err != nil || !acct.Deleted {
		t.Fatalf("刪帳要真的發生：account=%+v err=%v", acct, err)
	}
	closed := moderationDecideMustV[moderation.CaseDetail](t)(f.module.Case(context.Background(), c.ID)).Case.ClosedAt != nil
	measures := f.count(t, "SELECT count(*) FROM moderation.measures WHERE store_id = $1 AND kind = 'CONTENT_TAKEDOWN'", storeID)
	if closed != (measures == 1) || (decideErr == nil) != closed {
		t.Fatalf("結案 %v 與措施 %d 個要同進退（decide=%v）", closed, measures, decideErr)
	}
	f.assertNoLockProblems(t)
}

func (f *moderationDecideFixture) assertNoLockProblems(t *testing.T) {
	t.Helper()
	if errs := f.checker.Errors(); len(errs) != 0 {
		t.Fatalf("鎖順序檢查器的錯誤（含自動重試掉的死結）：%v", errs)
	}
	if vs := f.checker.Violations(); len(vs) != 0 {
		t.Fatalf("鎖順序違規：%v", vs)
	}
}

func (f *moderationDecideFixture) exposableStore(t *testing.T) ids.StoreID {
	t.Helper()
	_, ownerAccount := f.newBuyer(t)
	storeID, err := sellerfixture.ExposableStore(context.Background(), f.db, ownerAccount, time.Now(), shippingfixture.DefaultProfile(f.db, func() time.Time { return time.Now() }))
	if err != nil {
		t.Fatal(err)
	}
	return storeID
}

func (f *moderationDecideFixture) takedownDecision(ctx context.Context, caseID ids.CaseID) error {
	_, err := f.module.DecideCase(ctx, chosenDecision(f.module, moderation.DecideInput{
		CaseID: caseID, Version: 1, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: moderation.DecisionViolation, Category: policy.MisleadingInfo, Action: moderation.ActionTakedown,
		Text: "不實", Severity: string(moderation.SeverityValues()[0]),
	}))
	return err
}

func runTogether(a, b func()) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, fn := range []func(){a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fn()
		}()
	}
	close(start)
	wg.Wait()
}

func TestDecideAndANewReportOnTheSameCaseKeepTheLockOrder(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	for range 10 {
		post := f.post(t, storeID, "貼文")
		target := moderation.Target{Kind: moderation.TargetPost, ContentID: post.ID}
		first, _ := f.newBuyer(t)
		second, _ := f.newBuyer(t)
		c := f.submit(t, first, target, policy.MisleadingInfo).Case
		var decideErr, reportErr error
		runTogether(
			func() { decideErr = f.takedownDecision(ctx, c.ID) },
			func() {
				_, reportErr = f.module.SubmitReport(ctx, moderation.SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: second, Target: target, Category: policy.MisleadingInfo})
			},
		)
		if decideErr != nil && apperr.KindOf(decideErr) != apperr.KindVersionConflict {
			t.Fatalf("decide = %v", decideErr)
		}
		if reportErr != nil && apperr.KindOf(reportErr) != apperr.KindNotFound {
			t.Fatalf("report = %v", reportErr)
		}
	}
	f.assertNoLockProblems(t)
}

func TestDecideAndADirectMeasureOnTheSameStoreKeepTheLockOrder(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	for range 10 {
		post := f.post(t, storeID, "貼文")
		reporter, _ := f.newBuyer(t)
		c := f.submit(t, reporter, moderation.Target{Kind: moderation.TargetPost, ContentID: post.ID}, policy.MisleadingInfo).Case
		var decideErr, createErr error
		runTogether(
			func() { decideErr = f.takedownDecision(ctx, c.ID) },
			func() {
				_, createErr = f.module.CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
					AdminID: idfixture.Admin(7), StoreID: storeID, Kind: moderation.MeasureWarning, Statement: "警告", Note: "內部紀錄",
					Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Counterfeit, Severity: moderation.SeverityLow}},
				})
			},
		)
		if decideErr != nil || createErr != nil {
			t.Fatalf("decide=%v create=%v", decideErr, createErr)
		}
	}
	f.assertNoLockProblems(t)
}

func (f *moderationDecideFixture) buyerCaseOf(t *testing.T, buyerID ids.BuyerID) moderation.Case {
	t.Helper()
	reporter, _ := f.newBuyer(t)
	return f.submit(t, reporter, moderation.Target{Kind: moderation.TargetBuyer, BuyerID: buyerID}, policy.Spam).Case
}

func (f *moderationDecideFixture) ban(ctx context.Context, c moderation.Case) error {
	_, err := f.module.DecideCase(ctx, chosenDecision(f.module, moderation.DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"}, Decision: moderation.DecisionViolation, Category: policy.Spam, Action: moderation.ActionBan,
		Text: "違規", Severity: string(moderation.SeverityValues()[0]), UntilLifted: true,
	}))
	return err
}

func TestBuyerDecisionAndANewReportKeepTheLockOrder(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	for range 10 {
		buyerID, _ := f.newBuyer(t)
		c := f.buyerCaseOf(t, buyerID)
		second, _ := f.newBuyer(t)
		var decideErr, reportErr error
		runTogether(
			func() { decideErr = f.ban(ctx, c) },
			func() {
				_, reportErr = f.module.SubmitReport(ctx, moderation.SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: second, Target: moderation.Target{Kind: moderation.TargetBuyer, BuyerID: buyerID}, Category: policy.Spam})
			},
		)
		if decideErr != nil && apperr.KindOf(decideErr) != apperr.KindVersionConflict {
			t.Fatalf("decide = %v", decideErr)
		}
		if reportErr != nil {
			t.Fatalf("report = %v", reportErr)
		}
	}
	f.assertNoLockProblems(t)
}

func TestBuyerDecisionAndADirectMeasureKeepTheLockOrder(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	for range 10 {
		buyerID, _ := f.newBuyer(t)
		c := f.buyerCaseOf(t, buyerID)
		var decideErr, createErr error
		runTogether(
			func() { decideErr = f.ban(ctx, c) },
			func() {
				_, createErr = f.module.CreateBuyerMeasure(ctx, moderation.CreateBuyerMeasureInput{
					Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "/test/CreateMeasure"}, BuyerID: buyerID, Kind: moderation.BuyerWarning,
					Category: policy.Harassment, Severity: string(moderation.SeverityValues()[0]), Statement: "警告",
				})
			},
		)
		if decideErr != nil && apperr.KindOf(decideErr) != apperr.KindVersionConflict {
			t.Fatalf("decide = %v", decideErr)
		}
		if createErr != nil {
			t.Fatalf("create = %v", createErr)
		}
		closed := f.count(t, "SELECT count(*) FROM moderation.cases WHERE id = $1 AND closed_at IS NOT NULL", c.ID)
		linked := f.count(t, "SELECT count(*) FROM moderation.case_measures WHERE case_id = $1 AND relation = 'LINKED'", c.ID)
		if closed == 0 && linked != 1 {
			t.Fatalf("決定被版本衝突擋下時，直接處分要連上案件：linked=%d", linked)
		}
	}
	f.assertNoLockProblems(t)
}

func TestBanAndRevocationOnTheSameBuyerKeepTheLockOrder(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	for range 10 {
		buyerID, accountID := f.newBuyer(t)
		first := f.buyerCaseOf(t, buyerID)
		if err := f.ban(ctx, first); err != nil {
			t.Fatal(err)
		}
		var measureID ids.MeasureID
		if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT measure_id FROM moderation.case_measures WHERE case_id = $1", first.ID).Scan(&measureID); err != nil {
			t.Fatal(err)
		}
		second := f.buyerCaseOf(t, buyerID)
		var banErr, revokeErr error
		runTogether(
			func() { banErr = f.ban(ctx, second) },
			func() {
				_, revokeErr = f.module.RevokeBuyerMeasure(ctx, moderation.RevokeBuyerMeasureInput{
					Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Revoke"}, MeasureID: measureID, ExpectedVersion: 1, Reason: moderation.RevokeAdminCorrection,
				})
			})
		if banErr != nil || revokeErr != nil {
			t.Fatalf("決定與撤銷都要成功：%v / %v", banErr, revokeErr)
		}
		if n := f.count(t, "SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1 AND released_at IS NULL", accountID); n != 1 {
			t.Fatalf("未解除的停權 %d 筆，預期 1", n)
		}
	}
	f.assertNoLockProblems(t)
}

func TestBanAndStoreOpeningKeepTheLockOrder(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	for range 10 {
		buyerID, accountID := f.newBuyer(t)
		c := f.buyerCaseOf(t, buyerID)
		var banErr, openErr error
		runTogether(
			func() { banErr = f.ban(ctx, c) },
			func() {
				_, openErr = f.sellers.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: fmt.Sprintf("測試小店%s", accountID)})
			})
		if (banErr == nil) == (openErr == nil) {
			t.Fatalf("停權與開店只能成功一個：ban=%v open=%v", banErr, openErr)
		}
	}
	f.assertNoLockProblems(t)
}
