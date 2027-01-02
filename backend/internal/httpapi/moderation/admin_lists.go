package moderation

import (
	"context"
	"math"
	"slices"
	"strings"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	httpidentity "github.com/Will413028/hawkr/backend/internal/httpapi/identity"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

const summaryMaxRunes = 100

var reportListPaths = rpc.FieldPaths{"State": "case_state", "TargetKinds": "target_kinds", "Categories": "categories", "Marks": "marks"}

var enforcedPaths = rpc.FieldPaths{"Kinds": "kinds"}

type snapshotRef struct {
	owner string
	id    uuid.UUID
}

type summary struct {
	text    string
	cleared bool
}

func (h *Admin) summaries(ctx context.Context, refs []snapshotRef) (map[uuid.UUID]summary, error) {
	byOwner := map[string][]uuid.UUID{}
	for _, r := range refs {
		if r.id != uuid.Nil() && !slices.Contains(byOwner[r.owner], r.id) {
			byOwner[r.owner] = append(byOwner[r.owner], r.id)
		}
	}
	found := map[uuid.UUID]string{}
	for owner, idList := range byOwner {
		if err := h.ownerSummaries(ctx, owner, idList, found); err != nil {
			return nil, err
		}
	}
	out := map[uuid.UUID]summary{}
	for _, idList := range byOwner {
		for _, id := range idList {
			text, ok := found[id]
			out[id] = summary{text: excerpt(text), cleared: !ok}
		}
	}
	return out, nil
}

func (h *Admin) ownerSummaries(ctx context.Context, owner string, idList []uuid.UUID, out map[uuid.UUID]string) error {
	switch owner {
	case "SOCIAL":
		rows, err := h.owners.Social.EvidenceSnapshotsByIDs(ctx, idList)
		if err != nil {
			return err
		}
		for _, x := range rows {
			out[x.ID] = x.Content.Body
		}
	case "BUYER":
		rows, err := h.owners.Buyer.EvidenceSnapshotsByIDs(ctx, idList)
		if err != nil {
			return err
		}
		for _, x := range rows {
			out[x.ID] = x.Content.DisplayName
		}
	case "REVIEW":
		rows, err := h.owners.Review.EvidenceSnapshotsByIDs(ctx, idList)
		if err != nil {
			return err
		}
		for _, x := range rows {
			out[x.ID] = x.Content.Body
		}
	case "IM":
		rows, err := h.owners.IM.EvidenceSnapshotsByIDs(ctx, idList)
		if err != nil {
			return err
		}
		for _, x := range rows {
			out[x.ID] = x.Content.Body
		}
	case "CATALOG":
		rows, err := h.owners.Catalog.EvidenceSnapshotsByIDs(ctx, idList)
		if err != nil {
			return err
		}
		for _, x := range rows {
			out[x.ID] = x.Content.Title
		}
	case "SELLER":
		rows, err := h.owners.Seller.EvidenceSnapshotsByIDs(ctx, idList)
		if err != nil {
			return err
		}
		for _, x := range rows {
			out[x.ID] = x.Content.StoreName
		}
	}
	return nil
}

func excerpt(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= summaryMaxRunes {
		return string(runes)
	}
	return string(runes[:summaryMaxRunes]) + "…"
}

func (h *Admin) presentCases(ctx context.Context, cases []moderation.Case) ([]*adminpb.Case, error) {
	refs := make([]snapshotRef, len(cases))
	for i, c := range cases {
		refs[i] = snapshotRef{owner: c.EvidenceOwnerKind, id: c.EvidenceSnapshotID}
	}
	summaries, err := h.summaries(ctx, refs)
	if err != nil {
		return nil, err
	}
	out := make([]*adminpb.Case, len(cases))
	for i, c := range cases {
		out[i] = casePB(c)
		s := summaries[c.EvidenceSnapshotID]
		out[i].TargetSummary, out[i].TargetSnapshotCleared = s.text, s.cleared
	}
	return out, nil
}

func categoriesPB(categories []policy.Category) []commonpb.PolicyCategory {
	out := make([]commonpb.PolicyCategory, len(categories))
	for i, c := range categories {
		out[i] = rpc.EnumToProto[commonpb.PolicyCategory](c)
	}
	return out
}

func sortedScope[T ~string](values []T) string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	slices.Sort(out)
	return strings.Join(slices.Compact(out), ",")
}

