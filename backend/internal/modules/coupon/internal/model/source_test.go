package model

import "testing"

func TestSourceTypeValid(t *testing.T) {
	if !SourceAftersalesCase.Valid() {
		t.Fatal("AFTERSALES_CASE must be valid")
	}
	if SourceType("ADMIN_COMPENSATION").Valid() {
		t.Fatal("ADMIN_COMPENSATION must be invalid")
	}
}
