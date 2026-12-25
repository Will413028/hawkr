//go:build integration

package social_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

func TestSocialJobNeitherPublishesNorCancelsADelegatedSchedule(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	storeID := mustStore(t, f)
	p := f.draft(t, storeID)
	s := f.schedule(t, storeID, p, time.Hour, f.delegated("sess"))
	if got := f.jobs.scheduledJobs(); len(got) != 0 {
		t.Fatalf("代行排程不由 social 排工作：%v", got)
	}
	f.advance(time.Hour)
	if err := f.module.PublishScheduled(ctx, s.ID); err == nil {
		t.Fatal("social 的工作遇到代行排程要回錯誤")
	}
	if err := f.module.PublishScheduledAttempt(ctx, s.ID, true); err == nil {
		t.Fatal("social 的工作最後一次遇到代行排程要回錯誤")
	}
	f.wantSchedule(t, s.ID, "PENDING", "")
	if got := f.postStatus(t, p.ID); got != "DRAFT" || len(f.events.publishedEvents()) != 0 {
		t.Fatalf("不能發布：%s", got)
	}
}

func TestADelegatedScheduleWithoutAnActorIsRejected(t *testing.T) {
	f := setup(t)
	storeID := mustStore(t, f)
	p := f.draft(t, storeID)
	if _, err := f.module.SchedulePost(context.Background(), f.store(t, storeID), social.SchedulePostInput{
		PostID: p.ID, Version: p.Version, PublishAt: f.clock().Add(time.Hour), By: f.delegated("sess"),
	}, nil); err == nil {
		t.Fatal("沒有操作者資料的代行排程要拒絕：沒有人會替它排工作")
	}
	if n := f.pendingCount(t, p.ID); n != 0 {
		t.Fatalf("排程 %d 列", n)
	}
}

func TestALockedScheduleIsUsableOnlyInTheTransactionThatLockedIt(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	storeID := mustStore(t, f)
	p := f.draft(t, storeID)
	s := f.schedule(t, storeID, p, time.Hour, f.delegated("sess"))
	f.advance(time.Hour)
	uses := map[string]func(context.Context, social.LockedSchedule) error{
		"publish": f.module.PublishLockedSchedule,
		"cancel":  f.module.CancelLockedScheduleForLostAuthority,
	}
	var earlier social.LockedSchedule
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		locked, proceed, err := f.module.LockDueSchedule(ctx, s.ID)
		if err == nil && !proceed {
			t.Error("到期的待發排程要能繼續")
		}
		earlier = locked
		return err
	}))
	for name, use := range uses {
		for token, l := range map[string]social.LockedSchedule{"zero": {}, "other tx": earlier} {
			if err := f.db.InTx(ctx, func(ctx context.Context) error { return use(ctx, l) }); err == nil {
				t.Errorf("%s 收下了 %s 的 token", name, token)
			}
		}
		if err := use(ctx, earlier); err == nil {
			t.Errorf("%s 在 transaction 外收下了 token", name)
		}
	}
	f.wantSchedule(t, s.ID, "PENDING", "")
	if got := f.postStatus(t, p.ID); got != "DRAFT" {
		t.Fatalf("不能發布：%s", got)
	}
}
