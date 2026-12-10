package money

import "testing"

func TestAddRejectsCurrencyMixing(t *testing.T) {
	a := Amount{Units: 100, Currency: PEN}
	b := Amount{Units: 100, Currency: USD}
	if _, err := a.Add(b); err == nil {
		t.Fatal("expected currency mismatch error (I1)")
	}
	if _, err := a.Sub(b); err == nil {
		t.Fatal("expected currency mismatch error (I1)")
	}
}

func TestExactArithmetic(t *testing.T) {
	a := Amount{Units: 250000, Currency: PEN} // 2,500.00
	b := Amount{Units: 18050, Currency: PEN}  // 180.50
	got, err := a.Sub(b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Units != 231950 { // 2,319.50 — AC2
		t.Fatalf("got %d, want 231950", got.Units)
	}
}

func TestParse(t *testing.T) {
	cases := []struct {
		in    string
		cur   Currency
		units int64
		ok    bool
	}{
		{"2500.00", PEN, 250000, true},
		{"2,500.00", PEN, 250000, true},
		{"-180.5", PEN, -18050, true},
		{"0.01", USD, 1, true},
		{"100", USD, 10000, true},
		{"1.999", PEN, 0, false}, // too many decimals: never silently round
		{"abc", PEN, 0, false},
		{"1.2.3", PEN, 0, false},
		{"", PEN, 0, false},
		{"10", "XXX", 0, false}, // unsupported currency
	}
	for _, c := range cases {
		got, err := Parse(c.in, c.cur)
		if c.ok != (err == nil) {
			t.Fatalf("Parse(%q,%s) err=%v, want ok=%v", c.in, c.cur, err, c.ok)
		}
		if c.ok && got.Units != c.units {
			t.Fatalf("Parse(%q)=%d, want %d", c.in, got.Units, c.units)
		}
	}
}

func TestFormat(t *testing.T) {
	cases := []struct {
		units int64
		cur   Currency
		want  string
	}{
		{250000, PEN, "2,500.00"},
		{-18050, PEN, "-180.50"},
		{1, USD, "0.01"},
		{123456789, USD, "1,234,567.89"},
		{0, PEN, "0.00"},
	}
	for _, c := range cases {
		if got := (Amount{c.units, c.cur}).Format(); got != c.want {
			t.Fatalf("Format(%d %s)=%q, want %q", c.units, c.cur, got, c.want)
		}
	}
}

// AC4: conversion 200.00 USD -> 740.00 PEN, fee 2.00 USD.
// Transaction rate = 740/200 = 3.7000; all-in = 740/202 ≈ 3.6634 PEN/USD.
func TestDerivedRatesAC4(t *testing.T) {
	if got := Rate(74000, 20000); got != "3.7000" {
		t.Fatalf("tx rate=%q, want 3.7000", got)
	}
	if got := Rate(74000, 20200); got != "3.6634" {
		t.Fatalf("all-in rate=%q, want 3.6634", got)
	}
}

func TestRateHalfEven(t *testing.T) {
	// 0.00005 exactly between 0.0000 and 0.0001 -> rounds to even (0.0000).
	if got := Rate(5, 100000); got != "0.0000" {
		t.Fatalf("got %q, want 0.0000 (half-even)", got)
	}
	// 0.00015 -> ties to 0.0002 (even).
	if got := Rate(15, 100000); got != "0.0002" {
		t.Fatalf("got %q, want 0.0002 (half-even)", got)
	}
	if got := Rate(100, 0); got != "" {
		t.Fatalf("rate with zero src must be empty, got %q", got)
	}
}

func TestPercentFloor(t *testing.T) {
	a := Amount{Units: 100001, Currency: PEN} // 1,000.01
	// 33.33% of 1,000.01 = 333.303333 -> floor 333.30
	if got, err := a.PercentFloor(3333); err != nil || got.Units != 33330 {
		t.Fatalf("got %d, want 33330", got.Units)
	}
	// 100% identity
	if got, err := a.PercentFloor(10000); err != nil || got.Units != 100001 {
		t.Fatalf("got %d, want 100001", got.Units)
	}
	// 0%
	if got, err := a.PercentFloor(0); err != nil || got.Units != 0 {
		t.Fatalf("got %d, want 0", got.Units)
	}
}

func TestPercentFloorRejectsUnsupportedOperands(t *testing.T) {
	for _, tc := range []struct {
		a  Amount
		bp int64
	}{
		{Amount{Units: -1, Currency: PEN}, 1},
		{Amount{Units: 1, Currency: PEN}, -1},
		{Amount{Units: 1, Currency: PEN}, 10001},
		{Amount{Units: 1, Currency: "EUR"}, 100},
	} {
		if _, err := tc.a.PercentFloor(tc.bp); err == nil {
			t.Fatal("accepted invalid operands", tc)
		}
	}
	if got, err := (Amount{Units: 9223372036854775807, Currency: USD}).PercentFloor(9999); err != nil || got.Units != 9222449699651090329 {
		t.Fatal(got, err)
	}
}
