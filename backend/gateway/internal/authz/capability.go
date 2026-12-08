package authz

type Capability string

const (
	CapAccountSelfRead Capability = "CAP_ACCOUNT_SELF_READ"

	CapStorefrontWrite Capability = "CAP_STOREFRONT_WRITE"

	CapProductManage Capability = "CAP_PRODUCT_MANAGE"

	CapOrderFulfill Capability = "CAP_ORDER_FULFILL"

	CapOrderContract Capability = "CAP_ORDER_CONTRACT"

	CapMarketing Capability = "CAP_MARKETING"

	CapContentContract Capability = "CAP_CONTENT_CONTRACT"

	CapChatSend Capability = "CAP_CHAT_SEND"

	CapChatRead Capability = "CAP_CHAT_READ"

	CapNotification Capability = "CAP_NOTIFICATION"

	CapAccountClose Capability = "CAP_ACCOUNT_CLOSE"

	CapInvoiceManage Capability = "CAP_INVOICE_MANAGE"

	CapInvoiceTaxRemedy Capability = "CAP_INVOICE_TAX_REMEDY"
)

var AllCapabilities = []Capability{
	CapAccountSelfRead, CapStorefrontWrite, CapProductManage, CapOrderFulfill,
	CapOrderContract, CapMarketing, CapContentContract,
	CapChatSend, CapChatRead, CapNotification, CapAccountClose,
	CapInvoiceManage, CapInvoiceTaxRemedy,
}

func IsKnown(cap Capability) bool {
	for _, c := range AllCapabilities {
		if c == cap {
			return true
		}
	}
	return false
}

func IsSellerView(view string) bool {
	return view == "seller" || view == "selling"
}
