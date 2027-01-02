//go:build integration

package social_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestPostWritesPublishOneGeneralEventEachAndFailClosedWithoutASubscriber(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	st := f.store(t, storeID)
	actor := &delegatedactor.Actor{SessionID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000009"), AdminID: idfixture.Admin(3), StoreID: storeID, RequestID: "r-1"}
	ctx := context.Background()

	events.Subscribe(f.bus, func(context.Context, social.PostCreated) error { return nil })
	before := f.scalar(t, `SELECT count(*) FROM social.posts WHERE store_id = $1`, storeID)
	if _, err := f.module.CreatePost(ctx, st, social.CreatePostInput{Body: "沒有訂閱者", ImageToken: fmt.Sprintf("tok-%d", f.next())}, actor); !errors.Is(err, events.ErrNoSubscriber) {
		t.Fatalf("代行寫入沒有訂閱者：err=%v，預期 ErrNoSubscriber", err)
	}
	if n := f.scalar(t, `SELECT count(*) FROM social.posts WHERE store_id = $1`, storeID); n != before {
		t.Fatalf("失敗關閉後貼文 %d -> %d，預期 transaction rollback", before, n)
	}

	type seen struct {
		kind  string
		w     social.PostWritten
		actor *delegatedactor.Actor
	}
	var got []seen
	sub := func(kind string) func(social.PostWritten) {
		return func(w social.PostWritten) { got = append(got, seen{kind, w, w.Actor}) }
	}
	on := func(kind string, add func(*events.Bus, func(social.PostWritten))) { add(f.bus, sub(kind)) }
	on("created", func(b *events.Bus, h func(social.PostWritten)) {
		events.SubscribeNamed(b, delegatedactor.AuditHandler, func(_ context.Context, e social.PostCreated) error { h(e.PostWritten); return nil })
	})
	on("updated", func(b *events.Bus, h func(social.PostWritten)) {
		events.SubscribeNamed(b, delegatedactor.AuditHandler, func(_ context.Context, e social.PostUpdated) error { h(e.PostWritten); return nil })
	})
	on("unpublished", func(b *events.Bus, h func(social.PostWritten)) {
		events.SubscribeNamed(b, delegatedactor.AuditHandler, func(_ context.Context, e social.PostUnpublished) error { h(e.PostWritten); return nil })
	})
	on("scheduled", func(b *events.Bus, h func(social.PostWritten)) {
		events.SubscribeNamed(b, delegatedactor.AuditHandler, func(_ context.Context, e social.PostScheduled) error { h(e.PostWritten); return nil })
	})
	on("publish-repeated", func(b *events.Bus, h func(social.PostWritten)) {
		events.SubscribeNamed(b, delegatedactor.AuditHandler, func(_ context.Context, e social.PostPublishRepeated) error { h(e.PostWritten); return nil })
	})
	on("unpublish-repeated", func(b *events.Bus, h func(social.PostWritten)) {
		events.SubscribeNamed(b, delegatedactor.AuditHandler, func(_ context.Context, e social.PostUnpublishRepeated) error { h(e.PostWritten); return nil })
	})
	on("unscheduled", func(b *events.Bus, h func(social.PostWritten)) {
		events.SubscribeNamed(b, delegatedactor.AuditHandler, func(_ context.Context, e social.PostUnscheduled) error { h(e.PostWritten); return nil })
	})
	on("unschedule-repeated", func(b *events.Bus, h func(social.PostWritten)) {
		events.SubscribeNamed(b, delegatedactor.AuditHandler, func(_ context.Context, e social.PostUnscheduleRepeated) error { h(e.PostWritten); return nil })
	})
	on("deleted", func(b *events.Bus, h func(social.PostWritten)) {
		events.SubscribeNamed(b, delegatedactor.AuditHandler, func(_ context.Context, e social.PostDeleted) error { h(e.PostWritten); return nil })
	})
	var published []social.PostPublished
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, func(_ context.Context, e social.PostPublished) error { published = append(published, e); return nil })

	own, err := f.module.CreatePost(ctx, st, social.CreatePostInput{Body: "店主自己的", ImageToken: fmt.Sprintf("tok-%d", f.next())}, nil)
	must(t, err)
	if len(got) != 1 || got[0].kind != "created" || got[0].actor != nil || got[0].w.PostID != own.ID {
		t.Fatalf("店主的建立：事件 %+v，預期一個 Actor 為 nil 的 created", got)
	}
	got = nil

	p, err := f.module.CreatePost(ctx, st, social.CreatePostInput{Body: "代行建立", ImageToken: fmt.Sprintf("tok-%d", f.next())}, actor)
	must(t, err)
	p, err = f.module.UpdatePost(ctx, st, social.UpdatePostInput{PostID: p.ID, Version: p.Version, Body: ptr("代行修改")}, actor)
	must(t, err)
	p, err = f.module.PublishPost(ctx, st, p.ID, p.Version, actor)
	must(t, err)
	if _, err = f.module.PublishPost(ctx, st, p.ID, p.Version, actor); err != nil {
		t.Fatal(err)
	}
	p, err = f.module.UnpublishPost(ctx, st, p.ID, p.Version, actor)
	must(t, err)
	if _, err = f.module.UnpublishPost(ctx, st, p.ID, p.Version, actor); err != nil {
		t.Fatal(err)
	}
	s, err := f.module.SchedulePost(ctx, st, social.SchedulePostInput{
		PostID: p.ID, Version: p.Version, PublishAt: f.clock().Add(2 * time.Hour), By: social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: actor.SessionID.String()},
	}, actor)
	must(t, err)
	version, err := f.module.CancelPostSchedule(ctx, st, p.ID, s.Post.Version, actor)
	must(t, err)
	if _, err = f.module.CancelPostSchedule(ctx, st, p.ID, version, actor); err != nil {
		t.Fatal(err)
	}
	must(t, f.module.DeleteOwnPost(ctx, st, p.ID, version, actor))

	want := []string{"created", "updated", "publish-repeated", "unpublished", "unpublish-repeated", "scheduled", "unscheduled", "unschedule-repeated", "deleted"}
	if len(got) != len(want) {
		t.Fatalf("事件 %d 個，預期 %d：%+v", len(got), len(want), got)
	}
	for i, k := range want {
		if got[i].kind != k || got[i].w.PostID != p.ID || got[i].w.StoreID != storeID || got[i].actor == nil || got[i].actor.SessionID != actor.SessionID || got[i].w.Version <= 0 {
			t.Fatalf("第 %d 個事件 = %+v，預期 %s", i, got[i], k)
		}
	}
	if len(published) != 1 || published[0].Actor == nil || published[0].Actor.SessionID != actor.SessionID || published[0].PostID != p.ID || published[0].Version <= 0 {
		t.Fatalf("PostPublished = %+v，預期一個帶代行者的", published)
	}
	if got[0].w.Preview != "代行建立" || got[5].w.Version != s.Post.Version {
		t.Fatalf("預覽 %q、排程後版本 %d（預期 %d）", got[0].w.Preview, got[5].w.Version, s.Post.Version)
	}
}

