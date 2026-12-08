package media_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/media"
	pb "github.com/Will413028/hawkr/go-pkg/proto/media"
	"google.golang.org/grpc"
)

type stubMediaServiceClient struct {
	finalizeImagesFn    func(ctx context.Context, req *pb.FinalizeImagesRequest) (*pb.FinalizeImagesResponse, error)
	linkImagesCalled    bool
	linkImagesCallCount int
	linkImagesFn        func(ctx context.Context, req *pb.LinkImagesRequest) (*pb.LinkImagesResponse, error)
}

func (s *stubMediaServiceClient) BatchGetAssetMetadata(
	_ context.Context, _ *pb.BatchGetAssetMetadataRequest, _ ...grpc.CallOption,
) (*pb.BatchGetAssetMetadataResponse, error) {
	return &pb.BatchGetAssetMetadataResponse{}, nil
}

func (s *stubMediaServiceClient) FinalizeImages(ctx context.Context, req *pb.FinalizeImagesRequest, _ ...grpc.CallOption) (*pb.FinalizeImagesResponse, error) {
	return s.finalizeImagesFn(ctx, req)
}

func (s *stubMediaServiceClient) LinkImages(ctx context.Context, req *pb.LinkImagesRequest, _ ...grpc.CallOption) (*pb.LinkImagesResponse, error) {
	s.linkImagesCalled = true
	s.linkImagesCallCount++
	if s.linkImagesFn != nil {
		return s.linkImagesFn(ctx, req)
	}
	return &pb.LinkImagesResponse{Code: 0}, nil
}

func (s *stubMediaServiceClient) CreateUploadSession(_ context.Context, _ *pb.CreateUploadSessionRequest, _ ...grpc.CallOption) (*pb.CreateUploadSessionResponse, error) {
	return nil, nil
}
func (s *stubMediaServiceClient) CompleteUploadSession(_ context.Context, _ *pb.CompleteUploadSessionRequest, _ ...grpc.CallOption) (*pb.CompleteUploadSessionResponse, error) {
	return nil, nil
}
func (s *stubMediaServiceClient) UnlinkImages(_ context.Context, _ *pb.UnlinkImagesRequest, _ ...grpc.CallOption) (*pb.UnlinkImagesResponse, error) {
	return nil, nil
}
func (s *stubMediaServiceClient) ServerUploadAndFinalize(_ context.Context, _ *pb.ServerUploadAndFinalizeRequest, _ ...grpc.CallOption) (*pb.ServerUploadAndFinalizeResponse, error) {
	return nil, nil
}

func (s *stubMediaServiceClient) ServerUploadSecureAndFinalize(_ context.Context, _ *pb.ServerUploadSecureAndFinalizeRequest, _ ...grpc.CallOption) (*pb.ServerUploadSecureAndFinalizeResponse, error) {
	return nil, nil
}

func (s *stubMediaServiceClient) ServerReadSecureAsset(_ context.Context, _ *pb.ServerReadSecureAssetRequest, _ ...grpc.CallOption) (*pb.ServerReadSecureAssetResponse, error) {
	return nil, nil
}

func (s *stubMediaServiceClient) ReleaseReferences(_ context.Context, _ *pb.ReleaseReferencesRequest, _ ...grpc.CallOption) (*pb.ReleaseReferencesResponse, error) {
	return nil, nil
}

func TestFinalizeAndLink_Success(t *testing.T) {
	stub := &stubMediaServiceClient{
		finalizeImagesFn: func(_ context.Context, req *pb.FinalizeImagesRequest) (*pb.FinalizeImagesResponse, error) {
			if len(req.StagedTokens) != 1 || req.StagedTokens[0] != "tok-abc" {
				t.Errorf("StagedTokens = %v, want [tok-abc]", req.StagedTokens)
			}
			if req.RefType != "7108" {
				t.Errorf("RefType = %q, want 7108", req.RefType)
			}
			return &pb.FinalizeImagesResponse{
				Code: 0,
				Assets: []*pb.FinalizedAsset{
					{AssetId: "asset-1", ObjectKey: "posts/img.jpg"},
				},
			}, nil
		},
	}

	info, err := media.FinalizeAndLink(context.Background(), stub, "tok-abc", "7108", "99")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.AssetId != "asset-1" {
		t.Errorf("AssetId = %q, want asset-1", info.AssetId)
	}
	if info.ObjectKey != "posts/img.jpg" {
		t.Errorf("ObjectKey = %q, want posts/img.jpg", info.ObjectKey)
	}
	if !stub.linkImagesCalled {
		t.Error("LinkImages should be called")
	}
}

func TestFinalizeAndLink_FinalizeError(t *testing.T) {
	stub := &stubMediaServiceClient{
		finalizeImagesFn: func(_ context.Context, _ *pb.FinalizeImagesRequest) (*pb.FinalizeImagesResponse, error) {
			return nil, errors.New("network error")
		},
	}

	_, err := media.FinalizeAndLink(context.Background(), stub, "tok-bad", "7108", "99")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if stub.linkImagesCalled {
		t.Error("LinkImages should not be called when FinalizeImages fails")
	}
}

