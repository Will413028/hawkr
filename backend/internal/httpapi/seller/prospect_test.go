package seller

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1/sellerv1connect"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var (
	id1  = ids.MustParse[ids.ProspectID]("00000000-0000-7000-8000-000000000001")
	id2  = uuid.MustParse("00000000-0000-7000-8000-000000000002")
	id3  = ids.MustParse[ids.ProspectID]("00000000-0000-7000-8000-000000000003")
	id5  = uuid.MustParse("00000000-0000-7000-8000-000000000005")
	id8  = ids.MustParse[ids.ProspectID]("00000000-0000-7000-8000-000000000008")
	id9  = ids.MustParse[ids.ProspectID]("00000000-0000-7000-8000-000000000009")
	id10 = ids.MustParse[ids.ProspectID]("00000000-0000-7000-8000-000000000010")
)

type prospectModule struct {
	ProspectModule
	prospect model.Prospect
	err      error
	list     model.ProspectListInput
	create   model.CreateProspectInput
	preview  model.ProspectPreviewInput
	update   model.UpdateProspectInput
	archive  model.ArchiveProspectInput
	restore  model.RestoreProspectInput
	merge    model.MergeProspectsInput
	convert  model.ConvertProspectInput
	dupAfter *model.DuplicateCursor
	taxAfter *model.TaxIDMatchCursor
	dupPage  model.DuplicatePage
	taxPage  model.TaxIDMatchPage
	page     model.ProspectPage
	mark     model.MarkProspectsDistinctInput
	calls    int
}

func (m *prospectModule) Prospects(_ context.Context, in model.ProspectListInput) (model.ProspectPage, error) {
	m.list = in
	return m.page, m.err
}

func (m *prospectModule) CreateProspect(_ context.Context, in model.CreateProspectInput) (model.Prospect, error) {
	m.create, m.calls = in, m.calls+1
	return m.prospect, m.err
}

func (m *prospectModule) PreviewProspect(_ context.Context, in model.ProspectPreviewInput) ([]model.ProspectMatch, error) {
	m.preview = in
	return []model.ProspectMatch{{Prospect: m.prospect, Tier: model.MatchContact, MatchedOn: []model.MatchReason{model.ReasonEmail}}}, m.err
}

func (m *prospectModule) Prospect(context.Context, ids.ProspectID) (model.Prospect, error) {
	return m.prospect, m.err
}

func (m *prospectModule) UpdateProspect(_ context.Context, in model.UpdateProspectInput) (model.Prospect, error) {
	m.update, m.calls = in, m.calls+1
	return m.prospect, m.err
}

func (m *prospectModule) ArchiveProspect(_ context.Context, in model.ArchiveProspectInput) (model.Prospect, error) {
	m.archive, m.calls = in, m.calls+1
	return m.prospect, m.err
}

func (m *prospectModule) RestoreProspect(_ context.Context, in model.RestoreProspectInput) (model.Prospect, error) {
	m.restore, m.calls = in, m.calls+1
	return m.prospect, m.err
}

func (m *prospectModule) MergeProspects(_ context.Context, in model.MergeProspectsInput) (model.Prospect, error) {
	m.merge, m.calls = in, m.calls+1
	return m.prospect, m.err
}

func (m *prospectModule) ConvertProspect(_ context.Context, in model.ConvertProspectInput) (model.Prospect, error) {
	m.convert, m.calls = in, m.calls+1
	return m.prospect, m.err
}

func (m *prospectModule) MarkProspectsDistinct(_ context.Context, in model.MarkProspectsDistinctInput) error {
	m.mark, m.calls = in, m.calls+1
	return m.err
}

func (m *prospectModule) DuplicateProspects(_ context.Context, _ int32, after *model.DuplicateCursor) (model.DuplicatePage, error) {
	m.dupAfter = after
	return m.dupPage, m.err
}

func (m *prospectModule) ProspectTaxIDMatches(_ context.Context, _ int32, after *model.TaxIDMatchCursor) (model.TaxIDMatchPage, error) {
	m.taxAfter = after
	return m.taxPage, m.err
}

var prospectNow = time.Date(2026, 10, 4, 2, 0, 0, 0, time.UTC)

func str(s string) *string { return &s }

func fullProspect() model.Prospect {
	store, merged, creator, updater := idfixture.Store(77), ids.From[ids.ProspectID](id5), idfixture.Admin(11), idfixture.Admin(12)
	converted := prospectNow.Add(time.Hour)
	return model.Prospect{
		ID: id9, Version: 4, DisplayName: "王記農場", VendorType: model.VendorBusiness, Status: model.ProspectStatusConverted,
		OutreachStatus: model.OutreachConverted, TaxID: str("22223223"), ConvertedStore: &store, ConvertedAt: &converted, MergedInto: &merged,
		Category: str("蔬果"), Region: str("宜蘭"), ProductSummary: str("有機蔬菜"), Positioning: str("中高價位"), ResearchSummary: str("研究"),
		PriorityLetter: str("A"), PriorityStars: 3, LogoKey: str("prospect/logo.jpg"), LogoSourceURL: str("https://example.com/logo"),
		CoverKey: str("prospect/cover.jpg"), CoverSourceURL: str("https://example.com/cover"), CreatedByAdminID: &creator, UpdatedByAdminID: &updater,
		CreatedAt: prospectNow, UpdatedAt: prospectNow.Add(time.Minute),
		Contacts:    []model.ContactPoint{{Kind: model.ContactEmail, Value: "a@example.com", Primary: true}, {Kind: model.ContactWebsite, Value: "https://wang.example.com", Primary: true}},
		CategoryIDs: []string{"c1", "c2"},
	}
}

