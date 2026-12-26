package buyer_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestBlockingYourselfAnswersInTheRequestLocale(t *testing.T) {
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	_, err := unbackedModule().BlockBuyer(ctx, 1, 1)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindInvalidInput {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	if !ok || locale != uitext.EN || sentence != text.BuyerCannotBlockSelf(uitext.EN).String() {
		t.Fatalf("sentence = %q (%s), %v", sentence, locale, ok)
	}
}

type untouchedSKUs struct{}

func (untouchedSKUs) LockForSubscription(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

func unbackedModule() *Module {
	return New(Deps{DB: &db.DB{}, Events: events.NewBus(), Media: &media.Module{}, SKUs: untouchedSKUs{}, Jobs: jobs.NewDiscard(), Now: time.Now})
}
