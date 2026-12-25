package pagination

import "github.com/Will413028/hawkr/backend/internal/platform/apperr"

func PageSize(size, def, max int32) (int32, error) {
	switch {
	case size < 0:
		return 0, apperr.DeveloperOnly(apperr.KindInvalidInput, "page size must not be negative").On("PageSize")
	case size == 0:
		return def, nil
	case size > max:
		return max, nil
	}
	return size, nil
}