func prospectHandler(t *testing.T, m *prospectModule) *Prospects {
	t.Helper()
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	return NewProspects(m, images)
}

func TestProspectMapperFillsEveryResponseField(t *testing.T) {
	h := prospectHandler(t, &prospectModule{})
	got, err := h.toProspect(fullProspect())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"logo_upload": true, "cover_upload": true}
	fields := got.ProtoReflect().Descriptor().Fields()
	for i := range fields.Len() {
		fd := fields.Get(i)
		if want[string(fd.Name())] {
			if got.ProtoReflect().Has(fd) {
				t.Errorf("%s 是 INPUT_ONLY，回應不能帶", fd.Name())
			}
			continue
		}
		if !got.ProtoReflect().Has(fd) {
			t.Errorf("proto 欄位 %s 沒有被填（模組欄位沒有對應？）", fd.Name())
		}
	}
	if got.GetId() != id9.String() || got.GetEtag() != "4" || got.GetTaxId() != "22223223" || got.GetConvertedStoreId() != idfixture.Store(77).String() || got.GetMergedIntoId() != id5.String() ||
		got.GetCreatedByAdminId() != idfixture.Admin(11).String() || got.GetUpdatedByAdminId() != idfixture.Admin(12).String() || got.GetPriorityStars() != 3 ||
		got.GetStatus() != adminpb.ProspectStatus_PROSPECT_STATUS_CONVERTED || got.GetOutreachStatus() != adminpb.OutreachStatus_OUTREACH_STATUS_CONVERTED ||
		got.GetVendorType() != adminpb.VendorType_VENDOR_TYPE_BUSINESS || len(got.GetContacts()) != 2 ||
		got.GetContacts()[0].GetKind() != adminpb.ContactKind_CONTACT_KIND_EMAIL || !got.GetContacts()[0].GetPrimary() ||
		got.GetLogoImage().GetUriTemplate() != "https://media.example.test/i/{preset}/prospect/logo.jpg" ||
		got.GetCoverImage().GetUriTemplate() != "https://media.example.test/i/{preset}/prospect/cover.jpg" ||
		got.GetLogoSourceUrl() != "https://example.com/logo" || got.GetCoverSourceUrl() != "https://example.com/cover" ||
		!slices.Equal(got.GetCategoryIds(), []string{"c1", "c2"}) {
		t.Fatalf("got=%v", got)
	}
	empty, err := h.toProspect(model.Prospect{ID: id1, Version: 1, DisplayName: "x", VendorType: model.VendorIndividual, Status: model.ProspectStatusActive, OutreachStatus: model.OutreachNotContacted})
	if err != nil {
		t.Fatal(err)
	}
	if empty.GetLogoImage() != nil || empty.GetCoverImage() != nil || empty.GetConvertTime() != nil || empty.GetConvertedStoreId() != "" ||
		empty.GetMergedIntoId() != "" || empty.GetTaxId() != "" || empty.GetCreatedByAdminId() != "" || len(empty.GetContacts()) != 0 {
		t.Fatalf("empty=%v", empty)
	}
	if _, err := h.toProspect(model.Prospect{LogoKey: str("https://x.example/a.jpg")}); apperr.KindOf(err) != apperr.KindUnavailable {
		t.Fatalf("err=%v", err)
	}
}

func TestProspectEnumsMatchTheModule(t *testing.T) {
	for name, mismatches := range map[string][]string{
		"ProspectStatus": rpc.EnumMismatches[adminpb.ProspectStatus](model.ProspectStatusValues()),
		"VendorType":     rpc.EnumMismatches[adminpb.VendorType](model.VendorTypeValues()),
		"OutreachStatus": rpc.EnumMismatches[adminpb.OutreachStatus](model.OutreachStatusValues()),
		"ContactKind":    rpc.EnumMismatches[adminpb.ContactKind](model.ContactKindValues()),
		"MatchTier": rpc.EnumMismatches[adminpb.ProspectMatchTier]([]model.ProspectMatchTier{
			model.MatchTaxID, model.MatchContact, model.MatchName,
		}),
	} {
		if len(mismatches) > 0 {
			t.Errorf("%s：%v", name, mismatches)
		}
	}
}

