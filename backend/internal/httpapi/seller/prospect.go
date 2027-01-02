package seller

import (
	"context"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1/sellerv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type ProspectModule interface {
	Prospects(context.Context, model.ProspectListInput) (model.ProspectPage, error)
	CreateProspect(context.Context, model.CreateProspectInput) (model.Prospect, error)
	PreviewProspect(context.Context, model.ProspectPreviewInput) ([]model.ProspectMatch, error)
	Prospect(ctx context.Context, id ids.ProspectID) (model.Prospect, error)
	UpdateProspect(context.Context, model.UpdateProspectInput) (model.Prospect, error)
	ArchiveProspect(context.Context, model.ArchiveProspectInput) (model.Prospect, error)
	RestoreProspect(context.Context, model.RestoreProspectInput) (model.Prospect, error)
	MergeProspects(context.Context, model.MergeProspectsInput) (model.Prospect, error)
	ConvertProspect(context.Context, model.ConvertProspectInput) (model.Prospect, error)
	DuplicateProspects(ctx context.Context, pageSize int32, after *model.DuplicateCursor) (model.DuplicatePage, error)
	ProspectTaxIDMatches(ctx context.Context, pageSize int32, after *model.TaxIDMatchCursor) (model.TaxIDMatchPage, error)
	MarkProspectsDistinct(context.Context, model.MarkProspectsDistinctInput) error
}

type Prospects struct {
	m      ProspectModule
	images rpc.Images
}

var _ sellerv1connect.SellerProspectAdminServiceHandler = (*Prospects)(nil)

func NewProspects(m ProspectModule, images rpc.Images) *Prospects {
	return &Prospects{m: m, images: images}
}

var (
	prospectFieldPaths = rpc.FieldPaths{
		"DisplayName": "prospect.display_name", "VendorType": "prospect.vendor_type", "OutreachStatus": "prospect.outreach_status",
		"TaxID": "prospect.tax_id", "Contacts": "prospect.contacts", "Contacts[].Kind": "prospect.contacts[].kind",
		"Contacts[].Value": "prospect.contacts[].value", "Category": "prospect.category", "Region": "prospect.region",
		"ProductSummary": "prospect.product_summary", "Positioning": "prospect.positioning", "ResearchSummary": "prospect.research_summary",
		"PriorityLetter": "prospect.priority_letter", "PriorityStars": "prospect.priority_stars", "CategoryIDs": "prospect.category_ids",
		"Logo": "prospect.logo_upload", "Logo.StagedToken": "prospect.logo_upload.staged_token", "Logo.SourceURL": "prospect.logo_upload.source_url",
		"Cover": "prospect.cover_upload", "Cover.StagedToken": "prospect.cover_upload.staged_token", "Cover.SourceURL": "prospect.cover_upload.source_url",
		"ExpectedVersion": "prospect.etag",
	}
	previewProspectPaths = rpc.FieldPaths{
		"DisplayName": "display_name", "TaxID": "tax_id", "Contacts": "contacts", "Contacts[].Kind": "contacts[].kind", "Contacts[].Value": "contacts[].value",
	}
	listProspectsPaths = rpc.FieldPaths{
		"Status": "status", "OutreachStatus": "outreach_status", "VendorType": "vendor_type",
	}
	archiveProspectPaths = rpc.FieldPaths{"ExpectedVersion": "etag"}
	mergeProspectsPaths  = rpc.FieldPaths{"LoserID": "loser_id", "WinnerVersion": "winner_etag", "LoserVersion": "loser_etag"}
	convertProspectPaths = rpc.FieldPaths{"ExpectedVersion": "etag"}
	markDistinctPaths    = rpc.FieldPaths{"SecondID": "second_prospect_id"}
)

func (h *Prospects) toProspect(p model.Prospect) (*adminpb.Prospect, error) {
	out := &adminpb.Prospect{
		Id: p.ID.String(), DisplayName: p.DisplayName, VendorType: rpc.EnumToProto[adminpb.VendorType](p.VendorType),
		Status: rpc.EnumToProto[adminpb.ProspectStatus](p.Status), OutreachStatus: rpc.EnumToProto[adminpb.OutreachStatus](p.OutreachStatus),
		TaxId: deref(p.TaxID), Category: deref(p.Category), Region: deref(p.Region), ProductSummary: deref(p.ProductSummary),
		Positioning: deref(p.Positioning), ResearchSummary: deref(p.ResearchSummary), PriorityLetter: deref(p.PriorityLetter),
		PriorityStars: p.PriorityStars, LogoSourceUrl: deref(p.LogoSourceURL), CoverSourceUrl: deref(p.CoverSourceURL),
		CreatedByAdminId: formatAdminID(p.CreatedByAdminID), UpdatedByAdminId: formatAdminID(p.UpdatedByAdminID),
		CreateTime: timestamppb.New(p.CreatedAt), UpdateTime: timestamppb.New(p.UpdatedAt), Etag: rpc.Etag(p.Version),
		CategoryIds: p.CategoryIDs,
	}
	if p.ConvertedStore != nil {
		out.ConvertedStoreId = p.ConvertedStore.String()
	}
	if p.ConvertedAt != nil {
		out.ConvertTime = timestamppb.New(*p.ConvertedAt)
	}
	if p.MergedInto != nil {
		out.MergedIntoId = p.MergedInto.String()
	}
	for _, c := range p.Contacts {
		out.Contacts = append(out.Contacts, &adminpb.ProspectContact{Kind: rpc.EnumToProto[adminpb.ContactKind](c.Kind), Value: c.Value, Primary: c.Primary})
	}
	for _, image := range []struct {
		key *string
		dst **commonpb.Image
	}{{p.LogoKey, &out.LogoImage}, {p.CoverKey, &out.CoverImage}} {
		if image.key == nil {
			continue
		}
		if err := rpc.ObjectKey(*image.key); err != nil {
			return nil, err
		}
		*image.dst = h.images.Image(*image.key)
	}
	return out, nil
}

func toContacts(in []*adminpb.ProspectContact) []model.ContactPoint {
	out := make([]model.ContactPoint, len(in))
	for i, c := range in {
		out[i] = model.ContactPoint{Kind: rpc.EnumFromProto[model.ContactKind](c.GetKind()), Value: c.GetValue(), Primary: c.GetPrimary()}
	}
	return out
}

func confirmedDistinct(raw []string, path string) ([]ids.ProspectID, error) {
	var out []ids.ProspectID
	for i, s := range raw {
		element := fmt.Sprintf("%s[%d]", path, i)
		id, err := rpc.ParseEntityUUID[ids.ProspectID](element, s)
		if err != nil {
			return nil, rpc.WithFieldPaths(apperr.DeveloperOnly(apperr.KindInvalidInput, element+" must be a valid ID").On(element), rpc.FieldPaths{path + "[]": path + "[]"})
		}
		out = append(out, id)
	}
	return out, nil
}

func optionalText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (h *Prospects) ListProspects(ctx context.Context, req *connect.Request[adminpb.ListProspectsRequest]) (*connect.Response[adminpb.ListProspectsResponse], error) {
	msg := req.Msg
	in := model.ProspectListInput{Category: msg.GetCategory(), Region: msg.GetRegion(), Keyword: msg.GetKeyword(), PageSize: msg.GetPageSize()}
	if v := rpc.EnumFromProto[model.ProspectStatus](msg.GetStatus()); v != "" {
		in.Status = &v
	}
	if v := rpc.EnumFromProto[model.OutreachStatus](msg.GetOutreachStatus()); v != "" {
		in.OutreachStatus = &v
	}
	if v := rpc.EnumFromProto[model.VendorType](msg.GetVendorType()); v != "" {
		in.VendorType = &v
	}
	scope := rpc.FilterScope(sellerv1connect.SellerProspectAdminServiceListProspectsProcedure, msg.GetStatus().String(),
		msg.GetOutreachStatus().String(), msg.GetVendorType().String(), msg.GetCategory(), msg.GetRegion(), msg.GetKeyword())
	after, err := rpc.PageCursor[model.ProspectCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	if after != nil && (after.ProspectID.IsZero() || after.UpdatedAt.IsZero()) {
		return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "page_token is not valid")
	}
	in.After = after
	page, err := h.m.Prospects(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listProspectsPaths)
	}
	out := &adminpb.ListProspectsResponse{Prospects: make([]*adminpb.Prospect, len(page.Items))}
	for i, p := range page.Items {
		if out.Prospects[i], err = h.toProspect(p); err != nil {
			return nil, err
		}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Prospects) CreateProspect(ctx context.Context, req *connect.Request[adminpb.CreateProspectRequest]) (*connect.Response[adminpb.CreateProspectResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetProspect()
	if msg == nil {
		return nil, rpc.DeveloperFieldError("prospect", "prospect is required")
	}
	for _, upload := range []struct {
		path string
		set  bool
	}{{"prospect.logo_upload", msg.GetLogoUpload() != nil}, {"prospect.cover_upload", msg.GetCoverUpload() != nil}} {
		if upload.set {
			return nil, rpc.DeveloperFieldError(upload.path, "images cannot be replaced on create; use UpdateProspect afterwards")
		}
	}
	confirmed, err := confirmedDistinct(req.Msg.GetConfirmedDistinctProspectIds(), "confirmed_distinct_prospect_ids")
	if err != nil {
		return nil, err
	}
	created, err := h.m.CreateProspect(ctx, model.CreateProspectInput{
		AdminID: adminID,
		Fields: model.ProspectFields{
			DisplayName: msg.GetDisplayName(), VendorType: rpc.EnumFromProto[model.VendorType](msg.GetVendorType()),
			OutreachStatus: rpc.EnumFromProto[model.OutreachStatus](msg.GetOutreachStatus()), TaxID: optionalText(msg.GetTaxId()),
			Category: optionalText(msg.GetCategory()), Region: optionalText(msg.GetRegion()), ProductSummary: optionalText(msg.GetProductSummary()),
			Positioning: optionalText(msg.GetPositioning()), ResearchSummary: optionalText(msg.GetResearchSummary()),
			PriorityLetter: optionalText(msg.GetPriorityLetter()), PriorityStars: msg.GetPriorityStars(),
		},
		Contacts: toContacts(msg.GetContacts()), CategoryIDs: msg.GetCategoryIds(), ConfirmedDistinct: confirmed,
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, prospectFieldPaths)
	}
	p, err := h.toProspect(created)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.CreateProspectResponse{Prospect: p}), nil
}

func (h *Prospects) PreviewProspect(ctx context.Context, req *connect.Request[adminpb.PreviewProspectRequest]) (*connect.Response[adminpb.PreviewProspectResponse], error) {
	msg := req.Msg
	matches, err := h.m.PreviewProspect(ctx, model.ProspectPreviewInput{DisplayName: msg.GetDisplayName(), TaxID: msg.GetTaxId(), Contacts: toContacts(msg.GetContacts())})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, previewProspectPaths)
	}
	out := &adminpb.PreviewProspectResponse{Matches: make([]*adminpb.ProspectMatch, len(matches))}
	for i, m := range matches {
		p, err := h.toProspect(m.Prospect)
		if err != nil {
			return nil, err
		}
		out.Matches[i] = &adminpb.ProspectMatch{Prospect: p, Tier: rpc.EnumToProto[adminpb.ProspectMatchTier](m.Tier), MatchedOn: matchReasons(m.MatchedOn)}
	}
	return connect.NewResponse(out), nil
}

