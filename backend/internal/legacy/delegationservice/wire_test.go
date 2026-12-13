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
	if v := fromWire[delegation.AuditOrigin]("scheduled"); v != delegation.AuditScheduled {
		t.Errorf("fromWire(scheduled) = %q", v)
	}
	for _, in := range []string{"", "SCHEDULED", "Scheduled"} {
		if v := fromWire[delegation.AuditOrigin](in); v != "" {
			t.Errorf("fromWire(%q) = %q，預期空字串（只收小寫）", in, v)
		}
	}
}

func TestCapabilitiesStayLowercaseDottedOnTheLegacyContract(t *testing.T) {
	for _, c := range delegation.Capabilities() {
		wire := capabilityToWire(c)
		if wire != strings.ToLower(wire) || strings.Count(wire, ".") != 1 || strings.Contains(wire, "_") {
			t.Errorf("capabilityToWire(%q) = %q，舊契約是小寫帶點", c, wire)
		}
		if back := capabilityFromWire(wire); back != c {
			t.Errorf("capabilityFromWire(%q) = %q，預期 %q", wire, back, c)
		}
	}
	if capabilityToWire(delegation.CapabilityProductsDelete) != "products.delete" || capabilityToWire(delegation.CapabilityMediaUpload) != "media.upload" {
		t.Error("products.delete 或 media.upload 的舊格式不對")
	}
	for _, in := range []string{"", "PRODUCTS_DELETE", "products_delete", "Products.Delete", "products", ".delete"} {
		if v := capabilityFromWire(in); v != "" {
			t.Errorf("capabilityFromWire(%q) = %q，預期空字串", in, v)
		}
	}
}