func TestProspectFieldPathsExistInTheRequests(t *testing.T) {
	for name, c := range map[string]struct {
		desc  protoreflect.MessageDescriptor
		paths rpc.FieldPaths
	}{
		"create":  {(&adminpb.CreateProspectRequest{}).ProtoReflect().Descriptor(), prospectFieldPaths},
		"update":  {(&adminpb.UpdateProspectRequest{}).ProtoReflect().Descriptor(), prospectFieldPaths},
		"preview": {(&adminpb.PreviewProspectRequest{}).ProtoReflect().Descriptor(), previewProspectPaths},
		"list":    {(&adminpb.ListProspectsRequest{}).ProtoReflect().Descriptor(), listProspectsPaths},
		"archive": {(&adminpb.ArchiveProspectRequest{}).ProtoReflect().Descriptor(), archiveProspectPaths},
		"merge":   {(&adminpb.MergeProspectsRequest{}).ProtoReflect().Descriptor(), mergeProspectsPaths},
		"convert": {(&adminpb.ConvertProspectRequest{}).ProtoReflect().Descriptor(), convertProspectPaths},
	} {
		if missing := rpc.CheckFieldPaths(c.desc, c.paths); len(missing) > 0 {
			t.Errorf("%s 缺少 %v", name, missing)
		}
	}
}

func TestProspectCommandsUseTheCallingAdmin(t *testing.T) {
	m := &prospectModule{prospect: fullProspect()}
	h := prospectHandler(t, m)
	ctx := adminCtx(idfixture.Admin(42))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := h.CreateProspect(ctx, connect.NewRequest(&adminpb.CreateProspectRequest{
		Prospect: &adminpb.Prospect{
			DisplayName: "王記", VendorType: adminpb.VendorType_VENDOR_TYPE_BUSINESS, TaxId: "22223223", PriorityStars: 2, Etag: "9", Status: adminpb.ProspectStatus_PROSPECT_STATUS_CONVERTED,
			Contacts:    []*adminpb.ProspectContact{{Kind: adminpb.ContactKind_CONTACT_KIND_PHONE, Value: "0912345678"}},
			CategoryIds: []string{"c1"},
		},
		ConfirmedDistinctProspectIds: []string{id3.String(), id8.String()},
	}))
	must(err)
	c := m.create
	if c.AdminID != idfixture.Admin(42) || c.Fields.DisplayName != "王記" || c.Fields.VendorType != model.VendorBusiness || *c.Fields.TaxID != "22223223" || c.Fields.PriorityStars != 2 ||
		c.Fields.OutreachStatus != "" || c.Fields.Category != nil || c.Fields.Region != nil || len(c.Contacts) != 1 || c.Contacts[0].Kind != model.ContactPhone ||
		!slices.Equal(c.CategoryIDs, []string{"c1"}) || !slices.Equal(c.ConfirmedDistinct, []ids.ProspectID{id3, id8}) {
		t.Fatalf("create=%+v", c)
	}
	_, err = h.ArchiveProspect(ctx, connect.NewRequest(&adminpb.ArchiveProspectRequest{Id: id9.String(), Etag: "4"}))
	must(err)
	_, err = h.RestoreProspect(ctx, connect.NewRequest(&adminpb.RestoreProspectRequest{Id: id9.String(), ConfirmedDistinctProspectIds: []string{id2.String()}}))
	must(err)
	_, err = h.MergeProspects(ctx, connect.NewRequest(&adminpb.MergeProspectsRequest{WinnerId: id9.String(), WinnerEtag: "4", LoserId: id10.String(), LoserEtag: "6"}))
	must(err)
	_, err = h.ConvertProspect(ctx, connect.NewRequest(&adminpb.ConvertProspectRequest{Id: id9.String(), StoreId: idfixture.Store(77).String(), Etag: "4"}))
	must(err)
	if a := m.archive; a.AdminID != idfixture.Admin(42) || a.ProspectID != id9 || a.ExpectedVersion != 4 {
		t.Errorf("archive=%+v", a)
	}
	if r := m.restore; r.AdminID != idfixture.Admin(42) || r.ProspectID != id9 || !slices.Equal(r.ConfirmedDistinct, []ids.ProspectID{ids.From[ids.ProspectID](id2)}) {
		t.Errorf("restore=%+v", r)
	}
	if g := m.merge; g.AdminID != idfixture.Admin(42) || g.WinnerID != id9 || g.WinnerVersion != 4 || g.LoserID != id10 || g.LoserVersion != 6 {
		t.Errorf("merge=%+v", g)
	}
	if v := m.convert; v.AdminID != idfixture.Admin(42) || v.ProspectID != id9 || v.StoreID != idfixture.Store(77) || v.ExpectedVersion != 4 {
		t.Errorf("convert=%+v", v)
	}
}

