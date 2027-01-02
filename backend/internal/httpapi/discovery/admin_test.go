package discovery

import (
	"context"
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/discovery/v1"
	discoverypb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type adminFake struct {
	layout          discovery.HomeLayout
	err             error
	expectedVersion int64
	blocks          []discovery.HomeBlockInput
	actor           adminaudit.Actor
}

func TestHomeLayoutAdminProtoMetadataMatchesCatalog(t *testing.T) {
	service := adminpb.File_hawkr_admin_discovery_v1_discovery_proto.Services().ByName("DiscoveryAdminService")
	get := service.Methods().ByName("GetHomeLayout")
	options, ok := get.Options().(*descriptorpb.MethodOptions)
	if !ok || options.GetIdempotencyLevel() != descriptorpb.MethodOptions_NO_SIDE_EFFECTS {
		t.Fatal("GetHomeLayout must be NO_SIDE_EFFECTS")
	}
	requestEtag := service.Methods().ByName("ReplaceHomeLayout").Input().Fields().ByName("etag")
	getResponseEtag := get.Output().Fields().ByName("etag")
	replaceResponseEtag := service.Methods().ByName("ReplaceHomeLayout").Output().Fields().ByName("etag")
	for name, field := range map[string]protoreflect.FieldDescriptor{
		"ReplaceHomeLayoutRequest.etag":  requestEtag,
		"GetHomeLayoutResponse.etag":     getResponseEtag,
		"ReplaceHomeLayoutResponse.etag": replaceResponseEtag,
	} {
		want := annotations.FieldBehavior_REQUIRED
		if name != "ReplaceHomeLayoutRequest.etag" {
			want = annotations.FieldBehavior_OUTPUT_ONLY
		}
		if !fieldHasBehavior(field, want) {
			t.Errorf("%s missing field_behavior %s", name, want)
		}
	}
}

func fieldHasBehavior(field protoreflect.FieldDescriptor, want annotations.FieldBehavior) bool {
	behaviors, _ := proto.GetExtension(field.Options(), annotations.E_FieldBehavior).([]annotations.FieldBehavior)
	return slices.Contains(behaviors, want)
}

func (f *adminFake) HomeLayout(context.Context) (discovery.HomeLayout, error) {
	return f.layout, f.err
}

func (f *adminFake) ReplaceHomeLayout(_ context.Context, actor adminaudit.Actor, version int64, blocks []discovery.HomeBlockInput) (discovery.HomeLayout, error) {
	f.actor, f.expectedVersion, f.blocks = actor, version, blocks
	for i, block := range blocks {
		if !block.Kind.Valid() {
			return discovery.HomeLayout{}, &discovery.LayoutInputError{Index: i, Field: "kind", Problem: discovery.LayoutKindInvalid}
		}
	}
	return f.layout, f.err
}

func homeAdminContext() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(19)})
}

