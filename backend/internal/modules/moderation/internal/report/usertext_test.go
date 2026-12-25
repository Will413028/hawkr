package report

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	moderationtext "github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestAReportWithoutAReporterIsRejectedInTheRequestLocale(t *testing.T) {
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	_, err := (&Service{}).Submit(ctx, model.SubmitInput{})
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v", err)
	}
	message, ok := ae.UserSentence()
	sentence, locale := message.String(), message.Lang()
	want := moderationtext.ReportReporterRequired(uitext.EN).String()
	if !ok || locale != uitext.EN || sentence != want || strings.ContainsFunc(sentence, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		t.Fatalf("sentence = %q %v %v, want %q", sentence, locale, ok, want)
	}
}
