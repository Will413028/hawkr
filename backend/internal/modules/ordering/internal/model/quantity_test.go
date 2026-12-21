package model

import (
	"math/big"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestQuantityToInt32HandlesPostgresNumericScale(t *testing.T) {
	t.Parallel()
	got, err := QuantityToInt32(pgtype.Numeric{Int: big.NewInt(30000), Exp: -4, Valid: true})
	if err != nil || got != 3 {
		t.Fatalf("got = %d, err = %v, want 3", got, err)
	}
}
