package money

import (
	"math"
	"testing"
)

func TestCheckedArithmeticBoundaries(t *testing.T) {
	if _, err := (Amount{math.MaxInt64, PEN}).Add(Amount{1, PEN}); err == nil {
		t.Fatal("overflow accepted")
	}
	if _, err := (Amount{math.MinInt64, PEN}).Sub(Amount{1, PEN}); err == nil {
		t.Fatal("underflow accepted")
	}
	if got := (Amount{math.MinInt64, PEN}).Format(); got != "-92,233,720,368,547,758.08" {
		t.Fatal(got)
	}
}

func TestParseExtremeAndGrouping(t *testing.T) {
	for _, s := range []string{"1,2", "25,00.00", "92233720368547758.08", "-92233720368547758.09"} {
		if _, err := Parse(s, PEN); err == nil {
			t.Fatalf("accepted %s", s)
		}
	}
	a, err := Parse("-92233720368547758.08", USD)
	if err != nil || a.Units != math.MinInt64 {
		t.Fatalf("%+v %v", a, err)
	}
}
