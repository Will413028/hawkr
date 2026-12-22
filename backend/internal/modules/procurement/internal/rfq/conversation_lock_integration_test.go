//go:build integration

package rfq_test

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (f *fixture) deletingConversation(ctx context.Context) (commit func()) {
	t := f.t
	t.Helper()
	held, release := make(chan struct{}), make(chan struct{})
	deleted := make(chan error, 1)
	go func() {
		deleted <- f.d.InTx(ctx, func(ctx context.Context) error {
			if _, err := f.d.Conn(ctx).Exec(ctx, `UPDATE procurement.conversations SET deleted_at = $2 WHERE request_id = $1`, f.request, f.now); err != nil {
				return err
			}
			close(held)
			<-release
			return nil
		})
	}()
	select {
	case <-held:
	case err := <-deleted:
		t.Fatalf("刪除交易沒有走到持鎖：%v", err)
	}
	return func() {
		close(release)
		must(t, <-deleted)
	}
}

func (f *fixture) wantBlockedThenNotFound(call func(context.Context) error) {
	t := f.t
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	commit := f.deletingConversation(ctx)
	done := make(chan error, 1)
	go func() { done <- call(ctx) }()
	for f.count(`pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%LockRequestConversationDeleted%'`) == 0 {
		select {
		case err := <-done:
			commit()
			t.Fatalf("沒有等對話列的鎖就結束了：%v", err)
		case <-ctx.Done():
			commit()
			t.Fatal("逾時：沒有卡在對話列的鎖上")
		case <-time.After(5 * time.Millisecond):
		}
	}
	commit()
	wantKind(t, <-done, apperr.KindNotFound)
}

func TestPreviewPublicationWaitsForAConcurrentConversationDeletionAndThenRefuses(t *testing.T) {
	f := newFixture(t)
	in := f.publicationIn()
	f.wantBlockedThenNotFound(func(ctx context.Context) error {
		_, err := f.service().PreviewPublication(ctx, in)
		return err
	})
	if n := f.count("procurement.rfq_publication_approvals"); n != 0 {
		t.Fatalf("刪除後不能留下核准：%d", n)
	}
}

func TestExecutePublicationWaitsForAConcurrentConversationDeletionAndThenRefuses(t *testing.T) {
	f := newFixture(t)
	in := f.executeIn(f.approved(f.publicationIn()))
	f.wantBlockedThenNotFound(func(ctx context.Context) error {
		_, err := f.service().ExecutePublication(ctx, in)
		return err
	})
	if n := f.count("procurement.rfq_publications"); n != 0 {
		t.Fatalf("刪除後不能發布：%d", n)
	}
}
