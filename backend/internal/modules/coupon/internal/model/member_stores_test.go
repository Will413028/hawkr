package model

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestMemberStoresAnswersOnlyForTheQueriedBuyer(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		facts   MemberStores
		buyerID ids.BuyerID
		storeID uuid.UUID
		want    bool
		wantErr bool
	}{
		"沒有提供":      {facts: MemberStores{}, buyerID: idfixture.Buyer(1), storeID: idfixture.Store(10), wantErr: true},
		"沒有提供、買家 0": {facts: MemberStores{}, storeID: idfixture.Store(10), wantErr: true},
		"查過、沒有任何店":  {facts: NewMemberStores(idfixture.Buyer(1), nil), buyerID: idfixture.Buyer(1), storeID: idfixture.Store(10)},
		"在清單裡":      {facts: NewMemberStores(idfixture.Buyer(1), []uuid.UUID{idfixture.Store(10)}), buyerID: idfixture.Buyer(1), storeID: idfixture.Store(10), want: true},
		"不在清單裡":     {facts: NewMemberStores(idfixture.Buyer(1), []uuid.UUID{idfixture.Store(10)}), buyerID: idfixture.Buyer(1), storeID: idfixture.Store(20)},
		"買家不符":      {facts: NewMemberStores(idfixture.Buyer(1), []uuid.UUID{idfixture.Store(10)}), buyerID: idfixture.Buyer(2), storeID: idfixture.Store(10), wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := test.facts.Spent(test.buyerID, test.storeID)
			if (err != nil) != test.wantErr || got != test.want {
				t.Fatalf("Spent(%s, %s) = %v, %v，預期 %v，錯誤 %v", test.buyerID, test.storeID, got, err, test.want, test.wantErr)
			}
		})
	}
}
