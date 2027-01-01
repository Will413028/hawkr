package buyer_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestBlockingYourselfAnswersInTheRequestLocale(t *testing.T) {
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	_, err := unbackedModule().BlockBuyer(ctx, idfixture.Buyer(1), idfixture.Buyer(1))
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

func unbackedModule() *Module {
	return New(Deps{NewID: uuid.NewV7, Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Events: events.NewBus(), Media: &media.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now})
}
