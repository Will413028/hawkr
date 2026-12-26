package model

import (
	"testing"
	"uuid"
)

func TestContentIdentityCoversBodyAndImages(t *testing.T) {
	t.Parallel()
	first, second := uuid.NewV7(), uuid.NewV7()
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