func (h *Prospects) GetProspect(ctx context.Context, req *connect.Request[adminpb.GetProspectRequest]) (*connect.Response[adminpb.GetProspectResponse], error) {
	id, err := rpc.ParseEntityUUID[ids.ProspectID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	found, err := h.m.Prospect(ctx, id)
	if err != nil {
		return nil, err
	}
	p, err := h.toProspect(found)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetProspectResponse{Prospect: p}), nil
}

func (h *Prospects) UpdateProspect(ctx context.Context, req *connect.Request[adminpb.UpdateProspectRequest]) (*connect.Response[adminpb.UpdateProspectResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetProspect()
	if msg == nil {
		return nil, rpc.DeveloperFieldError("prospect", "prospect is required")
	}
	id, err := rpc.ParseEntityUUID[ids.ProspectID]("prospect.id", msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "prospect.etag")
	if err != nil {
		return nil, err
	}
	confirmed, err := confirmedDistinct(req.Msg.GetConfirmedDistinctProspectIds(), "confirmed_distinct_prospect_ids")
	if err != nil {
		return nil, err
	}
	paths, err := rpc.WritableFields(msg, req.Msg.GetUpdateMask())
	if err != nil {
		return nil, err
	}
	in := model.UpdateProspectInput{ProspectID: id, ExpectedVersion: version, AdminID: adminID, ConfirmedDistinct: confirmed}
	has := func(path string) bool { return slices.Contains(paths, path) }
	text := func(path string, dst **string, v string) {
		if has(path) {
			*dst = &v
		}
	}
	text("display_name", &in.DisplayName, msg.GetDisplayName())
	if has("vendor_type") {
		v := rpc.EnumFromProto[model.VendorType](msg.GetVendorType())
		in.VendorType = &v
	}
	if has("outreach_status") {
		v := rpc.EnumFromProto[model.OutreachStatus](msg.GetOutreachStatus())
		if v == "" {
			return nil, rpc.DeveloperFieldError("prospect.outreach_status", "update_mask names outreach_status, so it must be set")
		}
		in.OutreachStatus = &v
	}
	text("tax_id", &in.TaxID, msg.GetTaxId())
	text("category", &in.Category, msg.GetCategory())
	text("region", &in.Region, msg.GetRegion())
	text("product_summary", &in.ProductSummary, msg.GetProductSummary())
	text("positioning", &in.Positioning, msg.GetPositioning())
	text("research_summary", &in.ResearchSummary, msg.GetResearchSummary())
	text("priority_letter", &in.PriorityLetter, msg.GetPriorityLetter())
	if has("priority_stars") {
		v := msg.GetPriorityStars()
		in.PriorityStars = &v
	}
	if has("contacts") {
		contacts := toContacts(msg.GetContacts())
		in.Contacts = &contacts
	}
	if has("category_ids") {
		ids := slices.Clone(msg.GetCategoryIds())
		if ids == nil {
			ids = []string{}
		}
		in.CategoryIDs = &ids
	}
	for _, image := range []struct {
		path   string
		upload *adminpb.ProspectImageUpload
		dst    **model.ProspectImageUpload
	}{{"logo_upload", msg.GetLogoUpload(), &in.Logo}, {"cover_upload", msg.GetCoverUpload(), &in.Cover}} {
		if !has(image.path) {
			continue
		}
		if image.upload == nil {
			return nil, rpc.DeveloperFieldError("prospect."+image.path, "update_mask names "+image.path+", so it needs an uploaded staged_token")
		}
		*image.dst = &model.ProspectImageUpload{StagedToken: image.upload.GetStagedToken(), SourceURL: image.upload.GetSourceUrl()}
	}
	updated, err := h.m.UpdateProspect(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, prospectFieldPaths)
	}
	p, err := h.toProspect(updated)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.UpdateProspectResponse{Prospect: p}), nil
}

