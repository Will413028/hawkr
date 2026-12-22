package rpc

import commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"

func OptionalUnit(code string) *commonpb.Unit {
	if code == "" {
		return nil
	}
	u := EnumToProto[commonpb.Unit](code)
	return &u
}
