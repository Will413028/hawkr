package ordering

import (
	"context"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var testAccess = withDeclaredCapabilities(map[string]rpc.Access{
	"/hawkr.ordering.v1.OrderingAppService/ApproveNotReceivedReport":    {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/ApproveReturnRequest":        {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/CancelOrder":                 {Identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/CancelSellerOrder":           {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/ConfirmCheckout":             {Identities: rpc.CallerAccount | rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/ConfirmReceipt":              {Identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/ConfirmReturnReceipt":        {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/CreateReturnRequest":         {Identities: rpc.CallerAccount | rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/ExtendReturnConfirmation":    {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/GetAfterSale":                {Identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/GetOrder":                    {Identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/GetOrderStatusCounts":        {Identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/GetSellerAfterSale":          {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/GetSellerOrder":              {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/GetSellerOrderStatusCounts":  {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/ListAfterSales":              {Identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/ListOrders":                  {Identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/ListSellerAfterSales":        {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/ListSellerOrders":            {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/PreviewCheckout":             {Identities: rpc.CallerAccount | rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/RefundReturnWithoutShipping": {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/RefundSellerOrder":           {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/RejectNotReceivedReport":     {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/RejectReturnRequest":         {Identities: rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/ReportNotReceived":           {Identities: rpc.CallerAccount | rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/RevealRecipientContact":      {Identities: rpc.CallerAccount},
	"/hawkr.ordering.v1.OrderingAppService/ShipOrder":                   {Identities: rpc.CallerAccount | rpc.CallerStore},
	"/hawkr.ordering.v1.OrderingAppService/ShipReturn":                  {Identities: rpc.CallerBuyer},
	"/hawkr.ordering.v1.OrderingAppService/WithdrawAfterSale":           {Identities: rpc.CallerBuyer},
})

func withDeclaredCapabilities(table map[string]rpc.Access) map[string]rpc.Access {
	for procedure, declared := range SellerDeclarations() {
		access := table[procedure]
		access.Seller = declared
		table[procedure] = access
	}
	return table
}

func accessCtx(method string, ctx context.Context) context.Context {
	for procedure, access := range testAccess {
		if strings.HasSuffix(procedure, "/"+method) {
			return rpc.WithAccess(ctx, procedure, access)
		}
	}
	panic("no access declaration for " + method)
}

func evidenceCtx(accountID ids.AccountID) context.Context {
	return rpc.WithAccess(accountCtx(accountID), EvidenceRoute, rpc.Access{
		Identities: rpc.CallerBuyer | rpc.CallerStoreOptional, Seller: rpc.AtResolver(seller.CapOrderFulfill),
	})
}
