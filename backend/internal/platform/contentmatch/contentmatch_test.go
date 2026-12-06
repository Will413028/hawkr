package contentmatch

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

func TestValidContentKind(t *testing.T) {
	for _, kind := range []contentkind.Kind{contentkind.Product, contentkind.Post} {
		if !validContentKind(kind) {
			t.Errorf("%s is not valid", kind)
		}
	}
	for _, kind := range []contentkind.Kind{contentkind.Comment, contentkind.ChatMessage, ""} {
		if validContentKind(kind) {
			t.Errorf("%s is valid", kind)
		}
	}
}
