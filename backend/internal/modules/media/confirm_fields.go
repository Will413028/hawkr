package media

import (
	"context"
	"errors"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Confirmer interface {
	Confirm(ctx context.Context, uploader Uploader, token string, want Visibility) (ConfirmedAsset, error)
}

type ConfirmItem struct{ Field, Token string }

func defaultRejectedMessage(ctx context.Context) string {
	return text.MediaConfirmSomeUnusable(uitext.LocaleFrom(ctx)).Text
}

func ImageRequiredMessage(ctx context.Context) string {
	return text.MediaImageRequired(uitext.LocaleFrom(ctx)).Text
}

func ConfirmFields(ctx context.Context, m Confirmer, uploader Uploader, items []ConfirmItem, want Visibility) ([]ConfirmedAsset, error) {
	out := make([]ConfirmedAsset, 0, len(items))
	var violations []apperr.FieldViolation
	var causes []error
	elsewhere := false
	for _, it := range items {
		asset, err := m.Confirm(ctx, uploader, it.Token, want)
		if err != nil {
			if kind := apperr.KindOf(err); kind == apperr.KindNotFound || kind == apperr.KindFailedPrecondition || kind == apperr.KindInvalidInput {
				message := defaultRejectedMessage(ctx)
				var ae *apperr.Error
				if errors.As(err, &ae) && ae.Message != "" {
					message = ae.Message
				}
				elsewhere = elsewhere || errors.Is(err, ErrUploadAlreadyConfirmed)
				violations = append(violations, apperr.FieldViolation{Field: it.Field, Message: message})
				causes = append(causes, fmt.Errorf("確認 %s：%w", it.Field, err))
				continue
			}
			return nil, err
		}
		out = append(out, asset)
	}
	if len(violations) == 0 {
		return out, nil
	}
	message := violations[0].Message
	for _, v := range violations[1:] {
		if v.Message != message {
			message = defaultRejectedMessage(ctx)
			break
		}
	}
	out2 := apperr.WithCause(apperr.InvalidInputFields(violations, "%s", message), errors.Join(causes...))
	if elsewhere {
		out2 = model.MarkConfirmedElsewhere(out2)
	}
	return nil, out2
}

func ConfirmField(ctx context.Context, m Confirmer, uploader Uploader, field, token string, want Visibility) (ConfirmedAsset, error) {
	assets, err := ConfirmFields(ctx, m, uploader, []ConfirmItem{{Field: field, Token: token}}, want)
	if err != nil {
		return ConfirmedAsset{}, err
	}
	return assets[0], nil
}
