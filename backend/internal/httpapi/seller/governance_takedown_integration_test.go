//go:build integration

package seller_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type seededContent struct {
	post, comment, entry                  uuid.UUID
	buyerComment, deletedPost, deletedCmt uuid.UUID
	buyerEntry, deletedEntry              uuid.UUID
}

func (f *adminFixture) seedContent(t *testing.T, storeID ids.StoreID) seededContent {
	t.Helper()
	c := seededContent{post: uuid.NewV7(), comment: uuid.NewV7(), entry: uuid.NewV7(), buyerComment: uuid.NewV7(), deletedPost: uuid.NewV7(),
		deletedCmt: uuid.NewV7(), buyerEntry: uuid.NewV7(), deletedEntry: uuid.NewV7()}
	now := time.Now()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO social.posts (id, store_id, body, status, published_at, created_at, updated_at) VALUES ($1, $2, '貼文', 'PUBLISHED', $3, $3, $3)`, []any{c.post, storeID, now}},
		{`INSERT INTO social.comments (id, post_id, actor_kind, actor_id, body, created_at, updated_at) VALUES ($1, $2, 'STORE', $3, '留言', $4, $4)`, []any{c.comment, c.post, storeID, now}},
		{`INSERT INTO social.forum_entries (id, store_id, actor_kind, actor_id, body, created_at, updated_at) VALUES ($1, $2, 'STORE', $2, '討論', $3, $3)`, []any{c.entry, storeID, now}},
		{`INSERT INTO social.comments (id, post_id, actor_kind, actor_id, body, created_at, updated_at) VALUES ($1, $2, 'BUYER', '00000000-0000-7000-800b-000000000007', '買家的留言', $3, $3)`, []any{c.buyerComment, c.post, now}},
		{`INSERT INTO social.forum_entries (id, store_id, actor_kind, actor_id, body, created_at, updated_at) VALUES ($1, $2, 'BUYER', '00000000-0000-7000-800b-000000000007', '買家的討論', $3, $3)`, []any{c.buyerEntry, storeID, now}},
		{`INSERT INTO social.posts (id, store_id, body, status, published_at, created_at, updated_at, deleted_at) VALUES ($1, $2, '已刪除的貼文', 'PUBLISHED', $3, $3, $3, $3)`, []any{c.deletedPost, storeID, now}},
		{`INSERT INTO social.comments (id, post_id, actor_kind, actor_id, body, created_at, updated_at, deleted_at) VALUES ($1, $2, 'STORE', $3, NULL, $4, $4, $4)`, []any{c.deletedCmt, c.post, storeID, now}},
		{`INSERT INTO social.forum_entries (id, store_id, actor_kind, actor_id, body, created_at, updated_at, deleted_at) VALUES ($1, $2, 'STORE', $2, NULL, $3, $3, $3)`, []any{c.deletedEntry, storeID, now}},
	} {
		if _, err := f.db.Conn(context.Background()).Exec(context.Background(), q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func (f *adminFixture) takedownRequest(storeID ids.StoreID, refs ...*modsharedpb.ContentRef) *modpb.CreateMeasureRequest {
	return &modpb.CreateMeasureRequest{
		RequestId: uuid.New().String(), Subject: &modpb.CreateMeasureRequest_StoreId{StoreId: sid(storeID)}, Statement: "內容違規", Note: "內部紀錄",
		Measure: &modpb.CreateMeasureRequest_ContentTakedown{ContentTakedown: &modpb.ContentTakedownInput{
			Contents: takedownInputs(refs...),
			Violation: &modpb.ViolationBasis{Finding: &modpb.NewFinding{
				Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW}},
		}},
	}
}

func fieldsOf(err error) []string {
	var fields []string
	if ce := (*connect.Error)(nil); errors.As(err, &ce) {
		for _, d := range ce.Details() {
			if v, e := d.Value(); e == nil {
				if br, ok := v.(*errdetails.BadRequest); ok {
					for _, fv := range br.GetFieldViolations() {
						fields = append(fields, fv.GetField())
					}
				}
			}
		}
	}
	return fields
}

func (f *adminFixture) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	f.scan(t, &n, sql, args...)
	return n
}

func TestCreateContentTakedownRejectsContentOfAnotherStoreOrMissing(t *testing.T) {
	t.Parallel()
	f := setupAdmin(t)
	ctx := context.Background()
	_, target := f.newSeller(t, "被處分的店")
	_, other := f.newSeller(t, "別家的店")
	mine, theirs := f.seedContent(t, target.StoreID), f.seedContent(t, other.StoreID)
	for name, tc := range map[string]struct {
		refs []*modsharedpb.ContentRef
		want string
	}{
		"別家店的貼文":       {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: mine.post.String()}, {Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: theirs.post.String()}}, "content_takedown.contents[1]"},
		"別家店的留言":       {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_COMMENT, Id: theirs.comment.String()}}, "content_takedown.contents[0]"},
		"別家店的討論":       {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_FORUM_ENTRY, Id: theirs.entry.String()}}, "content_takedown.contents[0]"},
		"不存在的貼文":       {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: uuid.NewV7().String()}}, "content_takedown.contents[0]"},
		"種類對不上":        {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_COMMENT, Id: mine.post.String()}}, "content_takedown.contents[0]"},
		"買家在這家店貼文下的留言": {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_COMMENT, Id: mine.buyerComment.String()}}, "content_takedown.contents[0]"},
		"買家的討論區留言":     {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: mine.post.String()}, {Kind: commonpb.SubjectKind_SUBJECT_KIND_FORUM_ENTRY, Id: mine.buyerEntry.String()}}, "content_takedown.contents[1]"},
		"已刪除的貼文":       {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: mine.deletedPost.String()}}, "content_takedown.contents[0]"},
		"已刪除的留言":       {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_COMMENT, Id: mine.deletedCmt.String()}}, "content_takedown.contents[0]"},
		"已刪除的討論區留言":    {[]*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_FORUM_ENTRY, Id: mine.deletedEntry.String()}}, "content_takedown.contents[0]"},
	} {
		_, err := f.governance.CreateMeasure(ctx, connect.NewRequest(f.takedownRequest(target.StoreID, tc.refs...)))
		if connect.CodeOf(err) != connect.CodeInvalidArgument || !slices.Equal(fieldsOf(err), []string{tc.want}) {
			t.Fatalf("%s：err=%v fields=%v，預期 invalid_argument 指 %s", name, err, fieldsOf(err), tc.want)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures"); n != 0 {
		t.Fatalf("被拒絕的請求不該建立措施：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM social.content_takedowns"); n != 0 {
		t.Fatalf("被拒絕的請求不該寫複本：%d", n)
	}
}

func TestContentTakedownThroughConnectWritesAndRemovesTheSocialCopy(t *testing.T) {
	t.Parallel()
	f := setupAdmin(t)
	ctx := context.Background()
	_, s := f.newSeller(t, "有貼文的店")
	c := f.seedContent(t, s.StoreID)
	created, err := f.governance.CreateMeasure(ctx, connect.NewRequest(f.takedownRequest(s.StoreID,
		&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: c.post.String()},
		&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_COMMENT, Id: c.comment.String()},
		&modsharedpb.ContentRef{Kind: commonpb.SubjectKind_SUBJECT_KIND_FORUM_ENTRY, Id: c.entry.String()})))
	if err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM social.content_takedowns WHERE measure_id = $1", created.Msg.GetMeasure().GetId()); n != 3 {
		t.Fatalf("複本 %d 列，預期 3", n)
	}
	if n := f.count(t, "SELECT count(*) FROM social.comments WHERE id = $1 AND NOT counted", c.comment); n != 1 {
		t.Fatal("留言的旗標要同 transaction 變成不計入")
	}
	if n := f.count(t, "SELECT count(*) FROM social.forum_entries WHERE id = $1 AND NOT counted", c.entry); n != 1 {
		t.Fatal("討論區留言的旗標要同 transaction 變成不計入")
	}
	mid := created.Msg.GetMeasure().GetId()
	if n := f.count(t, "SELECT count(*) FROM moderation.measure_contents WHERE measure_id = $1 AND evidence_owner_kind = 'SOCIAL' AND evidence_snapshot_id IS NOT NULL", mid); n != 3 {
		t.Fatalf("三則內容都由 social 在措施當下存快照：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM moderation.measure_contents mc JOIN social.evidence_snapshots e ON e.id = mc.evidence_snapshot_id
		WHERE mc.measure_id = $1 AND mc.content_kind = 'POST' AND e.content->>'body' = '貼文' AND e.content->>'post_id' = $2`, mid, c.post.String()); n != 1 {
		t.Fatal("貼文的本文與連結")
	}
	if n := f.count(t, `SELECT count(*) FROM moderation.measure_contents mc JOIN social.evidence_snapshots e ON e.id = mc.evidence_snapshot_id
		WHERE mc.measure_id = $1 AND mc.content_kind = 'COMMENT' AND e.content->>'body' = '留言' AND e.content->>'post_id' = $2`, mid, c.post.String()); n != 1 {
		t.Fatal("留言連到所屬貼文")
	}
	if n := f.count(t, `SELECT count(*) FROM moderation.measure_contents mc JOIN social.evidence_snapshots e ON e.id = mc.evidence_snapshot_id
		WHERE mc.measure_id = $1 AND mc.content_kind = 'FORUM_ENTRY' AND e.content->>'body' = '討論' AND e.store_id = $2`, mid, s.StoreID); n != 1 {
		t.Fatal("討論區留言屬於店家的討論串")
	}
	if got := created.Msg.GetMeasure().GetContentBodies(); len(got) != 3 {
		t.Fatalf("後台回應帶三則全文：%v", got)
	}
	id := ids.MustParse[ids.MeasureID](created.Msg.GetMeasure().GetId())
	if _, err := f.moderation.RevokeMeasure(ctx, moderation.RevokeMeasureInput{Action: "test", AdminID: f.adminID, MeasureID: id, ExpectedVersion: 1, Reason: moderation.RevokeAdminCorrection}); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM social.content_takedowns"); n != 0 {
		t.Fatalf("撤銷後複本 %d 列，預期 0", n)
	}
	if n := f.count(t, "SELECT count(*) FROM social.comments WHERE id = $1 AND counted", c.comment); n != 1 {
		t.Fatal("撤銷後留言的旗標恢復")
	}
	if n := f.count(t, "SELECT count(*) FROM social.forum_entries WHERE id = $1 AND counted", c.entry); n != 1 {
		t.Fatal("撤銷後討論區留言的旗標恢復")
	}
}