func TestDelegatedCreateWithPublishWritesAnAuditedCreateAndAnAuditedPublishWithDistinctAuditIDs(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	st := f.store(t, storeID)
	actor := &delegatedactor.Actor{SessionID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000009"), AdminID: idfixture.Admin(3), StoreID: storeID, RequestID: "r-2", AuditID: ids.New[ids.AdminAuditLogID](uuid.New)}
	ctx := context.Background()

	var created []social.PostWritten
	var published []social.PostPublished
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, func(_ context.Context, e social.PostCreated) error {
		created = append(created, e.PostWritten)
		return nil
	})
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, func(_ context.Context, e social.PostPublished) error { published = append(published, e); return nil })

	p, err := f.module.CreatePost(ctx, st, social.CreatePostInput{Body: "代行建立並發布", ImageToken: fmt.Sprintf("tok-%d", f.next()), Publish: true}, actor)
	must(t, err)
	if p.Status != social.StatusPublished {
		t.Fatalf("狀態 %s，預期 PUBLISHED", p.Status)
	}
	if len(created) != 1 || created[0].Actor == nil || created[0].Actor.SessionID != actor.SessionID {
		t.Fatalf("created 事件 %+v，預期一個帶代行者的事件", created)
	}
	if len(published) != 1 || published[0].Actor == nil || published[0].Actor.SessionID != actor.SessionID {
		t.Fatalf("published 事件 %+v，預期一個帶代行者的事件", published)
	}
	if created[0].Actor.AuditID == published[0].Actor.AuditID || published[0].Actor.AuditID != actor.ForEvent("publish").AuditID {
		t.Fatalf("稽核 ID：created %s、published %s，預期不同且由 ForEvent 確定性推導", created[0].Actor.AuditID, published[0].Actor.AuditID)
	}
}

func TestDelegatedCreateWithAScheduleWritesAnAuditedCreateAndAnAuditedScheduleWithDistinctAuditIDs(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	st := f.store(t, storeID)
	actor := &delegatedactor.Actor{SessionID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000009"), AdminID: idfixture.Admin(3), StoreID: storeID, RequestID: "r-3", AuditID: ids.New[ids.AdminAuditLogID](uuid.New)}
	ctx := context.Background()

	var created, scheduled []social.PostWritten
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, func(_ context.Context, e social.PostCreated) error {
		created = append(created, e.PostWritten)
		return nil
	})
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, func(_ context.Context, e social.PostScheduled) error {
		scheduled = append(scheduled, e.PostWritten)
		return nil
	})

	p, err := f.module.CreatePost(ctx, st, social.CreatePostInput{Body: "代行建立並排程", ImageToken: fmt.Sprintf("tok-%d", f.next()),
		Schedule: &social.ScheduleRequest{PublishAt: f.clock().Add(2 * time.Hour), By: social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: actor.SessionID.String()}}}, actor)
	must(t, err)
	if p.Status != social.StatusDraft || p.PendingSchedule == nil {
		t.Fatalf("post = %+v", p)
	}
	if len(created) != 1 || len(scheduled) != 1 || created[0].Actor == nil || scheduled[0].Actor == nil {
		t.Fatalf("created %+v、scheduled %+v", created, scheduled)
	}
	if created[0].Actor.AuditID != actor.AuditID || scheduled[0].Actor.AuditID != actor.ForEvent("schedule").AuditID || created[0].Actor.AuditID == scheduled[0].Actor.AuditID {
		t.Fatalf("稽核 ID：created %s、scheduled %s", created[0].Actor.AuditID, scheduled[0].Actor.AuditID)
	}
}
