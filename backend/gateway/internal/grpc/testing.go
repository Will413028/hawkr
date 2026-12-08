package grpc

import (
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	aftersalespb "github.com/Will413028/hawkr/go-pkg/proto/aftersales"
	buyerpb "github.com/Will413028/hawkr/go-pkg/proto/buyer"
	cartpb "github.com/Will413028/hawkr/go-pkg/proto/cart"
	orderpb "github.com/Will413028/hawkr/go-pkg/proto/order"
	productpb "github.com/Will413028/hawkr/go-pkg/proto/product"
	sellerpb "github.com/Will413028/hawkr/go-pkg/proto/seller"
	"google.golang.org/grpc"
)

func NewAccountClientForTest(c accountpb.AccountServiceClient) *AccountClient {
	return &AccountClient{client: c}
}

func NewAccountDelegationClientForTest(c accountpb.DelegationServiceClient) *AccountClient {
	return &AccountClient{delegation: c}
}

func NewAccountClientOverConnForTest(conn *grpc.ClientConn) *AccountClient {
	return &AccountClient{conn: conn, client: accountpb.NewAccountServiceClient(conn)}
}

func NewSellerClientForTest(c sellerpb.SellerServiceClient) *SellerClient {
	return &SellerClient{client: c}
}

func NewOrderClientForTest(c orderpb.OrderServiceClient) *OrderClient {
	return &OrderClient{orderClient: c}
}

func NewBuyerClientForTest(c buyerpb.BuyerServiceClient) *BuyerClient {
	return &BuyerClient{client: c}
}

func NewCartClientForTest(c cartpb.CartServiceClient) *CartClient {
	return &CartClient{client: c}
}

func NewProductClientForTest(c productpb.ProductServiceClient) *ProductClient {
	return &ProductClient{client: c}
}

func NewAftersalesClientForTest(c aftersalespb.AfterSalesServiceClient) *AftersalesClient {
	return &AftersalesClient{client: c}
}
