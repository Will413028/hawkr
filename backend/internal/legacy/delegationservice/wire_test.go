package delegationservice

import (
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
)

func TestWireCodesStayLowercaseOnTheLegacyContract(t *testing.T) {
	for want, got := range map[string]string{
		"active":          toWire(delegation.DelegationActive),
		"revoked":         toWire(delegation.DelegationRevoked),
		"expired":         toWire(delegation.DelegationExpired),
		"high":            toWire(delegation.RiskHigh),
		"interactive":     toWire(delegation.AuditInteractive),
		"platform_policy": toWire(delegation.AuthorizationPlatformPolicy),
		"seller_request":  toWire(delegation.ReasonSellerRequest),
		"storefront":      toWire(delegation.ResourceStorefront),
	} {
		if got != want {
			t.Errorf("toWire = %q，預期 %q", got, want)
		}
	}
}

func TestCapabilitiesStayLowercaseDottedOnTheLegacyContract(t *testing.T) {
	for _, c := range delegation.Capabilities() {
		wire := capabilityToWire(c)
		if wire != strings.ToLower(wire) || strings.Count(wire, ".") != 1 || strings.Contains(wire, "_") {
			t.Errorf("capabilityToWire(%q) = %q，舊契約是小寫帶點", c, wire)
		}
	}
	if capabilityToWire(delegation.CapabilityProductsDelete) != "products.delete" || capabilityToWire(delegation.CapabilityMediaUpload) != "media.upload" {
		t.Error("products.delete 或 media.upload 的舊格式不對")
	}
}
