package image

import (
	"context"

	"github.com/cshum/vipsgen/vips"
)

func SanitizeFailing(ctx context.Context, d []byte, lim Limits, stage string, err error) (Result, error) {
	return sanitize(ctx, d, lim, func(s string) error {
		if s == stage {
			return err
		}
		return nil
	})
}

func AlphaOpaque(a *vips.Image) (float64, error) { return alphaOpaque(a) }

const (
	StageColour  = stageColour
	StageAutorot = stageAutorot
	StageAlpha   = stageAlpha
	StageFlatten = stageFlatten
	StageEncode  = stageEncode
)

func CheckPixels(w, h, pages int, f Format, lim Limits) error {
	return checkPixels(w, h, pages, f, lim)
}
