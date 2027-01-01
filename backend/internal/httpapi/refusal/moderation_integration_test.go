//go:build integration

package refusal_test

import (
	"context"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1/moderationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const moderationApp = "moderation.v1.ModerationAppService"

func moderationCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(moderationApp, "AddReportSupplement", "evidence_staged_tokens"):       supplementEvidenceCase,
		key(moderationApp, "AddReportSupplement", "report_id"):                    supplementReportCase,
		key(moderationApp, "GetMyEnforcement", "enforcement_id"):                  getEnforcementCase,
		key(moderationApp, "GetMyReport", "report_id"):                            getReportCase,
		key(moderationApp, "SubmitEnforcementAppeal", "enforcement_id"):           appealEnforcementCase,
		key(moderationApp, "SubmitReport", "evidence_staged_tokens"):              reportEvidenceCase,
		key(moderationApp, "SubmitReport", "order_no"):                            reportOrderCase,
		key(moderationApp, "SubmitReport", "target.id#SUBJECT_KIND_CHAT_MESSAGE"): reportMessageCase,
	}
}

func (w *world) moderation() moderationv1connect.ModerationAppServiceClient {
	return moderationv1connect.NewModerationAppServiceClient(w.http, w.base)
}

func category(kind contentkind.Kind) commonpb.PolicyCategory {
	return rpc.EnumToProto[commonpb.PolicyCategory](policy.ReporterSelectableFor(kind)[0])
}

func (w *world) reportStore(who actor, storeID uuid.UUID, description, orderNo string, evidence ...string) (*connect.Response[pb.SubmitReportResponse], error) {
	return w.moderation().SubmitReport(context.Background(), as(who, &pb.SubmitReportRequest{
		Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_STORE, Id: storeID.String()},
		Category: category(contentkind.Store), Description: description, OrderNo: orderNo, EvidenceStagedTokens: evidence, RequestId: newUUID(),
	}))
}

func (w *world) reportsOf(buyerIDs ...ids.BuyerID) func(t *testing.T) string {
	var selections []selection
	for _, buyerID := range buyerIDs {
		mine := "(SELECT id FROM moderation.reports WHERE reporter_buyer_id = $1)"
		selections = append(selections,
			from("moderation.reports WHERE reporter_buyer_id = $1", buyerID),
			from("moderation.report_submissions WHERE report_id IN "+mine, buyerID),
			from("moderation.submission_evidence WHERE report_id IN "+mine, buyerID),
		)
	}
	return w.snapshot(selections...)
}

type report struct{ id, description string }

func (w *world) report(t *testing.T, reporter actor, storeID uuid.UUID) report {
	t.Helper()
	description := "檢舉說明" + nonce()
	res, err := w.reportStore(reporter, storeID, description, "")
	return report{id: ok(t, res, err).GetReportId(), description: description}
}

func (w *world) supplement(who actor, reportID string, evidence ...string) (*connect.Response[pb.AddReportSupplementResponse], error) {
	return w.moderation().AddReportSupplement(context.Background(), as(who, &pb.AddReportSupplementRequest{
		ReportId: reportID, Category: category(contentkind.Store), Description: "補充說明", EvidenceStagedTokens: evidence, RequestId: newUUID(),
	}))
}

func (w *world) reportCase(t *testing.T, call func(who actor, id string) (proto.Message, error), a, b actor, r report) probe {
	t.Helper()
	return probe{
		target: r.id, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(b, sent) },
		owner: func(t *testing.T) {
			_, err := call(a, r.id)
			succeeds(t, err)
		},
		snapshot: w.reportsOf(a.buyer),
		secrets:  []string{r.description},
	}
}

func getReportCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	return w.reportCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.moderation().GetMyReport(context.Background(), as(who, &pb.GetMyReportRequest{ReportId: id})))
	}, a, b, w.report(t, a, seller.store))
}

func supplementReportCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	return w.reportCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.supplement(who, id))
	}, a, b, w.report(t, a, seller.store))
}

func supplementEvidenceCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	mine, theirs := w.report(t, a, seller.store), w.report(t, b, seller.store)
	return tokenProbe(w.secureToken(t, a), w.reportsOf(a.buyer, b.buyer),
		func(sent string) (proto.Message, error) { return reply(w.supplement(a, mine.id, sent)) },
		func(sent string) (proto.Message, error) { return reply(w.supplement(b, theirs.id, sent)) })
}

func reportEvidenceCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	send := func(who actor, sent string) (proto.Message, error) {
		return reply(w.reportStore(who, seller.store, "檢舉內容", "", sent))
	}
	return tokenProbe(w.secureToken(t, a), w.reportsOf(a.buyer, b.buyer),
		func(sent string) (proto.Message, error) { return send(a, sent) },
		func(sent string) (proto.Message, error) { return send(b, sent) })
}

func reportOrderCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	o := w.order(t, a, seller, "SHIPPED")
	send := func(who actor, orderNo string) (proto.Message, error) {
		return reply(w.reportStore(who, seller.store, "訂單有問題", orderNo))
	}
	return probe{
		target: o.orderNo, absent: missingOrderNo(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return send(b, sent) },
		owner: func(t *testing.T) {
			_, err := send(a, o.orderNo)
			succeeds(t, err)
		},
		snapshot: w.reportsOf(a.buyer, b.buyer),
		secrets:  []string{o.receiver},
	}
}

func reportMessageCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	c := w.talk(t, a, seller)
	message := w.text(t, "SELECT id::text FROM im.messages WHERE conversation_id = $1 AND content = $2", c.conversation, c.answer)
	send := func(who actor, id string) (proto.Message, error) {
		return reply(w.moderation().SubmitReport(context.Background(), as(who, &pb.SubmitReportRequest{
			Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_CHAT_MESSAGE, Id: id},
			Category: category(contentkind.ChatMessage), Description: "不當訊息", RequestId: newUUID(),
		})))
	}
	return probe{
		target: message, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return send(b, sent) },
		owner: func(t *testing.T) {
			_, err := send(a, message)
			succeeds(t, err)
		},
		snapshot: w.reportsOf(a.buyer, b.buyer),
		secrets:  []string{c.answer},
	}
}

type warning struct{ id, statement string }

func (w *world) warn(t *testing.T, buyer actor) warning {
	t.Helper()
	statement := "警告事由" + nonce()
	res, err := w.stack.Moderation.CreateBuyerMeasure(context.Background(), moderation.CreateBuyerMeasureInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/BuyerMeasure"}, BuyerID: buyer.buyer, Kind: moderation.BuyerWarning,
		Category: policy.Harassment, Severity: string(moderation.SeverityValues()[0]), Statement: statement, Period: moderation.BuyerMeasurePeriod{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return warning{id: res.Measure.ID.String(), statement: statement}
}

func (w *world) enforcementCase(t *testing.T, call func(who actor, id string) (proto.Message, error)) probe {
	t.Helper()
	a, b := w.customer(t), w.customer(t)
	m := w.warn(t, a)
	return probe{
		target: m.id, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(b, sent) },
		owner: func(t *testing.T) {
			_, err := call(a, m.id)
			succeeds(t, err)
		},
		snapshot: w.snapshot(
			from("moderation.measures WHERE buyer_id = $1", a.buyer),
			from("moderation.cases WHERE subject_buyer_id = $1", a.buyer),
		),
		secrets: []string{m.statement},
	}
}

func getEnforcementCase(t *testing.T, w *world) probe {
	return w.enforcementCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.moderation().GetMyEnforcement(context.Background(), as(who, &pb.GetMyEnforcementRequest{EnforcementId: id})))
	})
}

func appealEnforcementCase(t *testing.T, w *world) probe {
	return w.enforcementCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.moderation().SubmitEnforcementAppeal(context.Background(), as(who, &pb.SubmitEnforcementAppealRequest{EnforcementId: id, Reason: "我不同意", RequestId: newUUID()})))
	})
}
