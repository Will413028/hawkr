package delegation

import (
	"strconv"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"google.golang.org/grpc/codes"
)

func ParseExpectedVersion(raw string) (*int64, error) {
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return nil, bizStatus(codes.InvalidArgument, bizcode.DelegationInvalidCommand,
			"expected_version must be a non-negative integer string")
	}
	return &v, nil
}
