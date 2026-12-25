package validation

import "github.com/Will413028/hawkr/backend/internal/platform/apperr"

func RequireVersion(what string, v int64) error {
	if v <= 0 {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "updating the "+what+" requires the etag it was read with")
	}
	return nil
}