func (h *Prospects) ArchiveProspect(ctx context.Context, req *connect.Request[adminpb.ArchiveProspectRequest]) (*connect.Response[adminpb.ArchiveProspectResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ProspectID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	archived, err := h.m.ArchiveProspect(ctx, model.ArchiveProspectInput{ProspectID: id, AdminID: adminID, ExpectedVersion: version})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, archiveProspectPaths)
	}
	p, err := h.toProspect(archived)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.ArchiveProspectResponse{Prospect: p}), nil
}

func (h *Prospects) RestoreProspect(ctx context.Context, req *connect.Request[adminpb.RestoreProspectRequest]) (*connect.Response[adminpb.RestoreProspectResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ProspectID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	confirmed, err := confirmedDistinct(req.Msg.GetConfirmedDistinctProspectIds(), "confirmed_distinct_prospect_ids")
	if err != nil {
		return nil, err
	}
	restored, err := h.m.RestoreProspect(ctx, model.RestoreProspectInput{ProspectID: id, AdminID: adminID, ConfirmedDistinct: confirmed})
	if err != nil {
		return nil, err
	}
	p, err := h.toProspect(restored)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.RestoreProspectResponse{Prospect: p}), nil
}

func (h *Prospects) MergeProspects(ctx context.Context, req *connect.Request[adminpb.MergeProspectsRequest]) (*connect.Response[adminpb.MergeProspectsResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	winnerID, err := rpc.ParseEntityUUID[ids.ProspectID]("winner_id", msg.GetWinnerId())
	if err != nil {
		return nil, err
	}
	loserID, err := rpc.ParseEntityUUID[ids.ProspectID]("loser_id", msg.GetLoserId())
	if err != nil {
		return nil, err
	}
	winnerVersion, err := rpc.RequiredVersionField(msg.GetWinnerEtag(), "winner_etag")
	if err != nil {
		return nil, err
	}
	loserVersion, err := rpc.RequiredVersionField(msg.GetLoserEtag(), "loser_etag")
	if err != nil {
		return nil, err
	}
	merged, err := h.m.MergeProspects(ctx, model.MergeProspectsInput{
		WinnerID: winnerID, LoserID: loserID, AdminID: adminID, WinnerVersion: winnerVersion, LoserVersion: loserVersion,
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, mergeProspectsPaths)
	}
	p, err := h.toProspect(merged)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.MergeProspectsResponse{Prospect: p}), nil
}

