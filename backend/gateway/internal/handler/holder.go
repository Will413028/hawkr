package handler

import (
	"github.com/Will413028/hawkr/gateway/internal/buyerid"
	"github.com/Will413028/hawkr/gateway/internal/config"
	grpcclient "github.com/Will413028/hawkr/gateway/internal/grpc"
	"github.com/Will413028/hawkr/gateway/internal/storeid"
)

type Holder struct {
	Account      *grpcclient.AccountClient
	Seller       *grpcclient.SellerClient
	Buyer        *grpcclient.BuyerClient
	Product      *grpcclient.ProductClient
	Order        *grpcclient.OrderClient
	Cart         *grpcclient.CartClient
	Category     *grpcclient.CategoryClient
	Aftersales   *grpcclient.AftersalesClient
	Invoice      *grpcclient.InvoiceServiceClient
	Store        *storeid.Resolver
	BuyerID      *buyerid.Resolver
	MediaBaseURL string
	WebBaseURL   string
	Docs         *Docs

	Delegation config.DelegationConfig
}
