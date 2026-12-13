package model

import (
	"fmt"
	"slices"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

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

	CapPublicListing Capability = "CAP_PUBLIC_LISTING"
)

func Capabilities() []Capability {
	return []Capability{
		CapAccountSelfRead, CapStorefrontWrite, CapProductManage, CapOrderFulfill, CapOrderContract, CapMarketing,
		CapContentContract, CapChatSend, CapChatRead, CapNotification, CapAccountClose,
		CapInvoiceManage, CapInvoiceTaxRemedy,
	}
}

func AllCapabilities() []Capability { return append(Capabilities(), CapPublicListing) }

var needs = map[Capability][]Requirement{
	CapAccountSelfRead:  {RequirementActive},
	CapOrderFulfill:     {RequirementActive},
	CapOrderContract:    {RequirementActive},
	CapContentContract:  {RequirementActive},
	CapChatSend:         {RequirementActive},
	CapChatRead:         {RequirementActive},
	CapNotification:     {RequirementActive},
	CapInvoiceTaxRemedy: {RequirementActive},
	CapAccountClose:     {RequirementActive, RequirementNotPendingDeletion},
	CapStorefrontWrite:  {RequirementActive, RequirementNotSuspended, RequirementNotPendingDeletion},
	CapProductManage:    {RequirementActive, RequirementNotSuspended, RequirementNotPendingDeletion},
	CapMarketing:        {RequirementActive, RequirementNotSuspended, RequirementNotPendingDeletion},
	CapInvoiceManage:    {RequirementActive, RequirementNotSuspended, RequirementNotPendingDeletion},
	CapPublicListing: {
		RequirementActive, RequirementNotSuspended, RequirementOnboardingComplete, RequirementStoreName, RequirementLogo,
		RequirementTownCode, RequirementNotPendingDeletion,
	},
}

func Needs(c Capability) []Requirement {
	var out []Requirement
	for _, r := range Requirements() {
		if slices.Contains(needs[c], r) {
			out = append(out, r)
		}
	}
	return out
}

func GrantedWhenSuspended() []Capability {
	var out []Capability
	for _, c := range Capabilities() {
		if !slices.Contains(needs[c], RequirementNotSuspended) {
			out = append(out, c)
		}
	}
	return out
}

type CapabilityStatus struct {
	Capability Capability
	Active     bool
	Missing    []Requirement
}

func missingFor(c Capability, s Store) []Requirement {
	var missing []Requirement
	for _, r := range Needs(c) {
		if !met(r, s) {
			missing = append(missing, r)
		}
	}
	return missing
}

func CapabilitiesOf(s Store) []CapabilityStatus {
	all := AllCapabilities()
	out := make([]CapabilityStatus, 0, len(all))
	for _, c := range all {
		missing := missingFor(c, s)
		out = append(out, CapabilityStatus{Capability: c, Active: len(missing) == 0, Missing: missing})
	}
	return out
}

func ActiveCapabilities(statuses []CapabilityStatus) []Capability {
	var out []Capability
	for _, st := range statuses {
		if st.Active && st.Capability != CapPublicListing {
			out = append(out, st.Capability)
		}
	}
	return out
}

func (s Store) Can(c Capability) bool {
	if !slices.Contains(Capabilities(), c) {
		panic(fmt.Sprintf("seller: Store.Can 不接受 %q：它不是動作類能力", c))
	}
	return len(missingFor(c, s)) == 0
}

func Authorize(s Store, c Capability) error {
	if !slices.Contains(Capabilities(), c) {
		return fmt.Errorf("seller: %q 不是可以授權的賣家能力", c)
	}
	if !s.Conditions.Derived {
		return fmt.Errorf("seller: 店家 %d 的條件沒有推導過，不能授權", s.StoreID)
	}
	missing := missingFor(c, s)
	switch {
	case len(missing) == 0:
		return nil
	case slices.Contains(missing, RequirementActive):
		return apperr.NotFound("店家已關閉")
	case slices.Contains(missing, RequirementNotSuspended):
		return apperr.PermissionDenied("seller account is suspended").WithReason(apperr.ReasonSellerSuspended)
	default:
		return NewRequirementMissing(missing)
	}
}