func TestProspectCommandsRejectBadIDsBeforeTheModule(t *testing.T) {
	m := &prospectModule{prospect: fullProspect()}
	h := prospectHandler(t, m)
	ctx := adminCtx(idfixture.Admin(42))
	create := func(confirmed ...string) error {
		_, err := h.CreateProspect(ctx, connect.NewRequest(&adminpb.CreateProspectRequest{
			Prospect: &adminpb.Prospect{DisplayName: "x", VendorType: adminpb.VendorType_VENDOR_TYPE_INDIVIDUAL}, ConfirmedDistinctProspectIds: confirmed,
		}))
		return err
	}
	for _, bad := range []string{"", "abc", "0", "-3", "1.5"} {
		wantInvalidArgument(t, create(bad))
		_, err := h.ArchiveProspect(ctx, connect.NewRequest(&adminpb.ArchiveProspectRequest{Id: bad, Etag: "1"}))
		wantInvalidArgument(t, err)
		_, err = h.GetProspect(ctx, connect.NewRequest(&adminpb.GetProspectRequest{Id: bad}))
		wantInvalidArgument(t, err)
		_, err = h.ConvertProspect(ctx, connect.NewRequest(&adminpb.ConvertProspectRequest{Id: id1.String(), StoreId: bad, Etag: "1"}))
		wantInvalidArgument(t, err)
		_, err = h.MergeProspects(ctx, connect.NewRequest(&adminpb.MergeProspectsRequest{WinnerId: id1.String(), WinnerEtag: "1", LoserId: bad, LoserEtag: "1"}))
		wantInvalidArgument(t, err)
	}
	_, err := h.CreateProspect(ctx, connect.NewRequest(&adminpb.CreateProspectRequest{}))
	wantInvalidArgument(t, err)
	_, err = h.CreateProspect(context.Background(), connect.NewRequest(&adminpb.CreateProspectRequest{Prospect: &adminpb.Prospect{}}))
	if err == nil {
		t.Fatal("沒有管理員不能建立")
	}
	if m.calls != 0 {
		t.Fatalf("被拒絕的請求不能呼叫模組：%d", m.calls)
	}
}

func TestProspectStateCommandsRequireAnEtagExceptRestore(t *testing.T) {
	m := &prospectModule{prospect: fullProspect()}
	h := prospectHandler(t, m)
	ctx := adminCtx(idfixture.Admin(42))
	_, err := h.UpdateProspect(ctx, connect.NewRequest(&adminpb.UpdateProspectRequest{Prospect: &adminpb.Prospect{Id: id9.String(), DisplayName: "x"}}))
	wantInvalidArgument(t, err)
	_, err = h.ArchiveProspect(ctx, connect.NewRequest(&adminpb.ArchiveProspectRequest{Id: id9.String()}))
	wantInvalidArgument(t, err)
	_, err = h.MergeProspects(ctx, connect.NewRequest(&adminpb.MergeProspectsRequest{WinnerId: id9.String(), LoserId: id10.String(), LoserEtag: "1"}))
	wantInvalidArgument(t, err)
	_, err = h.MergeProspects(ctx, connect.NewRequest(&adminpb.MergeProspectsRequest{WinnerId: id9.String(), WinnerEtag: "1", LoserId: id10.String()}))
	wantInvalidArgument(t, err)
	_, err = h.ConvertProspect(ctx, connect.NewRequest(&adminpb.ConvertProspectRequest{Id: id9.String(), StoreId: idfixture.Store(1).String()}))
	wantInvalidArgument(t, err)
	if m.calls != 0 {
		t.Fatalf("沒有 etag 的指令不能呼叫模組：%d", m.calls)
	}
	_, err = h.ArchiveProspect(ctx, connect.NewRequest(&adminpb.ArchiveProspectRequest{Id: id9.String()}))
	var ae *apperr.Error
	if !errors.As(err, &ae) || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "etag" {
		t.Fatalf("err=%v", err)
	}
	if _, err := h.RestoreProspect(ctx, connect.NewRequest(&adminpb.RestoreProspectRequest{Id: id9.String()})); err != nil {
		t.Fatal(err)
	}
	if m.calls != 1 {
		t.Fatalf("Restore 不帶 etag 也要送到模組：%d", m.calls)
	}
}

func TestProspectVersionConflictPassesThroughAsTheModuleClassified(t *testing.T) {
	m := &prospectModule{err: apperr.DeveloperOnly(apperr.KindVersionConflict, "the prospect was modified")}
	h := prospectHandler(t, m)
	_, err := h.ArchiveProspect(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ArchiveProspectRequest{Id: id9.String(), Etag: "1"}))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindVersionConflict || ae.Reason != apperr.ReasonVersionConflict {
		t.Fatalf("err=%v", err)
	}
}

func TestProspectModuleErrorsWithReasonPassThroughUnchanged(t *testing.T) {
	matched := apperr.DeveloperOnly(apperr.KindFailedPrecondition, "prospect match found").WithReason(apperr.ReasonProspectMatchFound).WithMetadata("prospectIds", "3,7,12")
	m := &prospectModule{err: matched}
	h := prospectHandler(t, m)
	valid := &adminpb.CreateProspectRequest{Prospect: &adminpb.Prospect{DisplayName: "x", VendorType: adminpb.VendorType_VENDOR_TYPE_INDIVIDUAL}}
	_, err := h.CreateProspect(adminCtx(idfixture.Admin(1)), connect.NewRequest(valid))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae != matched {
		t.Fatalf("create err=%v", err)
	}
	if _, err := h.RestoreProspect(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.RestoreProspectRequest{Id: id9.String()})); !errors.As(err, &ae) || ae != matched {
		t.Fatalf("restore err=%v", err)
	}
	if _, err := h.UpdateProspect(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.UpdateProspectRequest{Prospect: &adminpb.Prospect{Id: id9.String(), Etag: "1"}})); !errors.As(err, &ae) || ae != matched {
		t.Fatalf("update err=%v", err)
	}
}

