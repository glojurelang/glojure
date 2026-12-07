package lang

import (
	"math"
	"testing"
)

func TestModInt64MatchesClojureMod(t *testing.T) {
	cases := []struct{ num, div, want int64 }{
		{7, 3, 1},
		{-7, 3, 2},
		{7, -3, -2},
		{-7, -3, -1},
		{6, 3, 0},
		{-6, 3, 0},
		{0, 5, 0},
		{math.MinInt64, -1, 0},
		{math.MinInt64, 2, 0},
		{math.MaxInt64, math.MinInt64, math.MinInt64 + math.MaxInt64},
	}
	for _, c := range cases {
		if got := ModInt64(c.num, c.div); got != c.want {
			t.Errorf("ModInt64(%d, %d) = %d, want %d",
				c.num, c.div, got, c.want)
		}
	}

	defer func() {
		if _, ok := recover().(*ArithmeticError); !ok {
			t.Fatal("ModInt64 by zero did not raise an ArithmeticError")
		}
	}()
	ModInt64(1, 0)
}
