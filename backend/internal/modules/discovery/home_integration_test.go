//go:build integration

package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestReplaceHomeLayoutChecksVersionAndRecordsOrderedAudit(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	ctx := context.Background()
	blocks := []HomeBlockInput{otherInput(HomeBlockPosts, "posts"), otherInput(HomeBlockRecommendedSellers, "shops")}
	if _, err := x.module.ReplaceHomeLayout(ctx, homeActor(), 0, blocks); !errors.Is(err, ErrHomeLayoutVersionConflict) {
		t.Fatalf("stale version error = %v", err)
	}
	if _, err := x.module.ReplaceHomeLayout(ctx, homeActor(), 1, blocks); err != nil {
		t.Fatal(err)
	}
	layout, err := x.module.HomeLayout(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if layout.Version != 2 || len(layout.Blocks) != 2 || layout.Blocks[0].Position != 1 || layout.Blocks[0].Kind != HomeBlockPosts || layout.Blocks[1].Position != 2 || layout.Blocks[1].Kind != HomeBlockRecommendedSellers {
		t.Fatalf("replaced layout = %+v", layout)
	}
	var count int
	var raw []byte
	if err := x.d.Pool().QueryRow(ctx, `SELECT count(*) OVER (), detail FROM adminaudit.records WHERE target_type = 'discovery_home_layout' AND target_id = 'singleton' AND admin_id = '00000000-0000-7000-8000-000000000007' LIMIT 1`).Scan(&count, &raw); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("audit rows = %d, want one successful write", count)
	}
	var detail struct {
		Version int64 `json:"version"`
		Blocks  []struct {
			Kind         HomeBlockKind `json:"kind"`
			CollectionID string        `json:"collection_id"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(raw, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Version != 2 || len(detail.Blocks) != 2 || detail.Blocks[0].Kind != HomeBlockPosts || detail.Blocks[1].Kind != HomeBlockRecommendedSellers || strings.Contains(string(raw), "title") || strings.Contains(string(raw), "intro") {
		t.Fatalf("audit detail = %s", raw)
	}
}

func TestTwentyBlockHomeLayoutAuditFits(t *testing.T) {
	t.Parallel()
	x := newFixture(t)
	collectionID := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000301")
	x.collections.exists[collectionID] = true
	text := strings.Repeat("a", 100)
	blocks := make([]HomeBlockInput, MaxHomeBlocks)
	for i := range blocks {
		blocks[i] = HomeBlockInput{
			Kind: HomeBlockCollection, CollectionID: &collectionID,
			TitleZhTW: text, TitleEn: text, IntroZhTW: text, IntroEn: text,
		}
	}
	if _, err := x.module.ReplaceHomeLayout(context.Background(), homeActor(), 1, blocks); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	var size int
	if err := x.d.Pool().QueryRow(context.Background(), `SELECT detail, octet_length(detail::text) FROM adminaudit.records WHERE target_type = 'discovery_home_layout' AND target_id = 'singleton'`).Scan(&raw, &size); err != nil {
		t.Fatal(err)
	}
	if size > adminaudit.MaxDetailBytes {
		t.Fatalf("20-block audit detail has %d bytes, limit %d", size, adminaudit.MaxDetailBytes)
	}
	var detail struct {
		Version int64             `json:"version"`
		Blocks  []json.RawMessage `json:"blocks"`
	}
	if err := json.Unmarshal(raw, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Version != 2 || len(detail.Blocks) != MaxHomeBlocks || strings.Contains(string(raw), "title") || strings.Contains(string(raw), "intro") {
		t.Fatalf("20-block audit detail = %s", raw)
	}
}

func homeActor() adminaudit.Actor {
	return adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "/hawkr.admin.discovery.v1.DiscoveryAdminService/ReplaceHomeLayout"}
}

func otherInput(kind HomeBlockKind, title string) HomeBlockInput {
	return HomeBlockInput{Kind: kind, TitleZhTW: title, TitleEn: title}
}
