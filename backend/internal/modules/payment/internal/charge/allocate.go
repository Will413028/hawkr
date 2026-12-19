package charge

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
)

var errAllocateInput = errors.New("charge: 分攤的輸入不合")

func allocateSettlement(amount int64, weights []int64) ([]int64, error) {
	if amount < 0 || len(weights) == 0 {
		return nil, fmt.Errorf("%w：金額 %d、權重數 %d", errAllocateInput, amount, len(weights))
	}
	total := new(big.Int)
	for _, a := range weights {
		if a < 0 {
			return nil, fmt.Errorf("%w：權重 %d", errAllocateInput, a)
		}
		total.Add(total, big.NewInt(a))
	}
	if total.Sign() == 0 {
		return nil, fmt.Errorf("%w：權重合計為零", errAllocateInput)
	}
	out := make([]int64, len(weights))
	remainders := make([]*big.Int, len(weights))
	var assigned int64
	for i, a := range weights {
		num := new(big.Int).Mul(big.NewInt(amount), big.NewInt(a))
		q, r := new(big.Int).QuoRem(num, total, new(big.Int))
		out[i], remainders[i] = q.Int64(), r
		assigned += out[i]
	}
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(x, y int) bool {
		return remainders[order[x]].Cmp(remainders[order[y]]) > 0
	})
	for k := int64(0); k < amount-assigned; k++ {
		out[order[k]]++
	}
	return out, nil
}
