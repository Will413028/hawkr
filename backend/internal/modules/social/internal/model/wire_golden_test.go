package model

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestEventWireGolden(t *testing.T) {
	goldentest.Types(t, "event_wire.golden.json",
		CommentCreated{},
		CommentLiked{},
		CommentReplied{},
		PostContentChanged{},
		PostCreated{},
		PostDeleted{},
		PostLiked{},
		PostPublishRepeated{},
		PostPublished{},
		PostScheduleCanceled{},
		PostScheduled{},
		PostUnpublishRepeated{},
		PostUnpublished{},
		PostUnscheduleRepeated{},
		PostUnscheduled{},
		PostUpdated{},
		PostVisible{},
	)
}
