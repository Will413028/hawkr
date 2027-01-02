package rpc

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestParseOptionalKeepsTheParsersOwnRuleForTheZeroID(t *testing.T) {
	t.Parallel()
	zero := uuid.Nil().String()
	if got, err := ParseOptional("id", "", ParseUUID); got != nil || err != nil {
		t.Errorf("empty: got = %v err = %v, want neither", got, err)
	}
	if got, err := ParseOptional("id", zero, ParseEntityUUID[ids.AdminID]); err != nil || got == nil || !got.IsZero() {
		t.Errorf("accepting parser: got = %v err = %v", got, err)
	}
	if got, err := ParseOptional("id", zero, ParseEntityID[ids.StoreID]); err == nil || got != nil {
		t.Errorf("refusing parser: got = %v err = %v", got, err)
	}
}
