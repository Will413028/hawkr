//go:build integration

package social_test

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/stats"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) statsService() *stats.Service {
	return stats.New(stats.Deps{DB: f.db, Logger: slog.New(slog.DiscardHandler), Now: f.clock, Cache: readcache.Cache{Jobs: f.jobs, Stores: f.sellers}, Cancel: schedule.Canceler{DB: f.db, Events: f.bus}})
}

func TestMarkAuthorInactiveReportsNothingNewWhenTheRerunFindsTheRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	b := f.newBuyer(t)
	svc := f.statsService()
	since := f.clock()
	testdb.BetweenAttempts(t, f.db, "social.inactive_authors", "40001", func() {
		f.exec(t, "INSERT INTO social.inactive_authors (buyer_id, since) VALUES ($1, $2)", b.BuyerID, since)
	})

	inserted, err := svc.MarkAuthorInactive(ctx, b.BuyerID, since)
	must(t, err)

	if inserted {
		t.Fatal("重跑時別人已寫入，不能回報本次新增")
	}
}

func TestApplyTakedownsFiltersTheCallersContentsAgainOnEveryRun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	w := f.takedownWorld(t)
	f.exec(t, "UPDATE social.posts SET deleted_at = updated_at, image_key = NULL, image_asset_id = NULL WHERE id = $1", w.other.ID)
	svc := f.statsService()
	testdb.BetweenAttempts(t, f.db, "social.content_takedowns", "40001", func() {
		f.exec(t, "UPDATE social.posts SET deleted_at = NULL WHERE id = $1", w.other.ID)
	})

	must(t, svc.ApplyTakedowns(ctx, ids.New[ids.MeasureID](uuid.NewV7), stats.Party{StoreID: w.storeID}, f.clock(), []stats.Content{
		{Kind: contentkind.Post, ID: w.post.ID}, {Kind: contentkind.Post, ID: w.other.ID},
	}))

	if n := f.scalar(t, "SELECT count(*) FROM social.content_takedowns"); n != 2 {
		t.Fatalf("重跑要從呼叫方給的內容重新篩選，下架 %d 筆，預期 2", n)
	}
}

func TestCancelScheduledReturnsOnlyWhatTheCommittedRunCanceled(t *testing.T) {
	t.Parallel()
	for name, cancel := range map[string]func(f *fixture, storeID ids.StoreID) ([]uuid.UUID, error){
		"by_scheduler": func(f *fixture, _ ids.StoreID) ([]uuid.UUID, error) {
			return f.module.CancelScheduledBy(context.Background(), social.ScheduleByDelegation, []string{"sess"}, social.CancelAuthorityLost)
		},
		"delegated_of_store": func(f *fixture, storeID ids.StoreID) ([]uuid.UUID, error) {
			return f.module.CancelDelegatedSchedulesOfStore(context.Background(), storeID, social.CancelAuthorityLost)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			storeID, _ := f.exposableStore(t)
			f.schedule(t, storeID, f.draft(t, storeID), time.Hour, f.delegated("sess"))
			testdb.BetweenAttempts(t, f.db, "social.post_schedules", "40001", func() {
				mustV[[]uuid.UUID](t)(cancel(f, storeID))
			})

			list, err := cancel(f, storeID)
			must(t, err)

			if len(list) != 0 {
				t.Fatalf("重跑時排程已被別人取消，仍回傳 %v", list)
			}
		})
	}
}

func TestRecordViewReportsNothingCountedWhenTheRerunFindsThePostGone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "貼文")
	testdb.BetweenAttempts(t, f.db, "social.post_views", "40001", func() {
		f.exec(t, "UPDATE social.posts SET deleted_at = updated_at, image_key = NULL, image_asset_id = NULL WHERE id = $1", p.ID)
	})

	counted, err := f.module.RecordView(ctx, social.Caller{}, p.ID, social.Viewer{AccountID: idfixture.Account(1)})
	must(t, err)

	if counted {
		t.Fatal("提交的那一次沒有計入瀏覽")
	}
}
