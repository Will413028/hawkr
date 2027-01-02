package seller

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var governanceNow = time.Date(2026, 10, 4, 2, 0, 0, 0, time.UTC)

func adminIDOf(id ids.AdminID) *ids.AdminID { return &id }

func riskMeasureFixture() moderation.Measure {
	ends := governanceNow.Add(72 * time.Hour)
	review := governanceNow.Add(7 * 24 * time.Hour)
	ground := model.RiskFraud
	id := ids.New[ids.MeasureID](uuid.NewV7)
	return moderation.Measure{
		ID: id, AccountID: idfixture.Account(3), StoreID: idfixture.Store(12), Kind: moderation.MeasureSuspension, Basis: moderation.BasisRisk, RiskGround: &ground, ReviewBy: &review,
		Status: moderation.MeasureStatusEnforced, Version: 3, CurrentRevision: 2, Creator: moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(7))}, CreatedAt: governanceNow, StartsAt: governanceNow, UpdatedAt: governanceNow,
		Statement: "給賣家", EndsAt: &ends, State: moderation.StateActive,
		Findings: []moderation.Violation{{ID: uuid.NewV7(), StoreID: idfixture.Store(12), AccountID: idfixture.Account(3), Category: policy.Fraud, Severity: moderation.SeverityHigh, Status: moderation.ViolationStatusEnforced, OriginMeasureID: id, CreatedAt: governanceNow}},
		Revisions: []moderation.MeasureRevision{
			{Revision: 1, Statement: "原本的理由", Author: moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(7))}, CreatedAt: governanceNow},
			{Revision: 2, Statement: "給賣家", EndsAt: &ends, Author: moderation.MeasureActor{AdminID: adminIDOf(idfixture.Admin(8))}, CreatedAt: governanceNow},
		},
		Requests: []moderation.MeasureRequest{{
			ID: ids.New[ids.MeasureRequestID](uuid.NewV7), Kind: moderation.RequestKindAppeal, State: moderation.RequestPending, Reason: "已改善", SubmittedAt: governanceNow, Revision: 1,
			Evidence: []moderation.Evidence{{AssetID: secretAssets[2], ObjectKey: "secure/governance/k3"}},
		}},
	}
}

func terminationFixture(ground model.TerminationGround, basis model.MeasureBasis) moderation.Measure {
	m := riskMeasureFixture()
	m.Kind, m.Basis, m.RiskGround, m.ReviewBy, m.EndsAt = moderation.MeasureTermination, basis, nil, nil, nil
	m.TerminationGround = &ground
	m.StartsAt = governanceNow.Add(720 * time.Hour)
	m.State = moderation.StateScheduled
	m.Requests = nil
	m.ReadAt = governanceNow
	if basis == moderation.BasisContract {
		m.Findings = nil
	}
	return m
}