func TestUpdateProspectSendsOnlyTheMaskedWritableFields(t *testing.T) {
	m := &prospectModule{prospect: fullProspect()}
	h := prospectHandler(t, m)
	update := func(p *adminpb.Prospect, paths ...string) error {
		t.Helper()
		_, err := h.UpdateProspect(adminCtx(idfixture.Admin(9)), connect.NewRequest(&adminpb.UpdateProspectRequest{Prospect: p, UpdateMask: mask(paths...)}))
		return err
	}
	if err := update(&adminpb.Prospect{Id: id9.String(), Etag: "4", DisplayName: "新名", Region: "花蓮", Category: "不採用", PriorityStars: 5}, "display_name", "region"); err != nil {
		t.Fatal(err)
	}
	u := m.update
	if u.AdminID != idfixture.Admin(9) || u.ProspectID != id9 || u.ExpectedVersion != 4 || *u.DisplayName != "新名" || *u.Region != "花蓮" ||
		u.Category != nil || u.PriorityStars != nil || u.TaxID != nil || u.Contacts != nil || u.CategoryIDs != nil || u.Logo != nil || u.Cover != nil ||
		u.VendorType != nil || u.OutreachStatus != nil || u.ProductSummary != nil || u.Positioning != nil || u.ResearchSummary != nil || u.PriorityLetter != nil {
		t.Fatalf("update=%+v", u)
	}
	if err := update(&adminpb.Prospect{Id: id9.String(), Etag: "4"}, "tax_id", "category", "contacts", "category_ids", "priority_stars"); err != nil {
		t.Fatal(err)
	}
	u = m.update
	if u.TaxID == nil || *u.TaxID != "" || u.Category == nil || *u.Category != "" || u.Contacts == nil || len(*u.Contacts) != 0 ||
		u.CategoryIDs == nil || len(*u.CategoryIDs) != 0 || u.PriorityStars == nil || *u.PriorityStars != 0 || u.DisplayName != nil {
		t.Fatalf("clear=%+v", u)
	}
	if err := update(&adminpb.Prospect{Id: id9.String(), Etag: "4", Contacts: []*adminpb.ProspectContact{
		{Kind: adminpb.ContactKind_CONTACT_KIND_EMAIL, Value: "a@example.com", Primary: true}, {Kind: adminpb.ContactKind_CONTACT_KIND_SOCIAL, Value: "@wang"},
	}}, "contacts"); err != nil {
		t.Fatal(err)
	}
	if c := *m.update.Contacts; len(c) != 2 || c[0] != (model.ContactPoint{Kind: model.ContactEmail, Value: "a@example.com", Primary: true}) || c[1].Kind != model.ContactSocial {
		t.Fatalf("contacts=%+v", c)
	}
	_, err := h.UpdateProspect(adminCtx(idfixture.Admin(9)), connect.NewRequest(&adminpb.UpdateProspectRequest{Prospect: &adminpb.Prospect{Id: id9.String(), Etag: "4", Positioning: "高價"}}))
	if err != nil {
		t.Fatal(err)
	}
	if u = m.update; *u.Positioning != "高價" || u.DisplayName != nil || u.Contacts != nil || u.PriorityStars != nil {
		t.Fatalf("implicit=%+v", u)
	}
	if err := update(&adminpb.Prospect{Id: id9.String(), Etag: "4", Status: adminpb.ProspectStatus_PROSPECT_STATUS_ARCHIVED, MergedIntoId: id3.String()}, "status", "merged_into_id", "id", "etag", "logo_image", "convert_time"); err != nil {
		t.Fatal(err)
	}
	u = m.update
	if u.ExpectedVersion != 4 || u.DisplayName != nil || u.VendorType != nil || u.OutreachStatus != nil || u.Logo != nil {
		t.Fatalf("outputonly=%+v", u)
	}
	calls := m.calls
	wantInvalidArgument(t, update(&adminpb.Prospect{Id: id9.String(), Etag: "4"}, "no_such_field"))
	wantInvalidArgument(t, update(&adminpb.Prospect{Id: id9.String(), Etag: "4"}, "contacts.value"))
	wantInvalidArgument(t, update(&adminpb.Prospect{Id: id9.String(), DisplayName: "x"}, "display_name"))
	if m.calls != calls {
		t.Fatal("被拒絕的修改不能呼叫模組")
	}
}

func TestUpdateProspectNeverTreatsAnUnsetOutreachStatusAsAValue(t *testing.T) {
	m := &prospectModule{prospect: fullProspect()}
	h := prospectHandler(t, m)
	send := func(p *adminpb.Prospect, paths ...string) error {
		_, err := h.UpdateProspect(adminCtx(idfixture.Admin(9)), connect.NewRequest(&adminpb.UpdateProspectRequest{Prospect: p, UpdateMask: mask(paths...)}))
		return err
	}
	wantInvalidArgument(t, send(&adminpb.Prospect{Id: id9.String(), Etag: "4"}, "outreach_status"))
	if m.calls != 0 {
		t.Fatal("不能呼叫模組")
	}
	if err := send(&adminpb.Prospect{Id: id9.String(), Etag: "4", OutreachStatus: adminpb.OutreachStatus_OUTREACH_STATUS_INVITED}, "outreach_status"); err != nil {
		t.Fatal(err)
	}
	if got := m.update.OutreachStatus; got == nil || *got != model.OutreachInvited {
		t.Fatalf("outreach=%v", got)
	}
	if err := send(&adminpb.Prospect{Id: id9.String(), Etag: "4"}, "vendor_type"); err != nil {
		t.Fatal(err)
	}
	if got := m.update.VendorType; got == nil || *got != "" {
		t.Fatalf("vendor=%v", got)
	}
}

