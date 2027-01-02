//go:build integration

package moderation

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var errNoDecidedMeasure = errors.New("案件沒有建立措施")

const liftAction = "/test/RevokeBuyerMeasure"

const (
	socialTakedownRows = "SELECT count(*) FROM social.content_takedowns WHERE comment_id = $1"
	imTakedownRows     = "SELECT count(*) FROM im.content_takedowns WHERE message_id = $1"
	reviewTakedownRows = "SELECT count(*) FROM review.content_takedowns WHERE review_id = $1 AND content_kind = 'REVIEW'"
)

func (f *fixture) takenDown(t *testing.T, kind contentkind.Kind, id uuid.UUID, authorBuyerID ids.BuyerID) ids.MeasureID {
	t.Helper()
	ctx := context.Background()
	takedown := contentaction.Takedown{MeasureID: ids.New[ids.MeasureID](uuid.NewV7), BuyerID: authorBuyerID, OccurredAt: f.clock(), Contents: []contentkind.ContentRef{{Kind: kind, ID: id}}}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		var err error
		switch kind {
		case contentkind.ChatMessage:
			_, err = f.im.ApplyTakedown(ctx, takedown)
		case contentkind.Review:
			_, err = f.review.ApplyTakedown(ctx, takedown)
		case contentkind.Comment, contentkind.ForumEntry, contentkind.Post:
			_, err = f.social.ApplyTakedown(ctx, takedown)
		case contentkind.ReviewReply, contentkind.Product, contentkind.Buyer, contentkind.Store:
			t.Fatalf("夾具沒有 %s 的買家內容下架", kind)
		}
		return err
	}))
	return takedown.MeasureID
}

func (f *fixture) takedownOf(t *testing.T, contentID uuid.UUID) ids.MeasureID {
	t.Helper()
	var id ids.MeasureID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), `SELECT m.id FROM moderation.measures m
		JOIN moderation.measure_contents c ON c.measure_id = m.id
		WHERE c.content_id = $1 AND m.kind = 'CONTENT_TAKEDOWN' AND m.status = 'ENFORCED'`, contentID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) liftBuyerTakedown(measureID ids.MeasureID) error {
	ctx := context.Background()
	m, err := f.module.BuyerMeasure(ctx, measureID)
	if err != nil {
		return err
	}
	_, err = f.module.RevokeBuyerMeasure(ctx, RevokeBuyerMeasureInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: liftAction}, MeasureID: measureID, ExpectedVersion: m.Version, Reason: RevokeAdminCorrection,
	})
	return err
}

func (f *fixture) reverse(caseID ids.CaseID) (CaseDetail, error) {
	ctx := context.Background()
	d, err := f.module.Case(ctx, caseID)
	if err != nil {
		return CaseDetail{}, err
	}
	measureID := decidedMeasure(d)
	if measureID == nil {
		return CaseDetail{}, errNoDecidedMeasure
	}
	if err := f.liftBuyerTakedown(*measureID); err != nil {
		return CaseDetail{}, err
	}
	return f.module.Case(ctx, caseID)
}
