//go:build integration

package delegation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestEachDelegatedScheduleEnqueuesOneJobAtItsPublishTime(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	sc := f.newScheduler(t, "ops")
	post, first := f.scheduledPost(t, sc.storeID, sc.session.Session.ID, time.Hour)
	st, err := f.sellers.Store(ctx, sc.storeID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.realSocial.SchedulePost(ctx, st, social.SchedulePostInput{
		PostID: post.ID, Version: post.Version, PublishAt: f.now.Add(2 * time.Hour),
		By: social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: sc.session.Session.ID.String()},
	}, &delegatedactor.Actor{SessionID: sc.session.Session.ID, StoreID: sc.storeID, RequestID: "again", CorrelationID: "corr"})
	if err != nil {
		t.Fatal(err)
	}
	jobs := f.jobs.scheduled()
	if len(jobs) != 2 || jobs[0].ScheduleID != first.ID || jobs[1].ScheduleID != second.Schedule.ID {
		t.Fatalf("每個排程恰好一個工作：%+v", jobs)
	}
	opts := f.jobs.optsOf(second.Schedule.ID)
	want := PublishScheduledArgs{}.InsertOpts()
	if opts == nil || !opts.ScheduledAt.Equal(second.Schedule.PublishAt) || !opts.UniqueOpts.ByArgs || opts.MaxAttempts != want.MaxAttempts {
		t.Fatalf("工作選項：%+v", opts)
	}
	f.now = first.PublishAt
	if err := f.m.PublishScheduled(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	f.wantSchedule(t, first.ID, "CANCELED", "REPLACED")
	f.wantSchedule(t, second.Schedule.ID, "PENDING", "")
	f.publishDue(t, second.Schedule)
	f.wantSchedule(t, second.Schedule.ID, "PUBLISHED", "")
}

func TestAFailedEnqueueFailsTheWholeSchedule(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	sc := f.newScheduler(t, "ops")
	post := f.draftPost(t, sc.storeID)
	st, err := f.sellers.Store(ctx, sc.storeID)
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("enqueue failed")
	f.jobs.err = boom
	_, err = f.realSocial.SchedulePost(ctx, st, social.SchedulePostInput{
		PostID: post.ID, Version: post.Version, PublishAt: f.now.Add(time.Hour),
		By: social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: sc.session.Session.ID.String()},
	}, &delegatedactor.Actor{SessionID: sc.session.Session.ID, StoreID: sc.storeID, RequestID: "fail", CorrelationID: "corr"})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM social.post_schedules WHERE post_id = $1`, post.ID); n != 0 {
		t.Fatalf("排程要一起回滾：%d 列", n)
	}
}

func TestAnAuthorizationReadFailureRetriesAndThenExhausts(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	sc := f.newScheduler(t, "ops")
	post, sched := f.scheduledPost(t, sc.storeID, sc.session.Session.ID, time.Hour)
	f.now = sched.PublishAt
	boom := errors.New("seller read failed")
	f.storeFn = func(ids.StoreID) (seller.Store, error) { return seller.Store{}, boom }
	if err := f.m.PublishScheduledAttempt(ctx, sched.ID, false); !errors.Is(err, boom) {
		t.Fatalf("授權讀取失敗要回錯誤讓工作重試：%v", err)
	}
	f.wantSchedule(t, sched.ID, "PENDING", "")
	if err := f.m.PublishScheduledAttempt(ctx, sched.ID, true); !errors.Is(err, boom) {
		t.Fatalf("最後一次仍回原本的錯誤：%v", err)
	}
	f.wantSchedule(t, sched.ID, "CANCELED", "RETRY_EXHAUSTED")
	if got := f.postStatus(t, post.ID); got != "DRAFT" {
		t.Fatalf("不發布：%s", got)
	}
}
