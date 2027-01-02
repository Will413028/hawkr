//go:build integration

package app

import (
	"context"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type delegatedScheduleWorld struct {
	d           *db.DB
	moderation  *moderation.Module
	sellers     *seller.Module
	closing     *offboarding.Module
	sellerID    ids.AccountID
	storeID     ids.StoreID
	reportBuyer ids.BuyerID
	scheduleID  uuid.UUID
	sessionID   ids.DelegationSessionID
}

func newDelegatedScheduleWorld(t *testing.T) delegatedScheduleWorld {
	t.Helper()
	ctx := context.Background()
	d, _ := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	clock := func() time.Time { return time.Now().UTC() }
	r := clockedResources(t, d, events.NewBus(), clock)
	r.Payment = payment.NewAutoActiveFake()
	m := assembly.New(r)
	serve := newTestServe(t, m, fakeModel())
	if _, err := d.Conn(ctx).Exec(ctx, `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series(date_trunc('year', $1::date)::date, (date_trunc('year', $1::date) + interval '2 years - 1 day')::date, '1 day'::interval) AS d
ON CONFLICT (day) DO NOTHING`, clock()); err != nil {
		t.Fatal(err)
	}
	subscribeAppEvents(m, serve.Moderation.Retention(), serve.Moderation.Sanctions())

	w := delegatedScheduleWorld{d: d, moderation: serve.Moderation, sellers: m.Seller, closing: m.Offboarding}
	buyer, err := m.Buyer.Profile(ctx, lifecycleAccount(t, ctx, m.Identity, "buyer-sanction-order"))
	if err != nil {
		t.Fatal(err)
	}
	w.reportBuyer = buyer.BuyerID
	w.sellerID = lifecycleAccount(t, ctx, m.Identity, "seller-sanction-order")
	if _, err := sellerfixture.ExposableStoreNamed(ctx, d, w.sellerID, clock(), "處分鎖順序店", shippingfixture.DefaultProfile(d, clock)); err != nil {
		t.Fatal(err)
	}
	store, err := m.Seller.CurrentStore(ctx, w.sellerID)
	if err != nil {
		t.Fatal(err)
	}
	w.storeID = store.StoreID

	var admin ids.AdminID
	if err := d.Pool().QueryRow(ctx, `INSERT INTO identity.admins (id, access_subject, email) VALUES (uuidv7(), 'delegate', 'delegate@example.com') RETURNING id`).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Identity.GrantAdminRole(ctx, identity.AdminRoleChangeInput{AdminID: admin, Role: adminperm.RoleOwner, Reason: "test", Source: identity.AdminRoleSourceCLI}); err != nil {
		t.Fatal(err)
	}
	capabilities := []delegation.Capability{delegation.CapabilityPostsRead, delegation.CapabilityPostsWrite, delegation.CapabilityPostsPublish}
	if _, err := m.Delegation.GrantDelegationAuthorization(ctx, delegation.DelegationAuthorizationChange{
		AdminID: admin, StoreID: w.storeID, Source: delegation.AuthorizationContract, SourceReference: "CT-2026-0001",
		Capabilities: capabilities, OperationReason: "test", RequestID: uuid.NewV7().String(), CorrelationID: "corr",
	}); err != nil {
		t.Fatal(err)
	}
	started, err := m.Delegation.StartDelegation(ctx, delegation.StartDelegationInput{
		AdminID: admin, StoreID: w.storeID, Reason: delegation.ReasonSellerRequest, CaseReference: "HK-2026-0001",
		Capabilities: capabilities, TTLSeconds: 1800, RequestID: uuid.NewV7().String(), CorrelationID: "corr", UserAgent: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	w.sessionID = started.Session.ID

	post, err := m.Social.CreatePost(ctx, store, social.CreatePostInput{Body: "代行排程貼文", ImageToken: stagedImage(t, m.Media, w.sellerID)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	scheduled, err := m.Social.SchedulePost(ctx, store, social.SchedulePostInput{
		PostID: post.ID, Version: post.Version, PublishAt: clock().Add(time.Hour),
		By: social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: fmt.Sprint(w.sessionID)},
	}, &delegatedactor.Actor{SessionID: w.sessionID, StoreID: w.storeID, RequestID: uuid.NewV7().String(), CorrelationID: "corr"})
	if err != nil {
		t.Fatal(err)
	}
	w.scheduleID = scheduled.Schedule.ID
	return w
}

func (w delegatedScheduleWorld) assertDelegationEnded(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	var state string
	if err := w.d.Pool().QueryRow(ctx, "SELECT state FROM social.post_schedules WHERE id = $1", w.scheduleID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	var ended bool
	if err := w.d.Pool().QueryRow(ctx, "SELECT ended_at IS NOT NULL FROM delegation.delegated_operation_sessions WHERE id = $1", w.sessionID).Scan(&ended); err != nil {
		t.Fatal(err)
	}
	if state != "CANCELED" || !ended {
		t.Fatalf("代行的訂閱沒有跑到：schedule=%s ended=%v", state, ended)
	}
}

func TestSuspensionForAReportedStoreCaseRespectsLockOrderWithDelegation(t *testing.T) {
	ctx := context.Background()
	w := newDelegatedScheduleWorld(t)
	requestID := uuid.New()
	reported, err := w.moderation.SubmitReport(ctx, moderation.SubmitInput{
		RequestID: &requestID, ReporterBuyerID: w.reportBuyer, Target: moderation.Target{Kind: moderation.TargetStore, StoreID: w.storeID},
		Category: policy.MisleadingInfo, Description: "案件的檢舉",
	})
	if err != nil {
		t.Fatal(err)
	}
	endsAt := time.Now().Add(72 * time.Hour)
	if _, err := w.moderation.CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: w.storeID, Kind: moderation.MeasureSuspension, Statement: "停權", Note: "測試", EndsAt: &endsAt, CaseID: &reported.Case.ID,
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.MisleadingInfo, Severity: moderation.SeverityHigh}},
	}); err != nil {
		t.Fatal(err)
	}
	w.assertDelegationEnded(t)
}

func TestClosingAStoreUnderNoticeTerminationRespectsLockOrderWithDelegation(t *testing.T) {
	ctx := context.Background()
	w := newDelegatedScheduleWorld(t)
	terminated, err := w.moderation.CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: w.storeID, Kind: moderation.MeasureTermination, Statement: "預告終止", Note: "測試",
		Termination: &moderation.TerminationBasis{Ground: seller.GroundNotice},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.sellers.CloseCurrent(ctx, w.sellerID); err != nil {
		t.Fatal(err)
	}
	if err := w.closing.AdvanceClosingStore(ctx, w.storeID); err != nil {
		t.Fatal(err)
	}
	var endedByClosure bool
	if err := w.d.Pool().QueryRow(ctx, "SELECT ends_at IS NOT NULL FROM moderation.measures WHERE id = $1", terminated.Measure.ID).Scan(&endedByClosure); err != nil {
		t.Fatal(err)
	}
	if !endedByClosure {
		t.Fatal("關店要在同一個交易結束預告中的終止措施")
	}
	w.assertDelegationEnded(t)
}
