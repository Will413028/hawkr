package buyer

import (
	"testing"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1"
)

func TestListFollowedStoreProductsIsUnimplementedUntilWired(t *testing.T) {
	_, err := (&App{}).ListFollowedStoreProducts(t.Context(), connect.NewRequest(&pb.ListFollowedStoreProductsRequest{}))
	if connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("code = %v, err = %v", connect.CodeOf(err), err)
	}
}
