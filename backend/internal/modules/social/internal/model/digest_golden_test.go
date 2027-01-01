package model

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestContentIdentityGolden(t *testing.T) {
	var in struct {
		Body   string
		Images []uuid.UUID
	}
	goldentest.Fill(t, &in)
	goldentest.Check(t, "content_identity.golden.json", map[string]any{
		"content": ContentIdentity(in.Body, in.Images...),
	})
}
