package moderation

import (
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
)

var testAccess = map[string]rpc.Access{
	"/hawkr.moderation.v1alpha1.ModerationAppService/AddReportSupplement":     {Identities: rpc.CallerAccount | rpc.CallerBuyer},
	"/hawkr.moderation.v1alpha1.ModerationAppService/GetMyEnforcement":        {Identities: rpc.CallerBuyer},
	"/hawkr.moderation.v1alpha1.ModerationAppService/GetMyReport":             {Identities: rpc.CallerBuyer},
	"/hawkr.moderation.v1alpha1.ModerationAppService/ListMyEnforcements":      {Identities: rpc.CallerBuyer},
	"/hawkr.moderation.v1alpha1.ModerationAppService/ListMyReports":           {Identities: rpc.CallerBuyer},
	"/hawkr.moderation.v1alpha1.ModerationAppService/ListMyStoreReports":      {Identities: rpc.CallerStore},
	"/hawkr.moderation.v1alpha1.ModerationAppService/SubmitEnforcementAppeal": {Identities: rpc.CallerAccount | rpc.CallerBuyer},
	"/hawkr.moderation.v1alpha1.ModerationAppService/SubmitReport":            {Identities: rpc.CallerAccount | rpc.CallerBuyer | rpc.CallerStoreOptional},
}

func init() {
	for procedure, declared := range SellerDeclarations() {
		if access, ok := testAccess[procedure]; ok {
			access.Seller = declared
			testAccess[procedure] = access
		}
	}
}
