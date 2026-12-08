package account

import (
	"slices"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
)

type SessionKind int

const (
	SessionHosted SessionKind = iota + 1

	SessionEmbedded
)

func ChooseSession(collection model.RequirementCollection, supported, declared []model.EmbeddedRuntime) SessionKind {
	if collection != model.CollectionPlatform {
		return SessionHosted
	}
	for _, r := range declared {
		if slices.Contains(supported, r) {
			return SessionEmbedded
		}
	}
	return SessionHosted
}
