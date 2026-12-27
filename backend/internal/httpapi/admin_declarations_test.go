package httpapi

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	_ "google.golang.org/protobuf/types/known/emptypb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/adminauth"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	modmoderation "github.com/Will413028/hawkr/backend/internal/modules/moderation"
	modsocial "github.com/Will413028/hawkr/backend/internal/modules/social"
)

func TestMountedAdminServicesMatchTheDeclarations(t *testing.T) {
	services, err := connectServices(Deps{Moderation: &modmoderation.Module{}, Social: &modsocial.Module{}, Catalog: &modcatalog.Module{}, ClosingOrders: struct{ httpseller.ClosingOrders }{}, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := adminServiceDescriptors(services)
	if err != nil {
		t.Fatal(err)
	}
	methods := 0
	for _, d := range descriptors {
		methods += d.Methods().Len()
	}
	if len(descriptors) != 18 || methods != len(adminauth.Procedures()) {
		t.Fatalf("掛載 %d 個 admin service、%d 支方法；宣告 %d 支", len(descriptors), methods, len(adminauth.Procedures()))
	}
}

func TestMountedAdminServiceWithoutDeclarationsIsRejected(t *testing.T) {
	const pkg = "hawkr.admin.fakeundeclared.v1alpha1"
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:       proto.String("hawkr/admin/fakeundeclared/v1alpha1/fake.proto"),
		Package:    proto.String(pkg),
		Syntax:     proto.String("proto3"),
		Dependency: []string{"google/protobuf/empty.proto"},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: proto.String("FakeAdminService"),
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name:       proto.String("DoThing"),
				InputType:  proto.String(".google.protobuf.Empty"),
				OutputType: proto.String(".google.protobuf.Empty"),
			}},
		}},
	}, protoregistry.GlobalFiles)
	if err != nil {
		t.Fatal(err)
	}
	if err := protoregistry.GlobalFiles.RegisterFile(fd); err != nil {
		t.Fatal(err)
	}

	real, err := connectServices(Deps{Moderation: &modmoderation.Module{}, Social: &modsocial.Module{}, Catalog: &modcatalog.Module{}, ClosingOrders: struct{ httpseller.ClosingOrders }{}, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), Images: characterize.Images(t), Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	mounted := append(slices.Clone(real), service{path: "/" + pkg + ".FakeAdminService/", handler: http.NotFoundHandler()})
	err = checkAdminDeclarations(mounted)
	if err == nil || !strings.Contains(err.Error(), "/"+pkg+".FakeAdminService/DoThing 沒有授權宣告") {
		t.Fatalf("掛了沒有宣告的 admin service：err=%v", err)
	}

	err = checkAdminDeclarations([]service{{path: "/hawkr.admin.nodescriptor.v1alpha1.NoneAdminService/", handler: http.NotFoundHandler()}})
	if err == nil || !strings.Contains(err.Error(), "找不到 admin service") {
		t.Fatalf("沒有 descriptor：err=%v", err)
	}

	if err := checkAdminDeclarations(real[:1]); err == nil {
		t.Fatal("少掛 admin service 卻沒有失敗")
	}
}
