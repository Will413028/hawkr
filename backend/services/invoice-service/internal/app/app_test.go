package app

import (
	"testing"

	"go.uber.org/fx"
)

func TestNew_WholeGraphResolves(t *testing.T) {
	opts := append([]fx.Option{fx.NopLogger}, modules()...)
	if err := fx.ValidateApp(opts...); err != nil {
		t.Fatalf("整張 fx 圖解不開（這個錯誤在補這支測試之前，只有叢集上的開機會發現）：%v", err)
	}
}
