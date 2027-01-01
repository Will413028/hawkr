package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestContentIdentityGolden(t *testing.T) {
	goldentest.Check(t, "content_identity.golden.json", map[string]any{
		"content": goldentest.Call(t, ContentIdentity),
		"product": goldentest.Call(t, ProductIdentity),
	})
}
