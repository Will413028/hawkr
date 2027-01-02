package repost

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type failingOwner struct {
	Owner
	err error
}

func (o failingOwner) MatchContent(context.Context, contentkind.ContentRef, ids.MeasureID, ...ids.BankEntryID) (contentmatch.ContentHit, error) {
	return contentmatch.ContentHit{}, o.err
}

func TestScreeningThatKeepsFailingIsNeverDiscarded(t *testing.T) {
	t.Parallel()
	failure := errors.New("calendar not covered")
	w := &worker{service: New(Deps{Owners: map[contentkind.Kind]Owner{contentkind.Post: failingOwner{err: failure}}, Logger: slog.New(slog.DiscardHandler)})}
	job := func(attempt int) *river.Job[Args] {
		return &river.Job[Args]{JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: 3}, Args: Args{ContentKind: contentkind.Post, ContentID: uuid.NewV7()}}
	}
	if err := w.Work(t.Context(), job(2)); !errors.Is(err, failure) {
		t.Fatalf("Work before the last attempt = %v, want the failure so River backs off", err)
	}
	var snooze *rivertype.JobSnoozeError
	if err := w.Work(t.Context(), job(3)); !errors.As(err, &snooze) || snooze.Duration != time.Hour {
		t.Fatalf("Work on the last attempt = %v, want a one hour snooze", err)
	}
}