func TestUpdateProspectImageUploadsAreInputOnlyAndNeedTheMask(t *testing.T) {
	m := &prospectModule{prospect: fullProspect()}
	h := prospectHandler(t, m)
	send := func(p *adminpb.Prospect, paths ...string) error {
		_, err := h.UpdateProspect(adminCtx(idfixture.Admin(9)), connect.NewRequest(&adminpb.UpdateProspectRequest{Prospect: p, UpdateMask: mask(paths...)}))
		return err
	}
	up := &adminpb.ProspectImageUpload{StagedToken: "tok-logo", SourceUrl: "https://example.com/p"}
	if err := send(&adminpb.Prospect{Id: id9.String(), Etag: "4", LogoUpload: up, CoverUpload: &adminpb.ProspectImageUpload{StagedToken: "tok-cover"}}, "logo_upload"); err != nil {
		t.Fatal(err)
	}
	if got := m.update; got.Logo == nil || *got.Logo != (model.ProspectImageUpload{StagedToken: "tok-logo", SourceURL: "https://example.com/p"}) || got.Cover != nil {
		t.Fatalf("logo=%+v cover=%+v", got.Logo, got.Cover)
	}
	if err := send(&adminpb.Prospect{Id: id9.String(), Etag: "4", LogoUpload: up, CoverUpload: &adminpb.ProspectImageUpload{StagedToken: "tok-cover"}}, "logo_upload", "cover_upload"); err != nil {
		t.Fatal(err)
	}
	if got := m.update; got.Logo == nil || got.Cover == nil || got.Cover.StagedToken != "tok-cover" || got.Cover.SourceURL != "" {
		t.Fatalf("both=%+v %+v", got.Logo, got.Cover)
	}
	if _, err := h.UpdateProspect(adminCtx(idfixture.Admin(9)), connect.NewRequest(&adminpb.UpdateProspectRequest{Prospect: &adminpb.Prospect{Id: id9.String(), Etag: "4", CoverUpload: up}})); err != nil {
		t.Fatal(err)
	}
	if got := m.update; got.Logo != nil || got.Cover == nil || got.Cover.StagedToken != "tok-logo" {
		t.Fatalf("implicit=%+v %+v", got.Logo, got.Cover)
	}
	calls := m.calls
	wantInvalidArgument(t, send(&adminpb.Prospect{Id: id9.String(), Etag: "4"}, "logo_upload"))
	wantInvalidArgument(t, send(&adminpb.Prospect{Id: id9.String(), Etag: "4"}, "cover_upload"))
	_, err := h.CreateProspect(adminCtx(idfixture.Admin(9)), connect.NewRequest(&adminpb.CreateProspectRequest{
		Prospect: &adminpb.Prospect{DisplayName: "x", VendorType: adminpb.VendorType_VENDOR_TYPE_BUSINESS, LogoUpload: up},
	}))
	wantInvalidArgument(t, err)
	if m.calls != calls {
		t.Fatal("被拒絕的請求不能呼叫模組")
	}
}

