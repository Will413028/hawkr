//go:build integration

package refusal_test

import (
	"context"
	"strconv"
	"testing"
	"time"
	"uuid"

	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (w *world) measure(t *testing.T, a actor) (id ids.MeasureID, statement string) {
	t.Helper()
	review := time.Now().Add(7 * 24 * time.Hour)
	statement = "處置" + nonce()
	created, err := w.stack.Moderation.CreateMeasure(context.Background(), moderation.CreateMeasureInput{
		Action: "test", AdminID: idfixture.Admin(7), StoreID: a.store, Kind: moderation.MeasureSuspension, Statement: statement, Note: "備註",
		ReviewBy: &review, Risk: &moderation.RiskBasis{Ground: seller.RiskFraud},
	})
	created = must(t, created, err)
	return created.Measure.ID, statement
}

func (w *world) inquiry(t *testing.T, a actor) (id ids.CaseInquiryID, message string) {
	t.Helper()
	ctx := context.Background()
	w.exec(t, "UPDATE seller.stores SET first_exposed_at = COALESCE(first_exposed_at, now()) WHERE store_id = $1", a.store)
	reporter := w.customer(t)
	requestID := parsed(t, newUUID())
	report, err := w.stack.Moderation.SubmitReport(ctx, moderation.SubmitInput{
		RequestID: &requestID, ReporterBuyerID: reporter.buyer, Target: moderation.Target{Kind: moderation.TargetStore, StoreID: a.store},
		Category: policy.FoodSafety, Description: "食品標示不實",
	})
	report = must(t, report, err)
	message = "詢問" + nonce()
	created, err := w.stack.Moderation.CreateCaseInquiry(ctx, moderation.CreateCaseInquiryInput{
		CaseID: report.Case.ID, AdminID: idfixture.Admin(7), Action: "test", Kind: moderation.InquiryKindRecords, Message: message,
	})
	created = must(t, created, err)
	return created.Inquiry.ID, message
}

func (w *world) moderationOf(a actor) func(*testing.T) string {
	return w.snapshot(
		from("moderation.measures WHERE store_id = $1", a.store),
		from("moderation.measure_requests WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = $1)", a.store),
		from("moderation.case_inquiries WHERE store_id = $1", a.store),
	)
}

func (w *world) evidence(t *testing.T, a actor) []string {
	t.Helper()
	name := "evidence-" + nonce()
	return []string{w.uploads.Secure(t, media.Uploader{AccountID: a.account}, name, sellerfixture.EvidencePDF(name)).Token}
}

type governed func(w *world, t *testing.T, a actor) (uuid.UUID, string)

func governedCase(make governed, call func(w *world, t *testing.T, who actor, id string) (proto.Message, error)) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.merchant(t), w.merchant(t)
		id, secret := make(w, t, a)
		return probe{
			target: id.String(), absent: newUUID(),
			as: func(t *testing.T, sent string) (proto.Message, error) { return call(w, t, b, sent) },
			owner: func(t *testing.T) {
				_, err := call(w, t, a, id.String())
				ownerOK(t, err)
			},
			snapshot: w.moderationOf(a),
			secrets:  []string{secret},
		}
	}
}

func (w *world) measureEtag(t *testing.T, id string) string {
	t.Helper()
	version := w.text(t, "SELECT COALESCE((SELECT version::text FROM moderation.measures WHERE id::text = $1), '1')", id)
	parsedVersion, err := strconv.ParseInt(version, 10, 64)
	return rpc.Etag(must(t, parsedVersion, err))
}

