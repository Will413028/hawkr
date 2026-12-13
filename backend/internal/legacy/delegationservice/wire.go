package delegationservice

import (
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
)

func toWire[T ~string](v T) string { return strings.ToLower(string(v)) }

func fromWire[T ~string](s string) T {
	v := T(strings.ToUpper(s))
	if toWire(v) != s {
		return ""
	}
	return v
}

func capabilityToWire(c delegation.Capability) string {
	return strings.ToLower(strings.Replace(string(c), "_", ".", 1))
}

func capabilityFromWire(s string) delegation.Capability {
	if i := strings.IndexByte(s, '.'); i <= 0 || s != strings.ToLower(s) || strings.Contains(s, "_") {
		return ""
	}
	return delegation.Capability(strings.ToUpper(strings.Replace(s, ".", "_", 1)))
}
