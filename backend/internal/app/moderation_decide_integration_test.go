//go:build integration

package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type moderationDecideFixture struct {
	offboardingWiring
	db     *db.DB
	social *social.Module
	media  *media.Module
	module *moderation.Module
}

func newModerationDecideFixture(t *testing.T) *moderationDecideFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	keks := "k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32))
	med, err := newMediaWithStore(mediaSettings{keks: keks}, mediatest.NewMemoryStore().ObjectStore(), d, queue, newLogger())
	if err != nil {
		t.Fatal(err)
	}
	w := newOffboardingWiring(t, d, bus, queue, queue, med, &offboardingOrders{})
	socialModule := newSocial(d, bus, queue, w.buyers, w.sellers, med, contentmatch.New(d, time.Now, uuid.NewV7), socialProducts{catalog: w.catalog}, social.ScheduleAuthorizerFunc(func(context.Context, social.ScheduledPublish) error { return social.ErrScheduleDenied }), w.logger)
	reviewModule := reviewWithFakes(d, bus, queue, w.buyers, w.sellers, w.catalog, med, &lifecycleReviewOrders{}, w.logger)
	imModule := imWithFakes(d, bus, queue, w.buyers, w.sellers, med, imNoOrders{}, w.logger)
	suspension := accountsuspension.New(accountsuspension.Deps{DB: d, Events: bus, Identity: w.accounts, Seller: w.sellers, Logger: w.logger})
	module := newModeration(d, bus, queue, socialModule, reviewModule, imModule, w.sellers, w.buyers, suspension, w.logger)
	events.Subscribe(bus, w.buyers.OnAccountCreated)
	events.Subscribe(bus, socialModule.OnBuyerDeletionRequested)
	events.Subscribe(bus, socialModule.OnBuyerDeleted)
	events.Subscribe(bus, socialModule.OnStoreRetired)
	events.Subscribe(bus, socialModule.OnMeasureCreated)
	events.Subscribe(bus, socialModule.OnMeasureRevoked)
	events.Subscribe(bus, imModule.OnMeasureCreated)
	events.Subscribe(bus, imModule.OnMeasureRevoked)
	events.Subscribe(bus, reviewModule.OnMeasureCreated)
	events.Subscribe(bus, reviewModule.OnMeasureRevoked)
	events.Subscribe(bus, module.Retention().OnBuyerErasable)
	events.Subscribe(bus, module.Retention().OnStoreRetired)
	return &moderationDecideFixture{offboardingWiring: w, db: d, social: socialModule, media: med, module: module}
}

func (f *moderationDecideFixture) newBuyer(t *testing.T) (buyerID, accountID int64) {
	t.Helper()
	ctx := context.Background()
	if err := f.db.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts DEFAULT VALUES RETURNING id").Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	if err := f.buyers.OnAccountCreated(ctx, identity.AccountCreated{AccountID: accountID, Name: fmt.Sprintf("買家%d", accountID)}); err != nil {
		t.Fatal(err)
	}
	p, err := f.buyers.Profile(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	return p.BuyerID, accountID
}

func (f *moderationDecideFixture) post(t *testing.T, storeID int64, body string) social.Post {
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
	staged, err := f.media.PutPublic(ctx, media.Uploader{ID: st.AccountID}, bytes.NewReader(tiny.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.social.CreatePost(ctx, st, social.CreatePostInput{Body: body, ImageToken: staged.Token, Publish: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *moderationDecideFixture) submit(t *testing.T, reporter int64, target moderation.Target, category policy.Category) moderation.SubmitResult {
	t.Helper()
	return moderationDecideMustV[moderation.SubmitResult](t)(f.module.SubmitReport(context.Background(), moderation.SubmitInput{ReporterBuyerID: reporter, Target: target, Category: category}))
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
	storeID, err := sellerfixture.ExposableStore(context.Background(), f.db, ownerAccount, time.Now())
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
		_, decideErr = f.module.DecideCase(context.Background(), moderation.DecideInput{
			CaseID: c.ID, Version: 1, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"}, Decision: moderation.DecisionViolation, Category: policy.MisleadingInfo, Action: moderation.ActionTakedown,
			Text: "不實", Severity: string(seller.SeverityValues()[0]),
		})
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
	measures := f.count(t, "SELECT count(*) FROM seller.measures WHERE store_id = $1 AND kind = 'CONTENT_TAKEDOWN'", storeID)
	if closed != (measures == 1) || (decideErr == nil) != closed {
		t.Fatalf("結案 %v 與措施 %d 個要同進退（decide=%v）", closed, measures, decideErr)
	}
}
