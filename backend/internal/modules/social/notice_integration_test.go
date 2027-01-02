//go:build integration

package social_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type noticeWorld struct {
	*fixture
	t       *testing.T
	storeID ids.StoreID

	noticeMu sync.Mutex
	notices  []social.PostVisible
	during   func(social.PostVisible) error
}

func newNoticeWorld(t *testing.T) *noticeWorld {
	t.Helper()
	w := &noticeWorld{fixture: setup(t), t: t}
	w.storeID, _ = w.exposableStore(t)
	events.Subscribe(w.bus, func(_ context.Context, e social.PostVisible) error {
		if w.during != nil {
			if err := w.during(e); err != nil {
				return err
			}
		}
		w.noticeMu.Lock()
		defer w.noticeMu.Unlock()
		w.notices = append(w.notices, e)
		return nil
	})
	return w
}

func (w *noticeWorld) notify() {
	w.t.Helper()
	must(w.t, w.module.NotifyFollowers(context.Background()))
}

func (w *noticeWorld) expect(want ...uuid.UUID) {
	w.t.Helper()
	w.noticeMu.Lock()
	defer w.noticeMu.Unlock()
	var got []uuid.UUID
	for _, e := range w.notices {
		got = append(got, e.PostID)
	}
	if !slices.Equal(got, want) {
		w.t.Fatalf("notified posts = %v, want %v", got, want)
	}
}

func TestPublishedPostNotifiesFollowersOnce(t *testing.T) {
	t.Parallel()
	w := newNoticeWorld(t)
	p := w.publishedPost(t, w.storeID, "新貼文")
	w.expect()
	w.advance(time.Minute)
	w.notify()
	w.notify()
	w.expect(p.ID)
	got := w.notices[0]
	if got.StoreID != w.storeID || !got.OccurredAt.Equal(w.clock()) || got.EventID == uuid.Nil() {
		t.Fatalf("event = %+v", got)
	}
}

func TestHeldPostNotifiesFollowersOnlyAfterRelease(t *testing.T) {
	t.Parallel()
	w := newNoticeWorld(t)
	p := w.publishedPost(t, w.storeID, "扣住")
	w.exec(t, `INSERT INTO social.match_holds (post_id, created_at) VALUES ($1, $2)`, p.ID, w.clock())
	w.notify()
	w.expect()
	w.exec(t, `DELETE FROM social.match_holds WHERE post_id = $1`, p.ID)
	w.notify()
	w.notify()
	w.expect(p.ID)
}

func TestPostOfAHiddenStoreNotifiesAfterTheStoreReturns(t *testing.T) {
	t.Parallel()
	w := newNoticeWorld(t)
	p := w.publishedPost(t, w.storeID, "停權")
	w.setExposable(t, w.storeID, false)
	w.notify()
	w.expect()
	w.setExposable(t, w.storeID, true)
	w.advance(time.Hour)
	w.notify()
	w.notify()
	w.expect(p.ID)
}

func TestPostsOlderThanSevenDaysAreNotAnnounced(t *testing.T) {
	t.Parallel()
	w := newNoticeWorld(t)
	old := w.publishedPost(t, w.storeID, "太舊")
	w.advance(time.Second)
	recent := w.publishedPost(t, w.storeID, "還新")
	w.advance(7*24*time.Hour - time.Second)
	w.notify()
	w.expect(recent.ID)
	if w.scalar(t, `SELECT count(*) FROM social.posts WHERE id = $1 AND followers_notified_at IS NULL`, old.ID) != 1 {
		t.Fatal("an expired post stays unannounced")
	}
}

func TestPostRepublishedAfterTheWindowIsNotAnnounced(t *testing.T) {
	t.Parallel()
	w := newNoticeWorld(t)
	p := w.publishedPost(t, w.storeID, "隔很久才重新發布")
	st := w.store(t, w.storeID)
	hidden, err := w.module.UnpublishPost(context.Background(), st, p.ID, p.Version, nil)
	must(t, err)
	w.advance(8 * 24 * time.Hour)
	_, err = w.module.PublishPost(context.Background(), st, p.ID, hidden.Version, nil)
	must(t, err)
	w.notify()
	w.expect()
}

func TestRepublishedPostDoesNotNotifyAgain(t *testing.T) {
	t.Parallel()
	w := newNoticeWorld(t)
	p := w.publishedPost(t, w.storeID, "下架再發布")
	w.notify()
	w.exec(t, `UPDATE social.posts SET status = 'UNPUBLISHED' WHERE id = $1`, p.ID)
	w.notify()
	w.exec(t, `UPDATE social.posts SET status = 'PUBLISHED' WHERE id = $1`, p.ID)
	w.notify()
	w.expect(p.ID)
}

func TestConcurrentNoticeRunsAnnounceOnce(t *testing.T) {
	t.Parallel()
	w := newNoticeWorld(t)
	p := w.publishedPost(t, w.storeID, "並行")
	second := make(chan error, 1)
	var once sync.Once
	w.during = func(social.PostVisible) error {
		once.Do(func() {
			go func() { second <- w.module.NotifyFollowers(context.Background()) }()
			deadline := time.Now().Add(10 * time.Second)
			for w.scalar(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
				if time.Now().After(deadline) {
					t.Error("the second run never waited on the post lock")
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
		return nil
	}
	w.notify()
	must(t, <-second)
	w.expect(p.ID)
}

func TestOneFailingPostDoesNotBlockTheOthers(t *testing.T) {
	t.Parallel()
	w := newNoticeWorld(t)
	broken := w.publishedPost(t, w.storeID, "壞掉")
	w.advance(time.Second)
	fine := w.publishedPost(t, w.storeID, "正常")
	boom := errors.New("intake down")
	w.during = func(e social.PostVisible) error {
		if e.PostID == broken.ID {
			return boom
		}
		return nil
	}
	if err := w.module.NotifyFollowers(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	w.expect(fine.ID)
	w.during = nil
	w.notify()
	w.expect(fine.ID, broken.ID)
}
