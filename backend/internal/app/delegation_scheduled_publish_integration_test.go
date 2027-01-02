//go:build integration

package app

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestNewDelegationWritesScheduledPublishAudit(t *testing.T) {
	ctx := context.Background()
	url := pg.NewURL(t)
	t.Setenv("DATABASE_URL", url)
	if err := run(ctx, []string{"migrate"}); err != nil {
		t.Fatalf("migrate：%v", err)
	}
	d, err := db.Open(ctx, db.Config{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	var adminID ids.AdminID
	var sessionID ids.DelegationSessionID
	if err := d.Pool().QueryRow(ctx, `INSERT INTO identity.admins (id, access_subject, email) VALUES (uuidv7(), 'sub-1', 'ops@example.com') RETURNING id`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	if err := d.Pool().QueryRow(ctx, `INSERT INTO delegation.delegated_operation_sessions (
		id, display_code, actor_admin_id, actor_display_name, target_store_id,
		target_seller_account_id, target_store_name, reason_code, case_reference, capabilities,
		issued_at, expires_at, last_active_at, status, create_request_id, create_correlation_id
	) VALUES (uuidv7(), 'OPS-0000000000002', $1, 'ops', '00000000-0000-7000-800c-000000000001', '00000000-0000-7000-800a-000000000002', 'store',
		'SELLER_REQUEST', 'HK-2026-0001', ARRAY['POSTS_PUBLISH'],
		date_trunc('second', now()), date_trunc('second', now()) + interval '30 minutes',
		date_trunc('second', now()), 'ACTIVE', 'wire-test', 'wire-test') RETURNING id`, adminID).Scan(&sessionID); err != nil {
		t.Fatal(err)
	}

	bus := events.NewBus()
	log := newLogger("test")
	subscribeTriggeredDelegation(t, d, bus, log)

	scheduleID, postID := uuid.NewV7(), uuid.NewV7()
	ev := social.PostPublished{
		EventID: uuid.NewV7(), OccurredAt: time.Now(), PostID: postID, StoreID: idfixture.Store(1), Preview: "hello",
		Origin: social.OriginScheduled, ScheduleID: scheduleID,
		ScheduledBy: social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: sessionID.String()},
	}
	if err := d.InTx(ctx, func(ctx context.Context) error { return events.Publish(ctx, bus, ev) }); err != nil {
		t.Fatalf("publish：%v", err)
	}
	var result string
	if err := d.Pool().QueryRow(ctx, `SELECT result FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2`,
		sessionID, "schedule:"+scheduleID.String()).Scan(&result); err != nil {
		t.Fatalf("沒有排程發布的稽核列（OnPostPublished 沒被訂閱？）：%v", err)
	}
	if result != "SUCCEEDED" {
		t.Fatalf("result = %s", result)
	}
}
