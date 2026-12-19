package charge

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestAllocationSplitsTheSpikeGrossAndKeepsTheSum(t *testing.T) {
	got, err := allocateSettlement(1005, []int64{11100, 22200})
	if err != nil || !slices.Equal(got, []int64{335, 670}) {
		t.Fatalf("allocation = %v, %v, want [335 670]", got, err)
	}
}

func TestAllocationGivesTheLeftoverToTheLargestRemainderThenTheEarlierOrder(t *testing.T) {
	cases := []struct {
		gross   int64
		amounts []int64
		want    []int64
	}{
		{100, []int64{1, 1, 1}, []int64{34, 33, 33}},
		{101, []int64{1, 1, 1}, []int64{34, 34, 33}},
		{10, []int64{3, 3, 4}, []int64{3, 3, 4}},
		{7, []int64{1, 2}, []int64{2, 5}},
		{1, []int64{5, 5, 5}, []int64{1, 0, 0}},
		{0, []int64{5, 5}, []int64{0, 0}},
		{9, []int64{9}, []int64{9}},
	}
	for _, c := range cases {
		got, err := allocateSettlement(c.gross, c.amounts)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("allocate(%d, %v) = %v, %v, want %v", c.gross, c.amounts, got, err, c.want)
		}
	}
}

func TestAllocationSumsToTheGrossAndStaysWithinOneOfTheProportionalShare(t *testing.T) {
	for seed := uint64(1); seed <= 20; seed++ {
		rng := rand.New(rand.NewPCG(seed, seed*7919)) //nolint:gosec
		for round := 0; round < 200; round++ {
			n := 1 + rng.IntN(8)
			amounts := make([]int64, n)
			var total int64
			for i := range amounts {
				amounts[i] = 1 + rng.Int64N(1_000_000)
				total += amounts[i]
			}
			gross := rng.Int64N(total * 2)
			got, err := allocateSettlement(gross, amounts)
			if err != nil {
				t.Fatal(err)
			}
			var sum int64
			for i, g := range got {
				sum += g
				exact := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(gross), big.NewInt(amounts[i])), big.NewInt(total))
				floor := new(big.Int).Quo(exact.Num(), exact.Denom()).Int64()
				if g != floor && g != floor+1 {
					t.Fatalf("seed %d: share %d of %d (amounts %v, gross %d) is %d, floor %d", seed, i, n, amounts, gross, g, floor)
				}
			}
			if sum != gross {
				t.Fatalf("seed %d: amounts %v gross %d allocated %v sum %d", seed, amounts, gross, got, sum)
			}
		}
	}
}

func TestAllocationDoesNotOverflowOnLargeAmounts(t *testing.T) {
	got, err := allocateSettlement(1<<62, []int64{1 << 61, 1 << 61})
	if err != nil || got[0] != 1<<61 || got[1] != 1<<61 {
		t.Fatalf("allocation = %v, %v", got, err)
	}
}

func TestAllocationRefusesInputsThatCannotBeSplit(t *testing.T) {
	for name, c := range map[string]struct {
		gross   int64
		amounts []int64
	}{
		"no orders":        {10, nil},
		"negative gross":   {-1, []int64{1}},
		"all zero weights": {10, []int64{0, 0}},
		"negative amount":  {10, []int64{-1, 2}},
	} {
		if _, err := allocateSettlement(c.gross, c.amounts); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}

func TestNetAllocatedByGrossSharesNeverExceedsTheGrossShare(t *testing.T) {
	for seed := uint64(1); seed <= 20; seed++ {
		rng := rand.New(rand.NewPCG(seed, seed*104729)) //nolint:gosec
		for round := 0; round < 300; round++ {
			n := 1 + rng.IntN(6)
			amounts := make([]int64, n)
			var total int64
			for i := range amounts {
				amounts[i] = 1 + rng.Int64N(1000)
				total += amounts[i]
			}
			gross := rng.Int64N(total * 2)
			net := rng.Int64N(gross + 1)
			shares, err := allocateSettlement(gross, amounts)
			if err != nil {
				t.Fatal(err)
			}
			nets := make([]int64, n)
			if net > 0 {
				if nets, err = allocateSettlement(net, shares); err != nil {
					t.Fatal(err)
				}
			}
			var sum int64
			for i := range nets {
				sum += nets[i]
				if nets[i] > shares[i] {
					t.Fatalf("seed %d: net share %d exceeds gross share %d (amounts %v gross %d net %d)", seed, nets[i], shares[i], amounts, gross, net)
				}
			}
			if sum != net {
				t.Fatalf("seed %d: net shares %v sum %d, want %d", seed, nets, sum, net)
			}
		}
	}
}
