package model

import (
	"errors"
	"fmt"
	"math"
	"math/big"

	"github.com/jackc/pgx/v5/pgtype"
)

func QuantityToInt32(n pgtype.Numeric) (int32, error) {
	if !n.Valid || n.NaN || n.InfinityModifier != pgtype.Finite || n.Int == nil {
		return 0, errors.New("ordering: invalid catalog item quantity")
	}
	v := new(big.Int).Set(n.Int)
	switch {
	case n.Exp > 0:
		mul := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n.Exp)), nil)
		v.Mul(v, mul)
	case n.Exp < 0:
		div := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-n.Exp)), nil)
		rem := new(big.Int)
		v.QuoRem(v, div, rem)
		if rem.Sign() != 0 {
			return 0, errors.New("ordering: fractional catalog item quantity")
		}
	}
	if !v.IsInt64() {
		return 0, errors.New("ordering: catalog item quantity overflow")
	}
	i64 := v.Int64()
	if i64 <= 0 || i64 > math.MaxInt32 {
		return 0, fmt.Errorf("ordering: catalog item quantity out of range: %d", i64)
	}
	return int32(i64), nil
}
