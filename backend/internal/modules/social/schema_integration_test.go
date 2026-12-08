//go:build integration

package social_test

import (
	"context"
	"regexp"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func stringsOf[T ~string](vs []T) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = string(v)
	}
	return out
}

func TestChecksMatchGo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	upperSnake := regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)*$`)
	for _, tt := range []struct {
		table, name string
		values      []string
	}{
		{"posts", "posts_status_check", stringsOf(social.PostStatusValues())},
		{"comments", "comments_actor_kind_check", stringsOf(social.ActorKindValues())},
		{"comment_likes", "comment_likes_actor_kind_check", stringsOf(social.ActorKindValues())},
		{"forum_entries", "forum_entries_actor_kind_check", stringsOf(social.ActorKindValues())},
		{"hides", "hides_reason_category_check", stringsOf(policy.CommunityAssessable())},
		{"sanctions", "sanctions_reason_category_check", stringsOf(policy.CommunityAssessable())},
		{"sanctions", "sanctions_kind_check", stringsOf(social.SanctionKindValues())},
		{"post_schedules", "post_schedules_by_kind_check", stringsOf(social.ScheduleKindValues())},
		{"post_schedules", "post_schedules_state_check", stringsOf(social.ScheduleStateValues())},
		{"post_schedules", "post_schedules_reason_check", stringsOf(social.CancelReasonValues())},
	} {
		for _, v := range tt.values {
			if !upperSnake.MatchString(v) {
				t.Fatalf("%s：%q 不是 UPPER_SNAKE", tt.name, v)
			}
		}
		var def string
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = $1::regclass AND conname = $2", "social."+tt.table, tt.name).Scan(&def))
		var actual []string
		for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(def, -1) {
			actual = append(actual, m[1])
		}
		slices.Sort(actual)
		want := slices.Clone(tt.values)
		slices.Sort(want)
		if !slices.Equal(actual, want) {
			t.Fatalf("%s：DB=%v Go=%v", tt.name, actual, want)
		}
	}
}

func TestSamePostIsEnforcedByTheDatabase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p1 := f.publishedPost(t, storeID, "一")
	p2 := f.publishedPost(t, storeID, "二")
	b := f.newBuyer(t)
	c1 := mustV[social.Comment](t)(f.module.CreateComment(ctx, f.asBuyer(b), social.CommentInput{PostID: p1.ID, Body: "x"}))
	ins := func(post, parent, replyTo any) error {
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO social.comments (id, post_id, parent_id, reply_to_id, actor_kind, actor_id, body, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 'STORE', 1, 'x', now(), now())`, uuid.NewV7(), post, parent, replyTo)
		return err
	}
	if err := ins(p2.ID, c1.ID, nil); err == nil {
		t.Fatal("parent 在別篇要被拒絕")
	}
	if err := ins(p2.ID, nil, c1.ID); err == nil {
		t.Fatal("reply_to 在別篇要被拒絕")
	}
	if err := ins(p1.ID, nil, c1.ID); err == nil {
		t.Fatal("reply_to 沒有 parent 要被拒絕")
	}
	if err := ins(p1.ID, c1.ID, c1.ID); err != nil {
		t.Fatalf("同篇可以：%v", err)
	}
	e1 := mustV[social.ForumEntry](t)(f.module.CreateForumEntry(ctx, f.asBuyer(b), social.ForumInput{StoreID: storeID, Body: "x"}))
	other, _ := f.exposableStore(t)
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO social.forum_entries (id, store_id, parent_id, actor_kind, actor_id, body, created_at, updated_at)
		VALUES ($1, $2, $3, 'STORE', 1, 'x', now(), now())`, uuid.NewV7(), other, e1.ID)
	if err == nil {
		t.Fatal("討論區的 parent 在別家店要被拒絕")
	}
}

func TestStatsRejectNegativeCounts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	p := f.publishedPost(t, storeID, "x")
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE social.post_stats SET like_count = -1 WHERE post_id = $1", p.ID); err == nil {
		t.Fatal("負數要被拒絕")
	}
}

func TestReplyIndexesAreOnTheCountedFlag(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for _, name := range []string{"comments_replies", "forum_entries_replies"} {
		var def string
		if err := f.db.Conn(context.Background()).QueryRow(context.Background(),
			"SELECT indexdef FROM pg_indexes WHERE schemaname = 'social' AND indexname = $1", name).Scan(&def); err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if !regexp.MustCompile(`WHERE counted$`).MatchString(def) {
			t.Errorf("%s 的述詞要是旗標 counted：%s", name, def)
		}
	}
}