func (h *Admin) ListReports(ctx context.Context, req *connect.Request[adminpb.ListReportsRequest]) (*connect.Response[adminpb.ListReportsResponse], error) {
	msg := req.Msg
	filter := moderation.ReportEntryFilter{State: rpc.EnumFromProto[moderation.CaseState](msg.GetCaseState())}
	for _, k := range msg.GetTargetKinds() {
		filter.TargetKinds = append(filter.TargetKinds, rpc.EnumFromProto[moderation.TargetKind](k))
	}
	for _, c := range msg.GetCategories() {
		filter.Categories = append(filter.Categories, rpc.EnumFromProto[policy.Category](c))
	}
	for _, m := range msg.GetMarks() {
		filter.Marks = append(filter.Marks, rpc.EnumFromProto[moderation.ReportMark](m))
	}
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListReportsProcedure,
		string(filter.State), sortedScope(filter.TargetKinds), sortedScope(filter.Categories), sortedScope(filter.Marks))
	after, err := rpc.ValidCursor[moderation.ReportCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.cases.ReportEntries(ctx, filter, after, msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, reportListPaths)
	}
	refs := make([]snapshotRef, len(page.Items))
	for i, r := range page.Items {
		refs[i] = snapshotRef{owner: r.EvidenceOwnerKind, id: r.EvidenceSnapshotID}
	}
	summaries, err := h.summaries(ctx, refs)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListReportsResponse{Reports: make([]*adminpb.ReportListEntry, len(page.Items))}
	for i, r := range page.Items {
		entry := &adminpb.ReportListEntry{
			Id: r.ID.String(), CaseId: r.CaseID.String(), Target: targetPB(r.Target), TargetSummary: summaries[r.EvidenceSnapshotID].text, TargetSnapshotCleared: summaries[r.EvidenceSnapshotID].cleared,
			Categories: categoriesPB(r.Categories), CreateTime: timestamppb.New(r.CreatedAt),
		}
		if r.Mark != "" {
			mark := rpc.EnumToProto[adminpb.ReportMark](r.Mark)
			entry.Mark = &mark
		}
		if r.Outcome != "" {
			outcome := rpc.EnumToProto[pb.ReportOutcome](r.Outcome)
			entry.Outcome = &outcome
		}
		out.Reports[i] = entry
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) ListEnforcedBuyers(ctx context.Context, req *connect.Request[adminpb.ListEnforcedBuyersRequest]) (*connect.Response[adminpb.ListEnforcedBuyersResponse], error) {
	msg := req.Msg
	var filter moderation.EnforcedBuyerFilter
	for _, k := range msg.GetKinds() {
		filter.Kinds = append(filter.Kinds, rpc.EnumFromProto[moderation.BuyerMeasureKind](k))
	}
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListEnforcedBuyersProcedure, sortedScope(filter.Kinds))
	after, err := rpc.ValidCursor[moderation.EnforcedBuyerCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.sanctions.EnforcedBuyers(ctx, filter, after, msg.GetPageSize())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, enforcedPaths)
	}
	accountIDs := make([]ids.AccountID, len(page.Items))
	for i, b := range page.Items {
		accountIDs[i] = b.AccountID
	}
	accounts, err := h.accounts.Accounts(ctx, accountIDs)
	if err != nil {
		return nil, err
	}
	byID := make(map[ids.AccountID]*adminpb.EnforcedBuyer, len(page.Items))
	out := &adminpb.ListEnforcedBuyersResponse{Buyers: make([]*adminpb.EnforcedBuyer, len(page.Items)), TotalSize: int32(min(page.Total, math.MaxInt32))} //nolint:gosec
	for i, b := range page.Items {
		entry := &adminpb.EnforcedBuyer{BuyerId: b.BuyerID.String(), Measures: make([]*adminpb.EnforcedMeasure, len(b.Measures))}
		for j, m := range b.Measures {
			entry.Measures[j] = &adminpb.EnforcedMeasure{MeasureId: m.ID.String(), Kind: rpc.EnumToProto[adminpb.MeasureKind](m.Kind), StartTime: timestamppb.New(m.StartsAt)}
			if m.EndsAt != nil {
				entry.Measures[j].EndTime = timestamppb.New(*m.EndsAt)
			}
		}
		out.Buyers[i], byID[b.AccountID] = entry, entry
	}
	for _, a := range accounts {
		if entry, ok := byID[a.ID]; ok {
			account := httpidentity.AccountPB(a)
			entry.AccountId, entry.Email, entry.Roles = account.GetId(), account.GetEmail(), account.GetRoles()
			entry.Suspended, entry.CreateTime = account.GetSuspended(), account.GetCreateTime()
		}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}