func TestReplaceHomeLayoutPassesEtagAndOptionalCollectionID(t *testing.T) {
	id := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000901")
	f := &adminFake{layout: discovery.HomeLayout{Version: 8}}
	h, err := NewAdmin(f)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.ReplaceHomeLayout(homeAdminContext(), connect.NewRequest(&adminpb.ReplaceHomeLayoutRequest{
		Etag: "7",
		Blocks: []*adminpb.HomeBlockInput{
			{Kind: discoverypb.HomeBlockKind_HOME_BLOCK_KIND_COLLECTION, CollectionId: ptr(id.String()), TitleZhTw: "推薦", TitleEn: "Picks"},
			{Kind: discoverypb.HomeBlockKind_HOME_BLOCK_KIND_POSTS, TitleZhTw: "動態", TitleEn: "Posts"},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if f.expectedVersion != 7 || len(f.blocks) != 2 || f.blocks[0].CollectionID == nil || *f.blocks[0].CollectionID != id || f.blocks[1].CollectionID != nil {
		t.Fatalf("version=%d blocks=%+v", f.expectedVersion, f.blocks)
	}
	if f.actor.AdminID != idfixture.Admin(19) {
		t.Fatalf("actor = %+v", f.actor)
	}
}

func TestReplaceHomeLayoutRoundTripsCollectionKind(t *testing.T) {
	id := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000902")
	f := &adminFake{layout: discovery.HomeLayout{Version: 2, Blocks: []discovery.HomeBlock{{
		Position: 1, Kind: discovery.HomeBlockCollection, CollectionID: &id,
		TitleZhTW: "編輯推薦", TitleEn: "Editor's picks",
	}}}}
	h, err := NewAdmin(f)
	if err != nil {
		t.Fatal(err)
	}
	replaced, err := h.ReplaceHomeLayout(homeAdminContext(), connect.NewRequest(&adminpb.ReplaceHomeLayoutRequest{
		Etag: "1",
		Blocks: []*adminpb.HomeBlockInput{{
			Kind: discoverypb.HomeBlockKind_HOME_BLOCK_KIND_COLLECTION, CollectionId: ptr(id.String()),
			TitleZhTw: "編輯推薦", TitleEn: "Editor's picks",
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.blocks) != 1 || f.blocks[0].Kind != discovery.HomeBlockCollection {
		t.Fatalf("replace block kind = %+v", f.blocks)
	}
	if len(replaced.Msg.GetBlocks()) != 1 || replaced.Msg.GetBlocks()[0].GetKind() != discoverypb.HomeBlockKind_HOME_BLOCK_KIND_COLLECTION {
		t.Fatalf("replace response block = %v", replaced.Msg.GetBlocks())
	}
	got, err := h.GetHomeLayout(homeAdminContext(), connect.NewRequest(&adminpb.GetHomeLayoutRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Msg.GetBlocks()[0].GetKind() != discoverypb.HomeBlockKind_HOME_BLOCK_KIND_COLLECTION {
		t.Fatalf("get block kind = %s", got.Msg.GetBlocks()[0].GetKind())
	}
}

func TestReplaceHomeLayoutMapsBlockInputErrorsToFieldPaths(t *testing.T) {
	f := &adminFake{err: &discovery.LayoutInputError{Index: -1, Field: "blocks", Problem: discovery.LayoutTooManyBlocks}}
	h, err := NewAdmin(f)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.ReplaceHomeLayout(homeAdminContext(), connect.NewRequest(&adminpb.ReplaceHomeLayoutRequest{Etag: "1"}))
	if code := connect.CodeOf(rpc.ConnectError(context.Background(), err)); code != connect.CodeInvalidArgument {
		t.Fatalf("error code = %v", code)
	}
	if got := badRequestFields(err); !slices.Equal(got, []string{"blocks"}) {
		t.Fatalf("field paths = %v", got)
	}
}

func TestReplaceHomeLayoutRejectsMoreThanTwentyBlocksAtBlocksField(t *testing.T) {
	f := &adminFake{}
	h, err := NewAdmin(f)
	if err != nil {
		t.Fatal(err)
	}
	blocks := make([]*adminpb.HomeBlockInput, discovery.MaxHomeBlocks+1)
	for i := range blocks {
		blocks[i] = &adminpb.HomeBlockInput{
			Kind: discoverypb.HomeBlockKind_HOME_BLOCK_KIND_POSTS, TitleZhTw: "動態", TitleEn: "Posts",
		}
	}
	_, err = h.ReplaceHomeLayout(homeAdminContext(), connect.NewRequest(&adminpb.ReplaceHomeLayoutRequest{Etag: "1", Blocks: blocks}))
	if code := connect.CodeOf(rpc.ConnectError(context.Background(), err)); code != connect.CodeInvalidArgument {
		t.Fatalf("error code = %v", code)
	}
	if got := badRequestFields(err); !slices.Equal(got, []string{"blocks"}) {
		t.Fatalf("field paths = %v", got)
	}
	if f.expectedVersion != 0 || len(f.blocks) != 0 {
		t.Fatalf("module called for oversized layout: version=%d blocks=%d", f.expectedVersion, len(f.blocks))
	}
}

func TestReplaceHomeLayoutMapsMissingCollectionToBlockField(t *testing.T) {
	f := &adminFake{err: &discovery.LayoutInputError{Index: 2, Field: "collection_id", Problem: discovery.LayoutCollectionNotFound}}
	h, err := NewAdmin(f)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.ReplaceHomeLayout(homeAdminContext(), connect.NewRequest(&adminpb.ReplaceHomeLayoutRequest{Etag: "1"}))
	if got := badRequestFields(err); !slices.Equal(got, []string{"blocks[2].collection_id"}) {
		t.Fatalf("field paths = %v", got)
	}
}

func TestReplaceHomeLayoutMapsStaleVersionToVersionConflict(t *testing.T) {
	f := &adminFake{err: discovery.ErrHomeLayoutVersionConflict}
	h, err := NewAdmin(f)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.ReplaceHomeLayout(homeAdminContext(), connect.NewRequest(&adminpb.ReplaceHomeLayoutRequest{Etag: "1"}))
	if code := connect.CodeOf(rpc.ConnectError(context.Background(), err)); code != connect.CodeAborted {
		t.Fatalf("error code = %v", code)
	}
	if got := errorInfoReason(err); got != "VERSION_CONFLICT" {
		t.Fatalf("error reason = %q", got)
	}
}

func errorInfoReason(err error) string {
	ce := rpc.ConnectError(context.Background(), err)
	for _, detail := range ce.Details() {
		value, detailErr := detail.Value()
		if detailErr != nil {
			continue
		}
		if info, ok := value.(*errdetails.ErrorInfo); ok {
			return info.GetReason()
		}
	}
	return ""
}

func TestReplaceHomeLayoutPreservesUnexpectedErrors(t *testing.T) {
	want := errors.New("store unavailable")
	f := &adminFake{err: want}
	h, err := NewAdmin(f)
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.ReplaceHomeLayout(homeAdminContext(), connect.NewRequest(&adminpb.ReplaceHomeLayoutRequest{Etag: "1"}))
	if !errors.Is(err, want) {
		t.Fatalf("error = %v", err)
	}
}

func badRequestFields(err error) []string {
	ce := rpc.ConnectError(context.Background(), err)
	var out []string
	for _, detail := range ce.Details() {
		value, detailErr := detail.Value()
		if detailErr != nil {
			continue
		}
		if bad, ok := value.(*errdetails.BadRequest); ok {
			for _, violation := range bad.GetFieldViolations() {
				out = append(out, violation.GetField())
			}
		}
	}
	return out
}

func ptr[T any](v T) *T { return &v }
