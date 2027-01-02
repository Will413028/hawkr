package contentmatch

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (m *Module) Candidates(ctx context.Context, at time.Time, accountID ids.AccountID, kind contentkind.Kind) ([]Candidate, error) {
	return m.bank.Candidates(ctx, at, accountID, kind, uuid.Nil())
}
