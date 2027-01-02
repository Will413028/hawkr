package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestContentIdentityGolden(t *testing.T) {
	var in struct {
		Body   string
		Images []ids.AssetID
	}
	goldentest.Fill(t, &in)
	goldentest.Check(t, "content_identity.golden.json", map[string]any{
		"content": ContentIdentity(in.Body, in.Images...),
	})
}
