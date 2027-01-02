//go:build integration

package moderation

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestACaseBoundStoreMeasureCitingAnExistingFindingConcludesAsViolation(t *testing.T) {
	t.Parallel()
	for name, kind := range map[string]MeasureKind{"警告": MeasureWarning, "下架": MeasureContentTakedown} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			w := f.world(t)
			ctx := context.Background()
			closed := record[CaseClosedEvent](f)
			earlier := mustV[CreateMeasureResult](t)(f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test",
				AdminID: idfixture.Admin(3), StoreID: w.storeID, Kind: MeasureWarning, Statement: "先前警告", Note: "n",
				Violation: &ViolationBasis{Finding: &NewFinding{Category: policy.Harassment, Severity: SeverityLow}},
			})).Measure
			c := f.openCase(t, Target{Kind: TargetPost, ContentID: w.post.ID})
			in := CreateMeasureInput{Action: "test",
				AdminID: idfixture.Admin(3), StoreID: w.storeID, Kind: kind, Statement: "引用認定", Note: "n", CaseID: &c.ID,
				Violation: &ViolationBasis{CitedFindingIDs: []uuid.UUID{earlier.Findings[0].ID}},
			}
			if kind == MeasureContentTakedown {
				in.Takedown = &ContentTakedown{Contents: f.withImages(targetsOf([]contentkind.ContentRef{{Kind: contentkind.Post, ID: w.post.ID}}))}
			}
			mustV[CreateMeasureResult](t)(f.module.CreateMeasure(ctx, in))
			d := mustV[CaseDetail](t)(f.conclude(f.reload(t, c), DecisionViolation))
			if len(d.Findings) != 0 || len(d.Measures) != 1 || d.Measures[0].Relation != RelationCreated {
				t.Fatalf("引用既有認定：%+v %+v", d.Findings, d.Measures)
			}
			events := closed.all()
			if len(events) != 1 || events[0].Outcome != OutcomeViolation || !slices.Equal(events[0].Categories, []policy.Category{policy.Harassment}) {
				t.Fatalf("event=%+v", events)
			}
		})
	}
}

func TestACaseBoundStoreMeasureNeedsAViolationBasis(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	c := f.openCase(t, Target{Kind: TargetPost, ContentID: w.post.ID})
	_, err := f.module.CreateMeasure(context.Background(), CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(3), StoreID: w.storeID, Kind: MeasureSuspension, Statement: "風險停權", Note: "n", CaseID: &c.ID,
		Risk: &RiskBasis{Ground: seller.RiskFoodSafety},
	})
	if got := invalidFields(t, err); !slices.Equal(got, []string{"CaseID"}) {
		t.Fatalf("欄位 = %v", got)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.measures"); n != 0 {
		t.Fatalf("被拒絕的請求不留紀錄：%d", n)
	}
}

func TestBuyerMeasuresRefuseCategoriesThatDoNotApplyToBuyers(t *testing.T) {
	t.Parallel()
	f := setup(t)
	buyerID, _ := f.newBuyer(t)
	c := f.openCase(t, Target{Kind: TargetBuyer, BuyerID: buyerID})
	for name, caseID := range map[string]*ids.CaseID{"直接": nil, "帶案件": &c.ID} {
		_, err := f.module.CreateBuyerMeasure(context.Background(), CreateBuyerMeasureInput{
			Actor: buyerMeasureActor, BuyerID: buyerID, Kind: BuyerWarning, Category: policy.FoodSafety, Severity: string(SeverityValues()[0]), Statement: "x", CaseID: caseID,
		})
		if got := invalidFields(t, err); !slices.Equal(got, []string{"Category"}) {
			t.Errorf("%s：欄位 = %v", name, got)
		}
	}
}

func TestRevokingATakedownAfterItsContentIsGoneStillRevokesTheFinding(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	c := f.openCase(t, commentTarget(w.comment))
	mustV[CaseDetail](t)(f.decide(t, c, ActionBuyerTakedown, policy.Spam))
	f.exec(t, `WITH a AS (DELETE FROM social.comment_likes WHERE comment_id = $1),
b AS (DELETE FROM social.comment_stats WHERE comment_id = $1),
e AS (DELETE FROM social.content_takedowns WHERE comment_id = $1)
DELETE FROM social.comments WHERE id = $1`, w.comment.ID)
	d := mustV[CaseDetail](t)(f.reverse(c.ID))
	if len(d.Findings) != 1 || d.Findings[0].Enforced {
		t.Fatalf("認定要撤銷：%+v", d.Findings)
	}
}