func TestFinalizeAndLink_FinalizeNonZeroCode(t *testing.T) {
	stub := &stubMediaServiceClient{
		finalizeImagesFn: func(_ context.Context, _ *pb.FinalizeImagesRequest) (*pb.FinalizeImagesResponse, error) {
			return &pb.FinalizeImagesResponse{Code: 400, Message: "invalid token"}, nil
		},
	}

	_, err := media.FinalizeAndLink(context.Background(), stub, "tok-bad", "7108", "99")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if stub.linkImagesCalled {
		t.Error("LinkImages should not be called on non-zero code")
	}
}

func TestFinalizeAndLink_EmptyAssets(t *testing.T) {
	stub := &stubMediaServiceClient{
		finalizeImagesFn: func(_ context.Context, _ *pb.FinalizeImagesRequest) (*pb.FinalizeImagesResponse, error) {
			return &pb.FinalizeImagesResponse{Code: 0, Assets: nil}, nil
		},
	}

	_, err := media.FinalizeAndLink(context.Background(), stub, "tok-empty", "7108", "99")
	if err == nil {
		t.Fatal("expected error when assets empty, got nil")
	}
	if stub.linkImagesCalled {
		t.Error("LinkImages should not be called when no assets returned")
	}
}

func TestFinalizeAndLink_LinkTransportError_Propagated(t *testing.T) {
	stub := &stubMediaServiceClient{
		finalizeImagesFn: func(_ context.Context, _ *pb.FinalizeImagesRequest) (*pb.FinalizeImagesResponse, error) {
			return &pb.FinalizeImagesResponse{
				Code:   0,
				Assets: []*pb.FinalizedAsset{{AssetId: "asset-2", ObjectKey: "chat/img.jpg"}},
			}, nil
		},
		linkImagesFn: func(_ context.Context, _ *pb.LinkImagesRequest) (*pb.LinkImagesResponse, error) {
			return nil, errors.New("link service unavailable")
		},
	}

	_, err := media.FinalizeAndLink(context.Background(), stub, "tok-ok", "7107", "55")
	if err == nil {
		t.Fatal("expected error when LinkImages fails, got nil")
	}
	if stub.linkImagesCallCount != 3 {
		t.Errorf("LinkImages call count = %d, want 3 (retried)", stub.linkImagesCallCount)
	}
}

func TestFinalizeAndLink_LinkNonZeroCode_Propagated(t *testing.T) {
	stub := &stubMediaServiceClient{
		finalizeImagesFn: func(_ context.Context, _ *pb.FinalizeImagesRequest) (*pb.FinalizeImagesResponse, error) {
			return &pb.FinalizeImagesResponse{
				Code:   0,
				Assets: []*pb.FinalizedAsset{{AssetId: "asset-3", ObjectKey: "chat/img2.jpg"}},
			}, nil
		},
		linkImagesFn: func(_ context.Context, _ *pb.LinkImagesRequest) (*pb.LinkImagesResponse, error) {
			return &pb.LinkImagesResponse{Code: 500, Message: "db down"}, nil
		},
	}

	_, err := media.FinalizeAndLink(context.Background(), stub, "tok-ok", "7107", "55")
	if err == nil {
		t.Fatal("expected error when LinkImages returns non-zero code, got nil")
	}
}

func TestFinalizeAndLink_LinkRetriedThenSucceeds(t *testing.T) {
	stub := &stubMediaServiceClient{
		finalizeImagesFn: func(_ context.Context, _ *pb.FinalizeImagesRequest) (*pb.FinalizeImagesResponse, error) {
			return &pb.FinalizeImagesResponse{
				Code:   0,
				Assets: []*pb.FinalizedAsset{{AssetId: "asset-4", ObjectKey: "chat/img3.jpg"}},
			}, nil
		},
	}
	stub.linkImagesFn = func(_ context.Context, _ *pb.LinkImagesRequest) (*pb.LinkImagesResponse, error) {
		if stub.linkImagesCallCount < 3 {
			return nil, errors.New("transient")
		}
		return &pb.LinkImagesResponse{Code: 0}, nil
	}

	info, err := media.FinalizeAndLink(context.Background(), stub, "tok-ok", "7107", "55")
	if err != nil {
		t.Fatalf("expected success on third attempt, got: %v", err)
	}
	if info.ObjectKey != "chat/img3.jpg" {
		t.Errorf("ObjectKey = %q, want chat/img3.jpg", info.ObjectKey)
	}
	if stub.linkImagesCallCount != 3 {
		t.Errorf("LinkImages call count = %d, want 3", stub.linkImagesCallCount)
	}
}
