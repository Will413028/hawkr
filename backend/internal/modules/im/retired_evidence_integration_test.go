//go:build integration

package im_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
)

func TestStoreRetirementKeepsReportCaseHold(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "退場前的訊息")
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
	if n := f.scalar(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'im' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2 AND until IS NULL`, snapshotID, caseID); n != 1 {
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
	if n := f.scalar(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'im' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2 AND until IS NULL`, snapshotID, caseID); n != 1 {
		t.Fatal("im StoreRetired 不得設定或縮短 REPORT_CASE hold")
	}
}

func TestReportEvidenceFreezeMissingMessageReturnsCatalogNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.say(t, f.buyerParty(b1.UUID()), f.s1, "會被抹除的訊息")
	erasedID := mustMessageID(t, f, b1)
	f.exec(t, "UPDATE im.messages SET erased_at = now(), content = NULL WHERE id = $1", erasedID)
	for name, id := range map[string]uuid.UUID{"unknown message": uuid.NewV7(), "erased message": erasedID} {
		t.Run(name, func(t *testing.T) {
			caseID := uuid.NewV7()
			err := f.db.InTx(ctx, func(ctx context.Context) error {
				_, err := f.m.FreezeEvidenceSnapshots(ctx, im.EvidenceFreezeInput{
					CaptureID: caseID, Holder: preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID},
					CapturedAt: f.clock(), Refs: []im.EvidenceRef{{Kind: "CHAT_MESSAGE", ID: id}},
				})
				return err
			})
			var typed *apperr.Error
			if !errors.As(err, &typed) || typed.Kind() != apperr.KindNotFound || errsentence.Of(typed) != "找不到這則訊息" {
				t.Fatalf("missing chat message must return catalog NotFound: %v", err)
			}
		})
	}
}

func TestEvidenceFreezeInvalidCaptureIsPlainError(t *testing.T) {
	t.Parallel()
	f := setup(t)
	caseID := uuid.NewV7()
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		_, err := f.m.FreezeEvidenceSnapshots(ctx, im.EvidenceFreezeInput{
			CaptureID: caseID, Holder: preservation.Holder{Kind: "OTHER", ID: caseID},
			CapturedAt: f.clock(), Refs: []im.EvidenceRef{{Kind: "CHAT_MESSAGE", ID: uuid.NewV7()}},
		})
		return err
	})
	var typed *apperr.Error
	if err == nil || errors.As(err, &typed) {
		t.Fatalf("invalid capture must be a plain caller-contract error: %v", err)
	}
}
