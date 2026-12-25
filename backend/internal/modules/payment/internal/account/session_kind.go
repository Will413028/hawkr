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
	if collection == model.CollectionPlatform && canEmbed(supported, declared) {
		return SessionEmbedded
	}
	return SessionHosted
}

func canEmbed(supported, declared []model.EmbeddedRuntime) bool {
	return slices.ContainsFunc(declared, func(r model.EmbeddedRuntime) bool { return slices.Contains(supported, r) })
}
