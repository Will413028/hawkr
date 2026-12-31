package httpapi

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
)

type Effect int

const (
	EffectRead Effect = iota + 1

	EffectWrite

	EffectSelfService
)

func (e Effect) valid() bool { return e == EffectRead || e == EffectWrite || e == EffectSelfService }

func effectOf(procedure string) Effect {
	if p, ok := customerProcedures[procedure]; ok {
		return p.effect
	}
	return EffectWrite
}

func customerServiceDescriptors(services []service) ([]protoreflect.ServiceDescriptor, error) {
	return serviceDescriptors(services, "顧客", func(a rpc.Audience) bool { return a != rpc.AudienceAdmin })
}