func TestContentTakedownRollsBackWithTheCallersTransaction(t *testing.T) {
	t.Parallel()
	f := setupAdmin(t)
	ctx := context.Background()
	_, s := f.newSeller(t, "有貼文的店")
	c := f.seedContent(t, s.StoreID)
	finding := moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Spam, Severity: moderation.SeverityLow}}
	errRollback := errors.New("rollback")
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.moderation.CreateMeasureInTx(ctx, moderation.CreateMeasureInput{Action: "test",
			AdminID: f.adminID, StoreID: s.StoreID, Kind: moderation.MeasureContentTakedown, Statement: "內容違規", Note: "內部紀錄", Violation: &finding,
			Takedown: &moderation.ContentTakedown{Contents: []moderation.TakedownContent{
				takedownSnapshot(contentkind.ContentRef{Kind: contentkind.Post, ID: c.post}), takedownSnapshot(contentkind.ContentRef{Kind: contentkind.Comment, ID: c.comment}),
			}},
		}); err != nil {
			return err
		}
		if n := f.countIn(ctx, "SELECT count(*) FROM social.content_takedowns"); n != 2 {
			t.Errorf("同 transaction 內應已寫入複本：%d", n)
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures"); n != 0 {
		t.Fatalf("回滾後措施還在：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM social.content_takedowns"); n != 0 {
		t.Fatalf("回滾後複本還在：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM social.comments WHERE id = $1 AND counted", c.comment); n != 1 {
		t.Fatal("回滾後留言的旗標不該變")
	}
}

func (f *adminFixture) countIn(ctx context.Context, sql string) int64 {
	var n int64
	if err := f.db.Conn(ctx).QueryRow(ctx, sql).Scan(&n); err != nil {
		return -1
	}
	return n
}

func TestContentTakedownThroughCreateInTxChecksOnlyWhoseContentItIs(t *testing.T) {
	t.Parallel()
	f := setupAdmin(t)
	ctx := context.Background()
	_, target := f.newSeller(t, "被處分的店")
	_, other := f.newSeller(t, "別家的店")
	mine, theirs := f.seedContent(t, target.StoreID), f.seedContent(t, other.StoreID)
	finding := moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Spam, Severity: moderation.SeverityLow}}
	create := func(ref contentkind.ContentRef) error {
		return f.db.InTx(ctx, func(ctx context.Context) error {
			_, err := f.moderation.CreateMeasureInTx(ctx, moderation.CreateMeasureInput{Action: "test",
				AdminID: f.adminID, StoreID: target.StoreID, Kind: moderation.MeasureContentTakedown, Statement: "內容違規", Note: "內部紀錄", Violation: &finding,
				Takedown: &moderation.ContentTakedown{Contents: []moderation.TakedownContent{takedownSnapshot(ref)}},
			})
			return err
		})
	}
	for name, ref := range map[string]contentkind.ContentRef{
		"別家店的貼文": {Kind: contentkind.Post, ID: theirs.post},
		"買家的留言":  {Kind: contentkind.Comment, ID: mine.buyerComment},
	} {
		if err := create(ref); err == nil {
			t.Fatalf("%s：應被拒絕", name)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures"); n != 0 {
		t.Fatalf("被拒絕後不該有措施：%d", n)
	}
	for name, ref := range map[string]contentkind.ContentRef{
		"自家已刪除的貼文": {Kind: contentkind.Post, ID: mine.deletedPost},
		"已清除的討論區":  {Kind: contentkind.ForumEntry, ID: uuid.NewV7()},
	} {
		if err := create(ref); err != nil {
			t.Fatalf("%s：應成立：%v", name, err)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures"); n != 2 {
		t.Fatalf("措施 %d 個，預期 2", n)
	}
	if n := f.count(t, "SELECT count(*) FROM social.content_takedowns"); n != 0 {
		t.Fatalf("沒有公開可見的內容，不該有複本：%d", n)
	}
}

func takedownSnapshot(ref contentkind.ContentRef) moderation.TakedownContent {
	return moderation.TakedownContent{ContentRef: ref}
}