func TestListProspectsBindsThePageTokenToTheFilters(t *testing.T) {
	cursor := &model.ProspectCursor{UpdatedAt: prospectNow, ProspectID: id9}
	m := &prospectModule{page: model.ProspectPage{Items: []model.Prospect{fullProspect()}, Next: cursor}}
	h := prospectHandler(t, m)
	req := &adminpb.ListProspectsRequest{
		PageSize: 1, Status: adminpb.ProspectStatus_PROSPECT_STATUS_ARCHIVED, VendorType: adminpb.VendorType_VENDOR_TYPE_BUSINESS,
		Category: "蔬果", Region: "宜蘭", Keyword: "王",
	}
	got, err := h.ListProspects(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	if in := m.list; *in.Status != model.ProspectStatusArchived || *in.VendorType != model.VendorBusiness || in.OutreachStatus != nil ||
		in.Category != "蔬果" || in.Region != "宜蘭" || in.Keyword != "王" || in.PageSize != 1 {
		t.Fatalf("in=%+v", in)
	}
	req.PageToken = got.Msg.GetNextPageToken()
	if _, err := h.ListProspects(adminCtx(idfixture.Admin(1)), connect.NewRequest(req)); err != nil || m.list.After == nil || *m.list.After != *cursor {
		t.Fatalf("after=%+v err=%v", m.list.After, err)
	}
	req.Keyword = "李"
	_, err = h.ListProspects(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	wantInvalidArgument(t, err)
	req.Keyword = "王"
	req.PageToken = "不是 token"
	_, err = h.ListProspects(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	wantInvalidArgument(t, err)
	scope := rpc.FilterScope(sellerv1connect.SellerProspectAdminServiceListProspectsProcedure, req.GetStatus().String(), req.GetOutreachStatus().String(), req.GetVendorType().String(), req.GetCategory(), req.GetRegion(), req.GetKeyword())
	req.PageToken = rpc.TokenFor(scope, &model.ProspectCursor{})
	_, err = h.ListProspects(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	wantInvalidArgument(t, err)
}

func TestProspectPairListsMapEveryFieldAndRejectEmptyCursors(t *testing.T) {
	left, right := fullProspect(), fullProspect()
	right.ID = id10
	m := &prospectModule{
		dupPage: model.DuplicatePage{Items: []model.DuplicatePair{{Left: left, Right: right, MatchedOn: []model.MatchReason{model.ReasonEmail, model.ReasonName}}}, Next: &model.DuplicateCursor{LeftCreatedAt: prospectNow, LeftID: id9, RightCreatedAt: prospectNow, RightID: id10}},
		taxPage: model.TaxIDMatchPage{Items: []model.TaxIDMatch{{Prospect: left, StoreID: idfixture.Store(70), StoreName: str("店"), CompanyName: str("王記有限公司"), KYCStatus: "APPROVED"}}, Next: &model.TaxIDMatchCursor{CreatedAt: prospectNow, ProspectID: id9, StoreID: idfixture.Store(70)}},
	}
	h := prospectHandler(t, m)
	dup, err := h.ListProspectDuplicates(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListProspectDuplicatesRequest{PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if d := dup.Msg.GetDuplicates(); len(d) != 1 || d[0].GetLeft().GetId() != id9.String() || d[0].GetRight().GetId() != id10.String() || !slices.Equal(d[0].GetMatchedOn(), []adminpb.ProspectMatchReason{adminpb.ProspectMatchReason_PROSPECT_MATCH_REASON_EMAIL, adminpb.ProspectMatchReason_PROSPECT_MATCH_REASON_NAME}) || dup.Msg.GetNextPageToken() == "" {
		t.Fatalf("dup=%v", dup.Msg)
	}
	if _, err := h.ListProspectDuplicates(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListProspectDuplicatesRequest{PageToken: dup.Msg.GetNextPageToken()})); err != nil || *m.dupAfter != (model.DuplicateCursor{LeftCreatedAt: prospectNow, LeftID: id9, RightCreatedAt: prospectNow, RightID: id10}) {
		t.Fatalf("after=%v err=%v", m.dupAfter, err)
	}
	tax, err := h.ListProspectTaxIDMatches(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListProspectTaxIDMatchesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if x := tax.Msg.GetMatches(); len(x) != 1 || x[0].GetStoreId() != idfixture.Store(70).String() || x[0].GetStoreName() != "店" || x[0].GetCompanyName() != "王記有限公司" ||
		x[0].GetKycStatus() != pb.KYCStatus_KYC_STATUS_APPROVED || x[0].GetProspect().GetId() != id9.String() {
		t.Fatalf("tax=%v", tax.Msg)
	}
	if _, err := h.ListProspectTaxIDMatches(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListProspectTaxIDMatchesRequest{PageToken: tax.Msg.GetNextPageToken()})); err != nil || *m.taxAfter != (model.TaxIDMatchCursor{CreatedAt: prospectNow, ProspectID: id9, StoreID: idfixture.Store(70)}) {
		t.Fatalf("after=%v err=%v", m.taxAfter, err)
	}
	dupScope := rpc.FilterScope(sellerv1connect.SellerProspectAdminServiceListProspectDuplicatesProcedure)
	_, err = h.ListProspectDuplicates(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListProspectDuplicatesRequest{PageToken: rpc.TokenFor(dupScope, &model.DuplicateCursor{})}))
	wantInvalidArgument(t, err)
	taxScope := rpc.FilterScope(sellerv1connect.SellerProspectAdminServiceListProspectTaxIDMatchesProcedure)
	_, err = h.ListProspectTaxIDMatches(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListProspectTaxIDMatchesRequest{PageToken: rpc.TokenFor(taxScope, &model.TaxIDMatchCursor{})}))
	wantInvalidArgument(t, err)
}

func TestPreviewProspectMapsTheMatches(t *testing.T) {
	m := &prospectModule{prospect: fullProspect()}
	h := prospectHandler(t, m)
	got, err := h.PreviewProspect(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.PreviewProspectRequest{
		DisplayName: "王記", TaxId: "22223223", Contacts: []*adminpb.ProspectContact{{Kind: adminpb.ContactKind_CONTACT_KIND_EMAIL, Value: "a@example.com"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if in := m.preview; in.DisplayName != "王記" || in.TaxID != "22223223" || len(in.Contacts) != 1 || in.Contacts[0].Kind != model.ContactEmail {
		t.Fatalf("preview=%+v", in)
	}
	if x := got.Msg.GetMatches(); len(x) != 1 || x[0].GetTier() != adminpb.ProspectMatchTier_PROSPECT_MATCH_TIER_T2_CONTACT || !slices.Equal(x[0].GetMatchedOn(), []adminpb.ProspectMatchReason{adminpb.ProspectMatchReason_PROSPECT_MATCH_REASON_EMAIL}) || x[0].GetProspect().GetId() != id9.String() {
		t.Fatalf("matches=%v", got.Msg)
	}
}

func TestMarkProspectsDistinctUsesTheCallingAdminAndValidatesIDs(t *testing.T) {
	m := &prospectModule{}
	h := prospectHandler(t, m)
	if _, err := h.MarkProspectsDistinct(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.MarkProspectsDistinctRequest{FirstProspectId: id9.String(), SecondProspectId: id3.String()})); err != nil {
		t.Fatal(err)
	}
	if got := m.mark; got != (model.MarkProspectsDistinctInput{FirstID: id9, SecondID: id3, AdminID: idfixture.Admin(42)}) {
		t.Fatalf("mark=%+v", got)
	}
	calls := m.calls
	for _, bad := range []string{"", "abc", "0", "-1", "9"} {
		_, err := h.MarkProspectsDistinct(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.MarkProspectsDistinctRequest{FirstProspectId: bad, SecondProspectId: id3.String()}))
		wantInvalidArgument(t, err)
		_, err = h.MarkProspectsDistinct(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.MarkProspectsDistinctRequest{FirstProspectId: id9.String(), SecondProspectId: bad}))
		wantInvalidArgument(t, err)
	}
	if _, err := h.MarkProspectsDistinct(context.Background(), connect.NewRequest(&adminpb.MarkProspectsDistinctRequest{FirstProspectId: id9.String(), SecondProspectId: id3.String()})); err == nil {
		t.Fatal("沒有管理員不能標記")
	}
	if m.calls != calls {
		t.Fatal("被拒絕的請求不能呼叫模組")
	}
	m.err = apperr.DeveloperOnly(apperr.KindInvalidInput, "a prospect cannot be distinct from itself").On("SecondID")
	_, err := h.MarkProspectsDistinct(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.MarkProspectsDistinctRequest{FirstProspectId: id9.String(), SecondProspectId: id9.String()}))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("err=%v", err)
	}
}

func TestCreateProspectUploadRejectionNamesTheFieldThatWasSet(t *testing.T) {
	h := prospectHandler(t, &prospectModule{})
	up := &adminpb.ProspectImageUpload{StagedToken: "tok"}
	for path, p := range map[string]*adminpb.Prospect{
		"prospect.logo_upload":  {DisplayName: "x", VendorType: adminpb.VendorType_VENDOR_TYPE_BUSINESS, LogoUpload: up},
		"prospect.cover_upload": {DisplayName: "x", VendorType: adminpb.VendorType_VENDOR_TYPE_BUSINESS, CoverUpload: up},
	} {
		_, err := h.CreateProspect(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.CreateProspectRequest{Prospect: p}))
		var ae *apperr.Error
		if !errors.As(err, &ae) || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != path {
			t.Errorf("%s：err=%v", path, err)
		}
	}
}

func TestUpdateProspectWildcardMaskRequiresUploadsAndOutreachStatus(t *testing.T) {
	m := &prospectModule{prospect: fullProspect()}
	h := prospectHandler(t, m)
	send := func(p *adminpb.Prospect) error {
		_, err := h.UpdateProspect(adminCtx(idfixture.Admin(9)), connect.NewRequest(&adminpb.UpdateProspectRequest{Prospect: p, UpdateMask: mask("*")}))
		return err
	}
	up := &adminpb.ProspectImageUpload{StagedToken: "tok"}
	base := func() *adminpb.Prospect {
		return &adminpb.Prospect{Id: id9.String(), Etag: "4", DisplayName: "x", VendorType: adminpb.VendorType_VENDOR_TYPE_BUSINESS, OutreachStatus: adminpb.OutreachStatus_OUTREACH_STATUS_INVITED, LogoUpload: up, CoverUpload: up}
	}
	for name, mutate := range map[string]func(*adminpb.Prospect){
		"沒有 outreach_status": func(p *adminpb.Prospect) { p.OutreachStatus = adminpb.OutreachStatus_OUTREACH_STATUS_UNSPECIFIED },
		"沒有 logo_upload":     func(p *adminpb.Prospect) { p.LogoUpload = nil },
		"沒有 cover_upload":    func(p *adminpb.Prospect) { p.CoverUpload = nil },
	} {
		p := base()
		mutate(p)
		wantInvalidArgument(t, send(p))
		if m.calls != 0 {
			t.Fatalf("%s：被拒絕的請求不能呼叫模組", name)
		}
	}
	if err := send(base()); err != nil {
		t.Fatal(err)
	}
	if u := m.update; u.Logo == nil || u.Cover == nil || *u.OutreachStatus != model.OutreachInvited || *u.DisplayName != "x" || u.Contacts == nil || u.CategoryIDs == nil {
		t.Fatalf("update=%+v", u)
	}
}

func TestMatchReasonsMatchTheContractEnum(t *testing.T) {
	if got := rpc.EnumMismatches[adminpb.ProspectMatchReason](model.MatchReasonValues()); len(got) != 0 {
		t.Fatalf("mismatches: %v", got)
	}
}
