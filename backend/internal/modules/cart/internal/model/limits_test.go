package model

import "testing"

func TestRequestListLimitsCoverAFullCart(t *testing.T) {
	if MaxGetCartRequestSelectedSkuIds < MaxLines || MaxRemoveCartItemsRequestSkuIds < MaxLines {
		t.Fatalf("請求清單上限 %d、%d 小於購物車列數上限 %d：滿車時無法全選或一次清空", MaxGetCartRequestSelectedSkuIds, MaxRemoveCartItemsRequestSkuIds, MaxLines)
	}
}
