package domain

import (
	"errors"
	"sort"
)

const MaxAmount int64 = 199_999

const maxSafeOperand int64 = 1 << 31

var (
	ErrAllocateNegative = errors.New("invoice: allocate: negative input")

	ErrAllocateOperandTooLarge = errors.New("invoice: allocate: operand exceeds overflow guard")

	ErrAllocateTooLarge = errors.New("invoice: allocate: total exceeds sum of weights")
)

func AllocateLargestRemainder(weights []int64, total int64) ([]int64, error) {
	if total < 0 {
		return nil, ErrAllocateNegative
	}
	for _, w := range weights {
		if w < 0 {
			return nil, ErrAllocateNegative
		}
	}
	if total >= maxSafeOperand {
		return nil, ErrAllocateOperandTooLarge
	}
	var sum int64
	for _, w := range weights {
		sum += w
		if sum >= maxSafeOperand {
			return nil, ErrAllocateOperandTooLarge
		}
	}
	if total > sum {
		return nil, ErrAllocateTooLarge
	}

	out := make([]int64, len(weights))
	if total == 0 || sum == 0 {
		return out, nil
	}
	if total == sum {
		copy(out, weights)
		return out, nil
	}

	rem := make([]int64, len(weights))
	var allocated int64
	for i, w := range weights {
		num := total * w
		out[i] = num / sum
		rem[i] = num - out[i]*sum
		allocated += out[i]
	}

	remaining := int(total - allocated)
	if remaining > 0 {
		order := make([]int, len(weights))
		for i := range order {
			order[i] = i
		}
		sort.SliceStable(order, func(a, b int) bool {
			ia, ib := order[a], order[b]
			if rem[ia] != rem[ib] {
				return rem[ia] > rem[ib]
			}
			if weights[ia] != weights[ib] {
				return weights[ia] > weights[ib]
			}
			return ia < ib
		})
		for k := 0; k < remaining; k++ {
			out[order[k]]++
		}
	}
	return out, nil
}
