package model

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestContentIdentityCoversBodyAndImages(t *testing.T) {
	t.Parallel()
	first, second := ids.New[ids.AssetID](uuid.NewV7), ids.New[ids.AssetID](uuid.NewV7)
	want := ContentIdentity("限量陶杯", first)
	if got := ContentIdentity("限量陶杯", first, first); got != want {
		t.Error("同一張圖重複後內容識別變了")
	}
	for name, got := range map[string]string{
		"改內文": ContentIdentity("限量陶碗", first),
		"換圖":  ContentIdentity("限量陶杯", second),
		"增圖":  ContentIdentity("限量陶杯", first, second),
		"刪圖":  ContentIdentity("限量陶杯"),
	} {
		if got == want {
			t.Errorf("%s後內容識別沒變", name)
		}
	}
}