func sellerModerationCases() map[string]caseSetup {
	ctx := context.Background()
	measure := governed(func(w *world, t *testing.T, a actor) (uuid.UUID, string) {
		id, statement := w.measure(t, a)
		return id.UUID(), statement
	})
	inquiry := governed(func(w *world, t *testing.T, a actor) (uuid.UUID, string) {
		id, message := w.inquiry(t, a)
		return id.UUID(), message
	})
	return map[string]caseSetup{
		key(sellerApp, "GetMyMeasure", "measure_id"): governedCase(measure, func(w *world, _ *testing.T, who actor, id string) (proto.Message, error) {
			return reply(w.sellerApp().GetMyMeasure(ctx, as(who, &pb.GetMyMeasureRequest{MeasureId: id})))
		}),
		key(sellerApp, "SubmitAppeal", "measure_id"): governedCase(measure, func(w *world, t *testing.T, who actor, id string) (proto.Message, error) {
			return reply(w.sellerApp().SubmitAppeal(ctx, as(who, &pb.SubmitAppealRequest{MeasureId: id, Etag: w.measureEtag(t, id), Reason: "申訴理由"})))
		}),
		key(sellerApp, "SubmitAppeal", "evidence_staged_tokens"): evidenceCase(measure, func(w *world, t *testing.T, who actor, id string, tokens []string) (proto.Message, error) {
			return reply(w.sellerApp().SubmitAppeal(ctx, as(who, &pb.SubmitAppealRequest{MeasureId: id, Etag: w.measureEtag(t, id), Reason: "申訴理由", EvidenceStagedTokens: tokens})))
		}),
		key(sellerApp, "RequestRemediation", "measure_id"): governedCase(measure, func(w *world, t *testing.T, who actor, id string) (proto.Message, error) {
			return reply(w.sellerApp().RequestRemediation(ctx, as(who, &pb.RequestRemediationRequest{MeasureId: id, Etag: w.measureEtag(t, id), Reason: "改善說明"})))
		}),
		key(sellerApp, "RequestRemediation", "evidence_staged_tokens"): evidenceCase(measure, func(w *world, t *testing.T, who actor, id string, tokens []string) (proto.Message, error) {
			return reply(w.sellerApp().RequestRemediation(ctx, as(who, &pb.RequestRemediationRequest{MeasureId: id, Etag: w.measureEtag(t, id), Reason: "改善說明", EvidenceStagedTokens: tokens})))
		}),
		key(sellerApp, "GetMyInquiry", "inquiry_id"): governedCase(inquiry, func(w *world, _ *testing.T, who actor, id string) (proto.Message, error) {
			return reply(w.sellerApp().GetMyInquiry(ctx, as(who, &pb.GetMyInquiryRequest{InquiryId: id})))
		}),
		key(sellerApp, "ReplyToInquiry", "inquiry_id"): governedCase(inquiry, func(w *world, _ *testing.T, who actor, id string) (proto.Message, error) {
			return reply(w.sellerApp().ReplyToInquiry(ctx, as(who, &pb.ReplyToInquiryRequest{InquiryId: id, Body: "回覆內容"})))
		}),
		key(sellerApp, "ReplyToInquiry", "evidence_staged_tokens"): evidenceCase(inquiry, func(w *world, _ *testing.T, who actor, id string, tokens []string) (proto.Message, error) {
			return reply(w.sellerApp().ReplyToInquiry(ctx, as(who, &pb.ReplyToInquiryRequest{InquiryId: id, Body: "回覆內容", EvidenceStagedTokens: tokens})))
		}),
	}
}

func evidenceCase(make governed, call func(w *world, t *testing.T, who actor, id string, tokens []string) (proto.Message, error)) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.merchant(t), w.merchant(t)
		theirs, secret := make(w, t, a)
		mine, _ := make(w, t, b)
		offered := w.evidence(t, a)[0]
		return probe{
			target: offered, absent: unknownToken(offered),
			as: func(t *testing.T, sent string) (proto.Message, error) {
				return call(w, t, b, mine.String(), []string{sent})
			},
			owner: func(t *testing.T) {
				_, err := call(w, t, a, theirs.String(), []string{offered})
				ownerOK(t, err)
			},
			snapshot: w.moderationOf(a),
			secrets:  []string{secret},
		}
	}
}
