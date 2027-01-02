package resolver

import (
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func categoryID(n int) ids.CategoryID {
	return ids.MustParse[ids.CategoryID](fmt.Sprintf("00000000-0000-7000-8000-%012d", n))
}

func parentOf(n int) *ids.CategoryID {
	id := categoryID(n)
	return &id
}
