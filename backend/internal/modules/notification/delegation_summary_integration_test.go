//go:build integration

package notification

import (
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestDelegationSessionEndedSendsOneSummaryPerSession(t *testing.T) {
	f := setupGovernance(t, nil)
	owner, storeID := f.storeOwner(t)
	ended := func(sessionID ids.DelegationSessionID) delegation.SessionEnded {
		return delegation.SessionEnded{
			EventID: uuid.NewV7(), OccurredAt: governanceAt, SessionID: sessionID, StoreID: storeID, SellerAccountID: owner,
			Reason: delegation.ReasonSellerRequest, EndReason: delegation.EndedByOperator, ReadCount: 3, ChangeCount: 2, RevealCount: 1,
		}
	}
	first, second := ids.New[ids.DelegationSessionID](uuid.NewV7), ids.New[ids.DelegationSessionID](uuid.NewV7)
	emit(t, f, ended(first))
	emit(t, f, ended(first))
	if got := f.inboxTypes(t, owner); !slices.Equal(got, []string{"delegation_session_ended"}) {
		t.Fatalf("同一個 session 重送只有一則摘要：%v", got)
	}
	if got := f.channels(t, owner); !slices.Equal(got, []string{"EMAIL", "PUSH"}) {
		t.Fatalf("摘要走站內、推播與 email：%v", got)
	}
	emit(t, f, ended(second))
	if got := f.inboxTypes(t, owner); !slices.Equal(got, []string{"delegation_session_ended", "delegation_session_ended"}) {
		t.Fatalf("另一個 session 是另一則：%v", got)
	}
}
