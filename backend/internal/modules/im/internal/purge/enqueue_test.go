package purge

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
)

func TestEnqueueEraseRejectsInvalidParties(t *testing.T) {
	t.Parallel()
	s := New(Deps{})
	for _, c := range []struct {
		kind model.PartyKind
		id   int64
	}{{model.PartyBuyer, 0}, {model.PartyStore, -1}, {model.PartyKind("OTHER"), 5}, {model.PartyKind(""), 5}} {
		if err := s.EnqueueErase(context.Background(), c.kind, c.id); err == nil {
			t.Errorf("%q/%d 應該被拒絕", c.kind, c.id)
		}
	}
}
