package model

import "testing"

func TestMemberStoresAnswersOnlyForTheQueriedBuyer(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		facts   MemberStores
		buyerID int64
		storeID int64
		want    bool
		wantErr bool
	}{
		"沒有提供":      {facts: MemberStores{}, buyerID: 1, storeID: 10, wantErr: true},
		"沒有提供、買家 0": {facts: MemberStores{}, storeID: 10, wantErr: true},
		"查過、沒有任何店":  {facts: NewMemberStores(1, nil), buyerID: 1, storeID: 10},
		"在清單裡":      {facts: NewMemberStores(1, []int64{10}), buyerID: 1, storeID: 10, want: true},
		"不在清單裡":     {facts: NewMemberStores(1, []int64{10}), buyerID: 1, storeID: 20},
		"買家不符":      {facts: NewMemberStores(1, []int64{10}), buyerID: 2, storeID: 10, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := test.facts.Spent(test.buyerID, test.storeID)
			if (err != nil) != test.wantErr || got != test.want {
				t.Fatalf("Spent(%d, %d) = %v, %v，預期 %v，錯誤 %v", test.buyerID, test.storeID, got, err, test.want, test.wantErr)
			}
		})
	}
}