func (h *Prospects) ConvertProspect(ctx context.Context, req *connect.Request[adminpb.ConvertProspectRequest]) (*connect.Response[adminpb.ConvertProspectResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ProspectID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	converted, err := h.m.ConvertProspect(ctx, model.ConvertProspectInput{ProspectID: id, StoreID: storeID, AdminID: adminID, ExpectedVersion: version})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, convertProspectPaths)
	}
	p, err := h.toProspect(converted)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.ConvertProspectResponse{Prospect: p}), nil
}

func (h *Prospects) ListProspectDuplicates(ctx context.Context, req *connect.Request[adminpb.ListProspectDuplicatesRequest]) (*connect.Response[adminpb.ListProspectDuplicatesResponse], error) {
	scope := rpc.FilterScope(sellerv1connect.SellerProspectAdminServiceListProspectDuplicatesProcedure)
	after, err := rpc.PageCursor[model.DuplicateCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	if after != nil && (after.LeftID.IsZero() || after.RightID.IsZero() || after.LeftCreatedAt.IsZero() || after.RightCreatedAt.IsZero()) {
		return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "page_token is not valid")
	}
	page, err := h.m.DuplicateProspects(ctx, req.Msg.GetPageSize(), after)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListProspectDuplicatesResponse{Duplicates: make([]*adminpb.ProspectDuplicate, len(page.Items))}
	for i, d := range page.Items {
		left, err := h.toProspect(d.Left)
		if err != nil {
			return nil, err
		}
		right, err := h.toProspect(d.Right)
		if err != nil {
			return nil, err
		}
		out.Duplicates[i] = &adminpb.ProspectDuplicate{Left: left, Right: right, MatchedOn: matchReasons(d.MatchedOn)}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Prospects) ListProspectTaxIDMatches(ctx context.Context, req *connect.Request[adminpb.ListProspectTaxIDMatchesRequest]) (*connect.Response[adminpb.ListProspectTaxIDMatchesResponse], error) {
	scope := rpc.FilterScope(sellerv1connect.SellerProspectAdminServiceListProspectTaxIDMatchesProcedure)
	after, err := rpc.PageCursor[model.TaxIDMatchCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	if after != nil && (after.ProspectID.IsZero() || after.StoreID.IsZero() || after.CreatedAt.IsZero()) {
		return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "page_token is not valid")
	}
	page, err := h.m.ProspectTaxIDMatches(ctx, req.Msg.GetPageSize(), after)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListProspectTaxIDMatchesResponse{Matches: make([]*adminpb.ProspectTaxIDMatch, len(page.Items))}
	for i, m := range page.Items {
		p, err := h.toProspect(m.Prospect)
		if err != nil {
			return nil, err
		}
		out.Matches[i] = &adminpb.ProspectTaxIDMatch{
			Prospect: p, StoreId: m.StoreID.String(), StoreName: deref(m.StoreName), CompanyName: deref(m.CompanyName),
			KycStatus: rpc.EnumToProto[pb.KYCStatus](m.KYCStatus),
		}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Prospects) MarkProspectsDistinct(ctx context.Context, req *connect.Request[adminpb.MarkProspectsDistinctRequest]) (*connect.Response[adminpb.MarkProspectsDistinctResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	first, err := rpc.ParseEntityUUID[ids.ProspectID]("first_prospect_id", req.Msg.GetFirstProspectId())
	if err != nil {
		return nil, err
	}
	second, err := rpc.ParseEntityUUID[ids.ProspectID]("second_prospect_id", req.Msg.GetSecondProspectId())
	if err != nil {
		return nil, err
	}
	if err := h.m.MarkProspectsDistinct(ctx, model.MarkProspectsDistinctInput{FirstID: first, SecondID: second, AdminID: adminID}); err != nil {
		return nil, rpc.WithFieldPaths(err, markDistinctPaths)
	}
	return connect.NewResponse(&adminpb.MarkProspectsDistinctResponse{}), nil
}

func matchReasons(in []model.MatchReason) []adminpb.ProspectMatchReason {
	out := make([]adminpb.ProspectMatchReason, len(in))
	for i, r := range in {
		out[i] = rpc.EnumToProto[adminpb.ProspectMatchReason](r)
	}
	return out
}

func formatAdminID(id *ids.AdminID) string {
	if id == nil {
		return ""
	}
	return (*id).String()
}
