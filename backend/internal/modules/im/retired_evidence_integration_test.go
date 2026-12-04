//go:build integration

package im_test

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func TestStoreRetirementKeepsReportCaseHold(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1), f.s1, "退場前的訊息")
	messageID := mustMessageID(t, f, b1)
	caseID := uuid.NewV7()
	var rows []im.EvidenceSnapshot
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		var err error
		rows, err = f.m.FreezeEvidenceSnapshots(ctx, im.EvidenceFreezeInput{
			CaptureID: caseID, Holder: preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID},
			CapturedAt: f.clock(), Refs: []im.EvidenceRef{{Kind: "CHAT_MESSAGE", ID: messageID}},
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("要凍結一份聊天證據：%+v", rows)
	}
	snapshotID := rows[0].ID
	if n := f.scalar(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'im' AND snapshot_id = $1 AND holder_kind = 'REPORT_CASE' AND holder_id = $2 AND until IS NULL`, snapshotID, caseID); n != 1 {
		t.Fatalf("檢舉快照應有 indefinite case hold：%d", n)
	}
	f.jobs.reset()
	at := f.clock()
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return f.m.OnStoreRetired(ctx, seller.StoreRetired{StoreID: f.s1, OccurredAt: at})
	}); err != nil {
		t.Fatal(err)
	}
	if n := f.jobs.count("im.erase_party"); n != 1 {
		t.Fatalf("退場事件仍要排聊天抹除 job：%d", n)
	}
	if n := f.scalar(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'im' AND snapshot_id = $1 AND holder_kind = 'REPORT_CASE' AND holder_id = $2 AND until IS NULL`, snapshotID, caseID); n != 1 {
		t.Fatal("im StoreRetired 不得設定或縮短 REPORT_CASE hold")
	}
}
