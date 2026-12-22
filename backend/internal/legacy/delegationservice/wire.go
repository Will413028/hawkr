package delegationservice

import (
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
)

func toWire[T ~string](v T) string { return strings.ToLower(string(v)) }

func capabilityToWire(c delegation.Capability) string {
	return strings.ToLower(strings.Replace(string(c), "_", ".", 1))
}
