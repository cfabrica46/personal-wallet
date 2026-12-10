// Package money implements exact monetary arithmetic in integer minor units
// with explicit currencies (spec I1). No floating point is ever used for
// stored amounts; derived rates are display-only values.
package money

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Currency is an ISO-4217 style code supported by the application.
type Currency string

const (
	PEN Currency = "PEN"
	USD Currency = "USD"
)

// currencyInfo describes a supported currency. Exponent is the number of
// minor-unit decimal digits.
type currencyInfo struct {
	Exponent int
	Symbol   string
}

var currencies = map[Currency]currencyInfo{
	PEN: {Exponent: 2, Symbol: "S/"},
	USD: {Exponent: 2, Symbol: "$"},
}

// Supported reports whether c is a supported currency.
func Supported(c Currency) bool {
	_, ok := currencies[c]
	return ok
}

// SupportedCurrencies returns the list of supported currency codes.
func SupportedCurrencies() []Currency { return []Currency{PEN, USD} }

// ErrCurrencyMismatch is returned when amounts of different currencies are combined.
type ErrCurrencyMismatch struct{ A, B Currency }

func (e ErrCurrencyMismatch) Error() string {
	return fmt.Sprintf("currency mismatch: %s vs %s", e.A, e.B)
}

// Amount is an exact monetary amount: integer minor units plus currency.
type Amount struct {
	Units    int64    `json:"units"`
	Currency Currency `json:"currency"`
}

// New builds an Amount after validating the currency.
func New(units int64, c Currency) (Amount, error) {
	if !Supported(c) {
		return Amount{}, fmt.Errorf("unsupported currency %q", c)
	}
	return Amount{Units: units, Currency: c}, nil
}

// Add returns a+b, rejecting currency mixing.
func (a Amount) Add(b Amount) (Amount, error) {
	if a.Currency != b.Currency {
		return Amount{}, ErrCurrencyMismatch{a.Currency, b.Currency}
	}
	if (b.Units > 0 && a.Units > math.MaxInt64-b.Units) || (b.Units < 0 && a.Units < math.MinInt64-b.Units) {
		return Amount{}, fmt.Errorf("money overflow")
	}
	return Amount{Units: a.Units + b.Units, Currency: a.Currency}, nil
}

// Sub returns a-b, rejecting currency mixing.
func (a Amount) Sub(b Amount) (Amount, error) {
	if a.Currency != b.Currency {
		return Amount{}, ErrCurrencyMismatch{a.Currency, b.Currency}
	}
	if (b.Units < 0 && a.Units > math.MaxInt64+b.Units) || (b.Units > 0 && a.Units < math.MinInt64+b.Units) {
		return Amount{}, fmt.Errorf("money overflow")
	}
	return Amount{Units: a.Units - b.Units, Currency: a.Currency}, nil
}

// Neg returns the negated amount.
func (a Amount) Neg() Amount { return Amount{Units: -a.Units, Currency: a.Currency} }

// IsPositive reports Units > 0.
func (a Amount) IsPositive() bool { return a.Units > 0 }

// PercentFloor accepts nonnegative supported money and 0..10000 basis points.
// Multiplication is exact; the bounded result fits the input's int64 range.
func (a Amount) PercentFloor(basisPoints int64) (Amount, error) {
	if !Supported(a.Currency) || a.Units < 0 || basisPoints < 0 || basisPoints > 10000 {
		return Amount{}, fmt.Errorf("invalid percentage operands")
	}
	num := big.NewInt(a.Units)
	num.Mul(num, big.NewInt(basisPoints))
	num.Quo(num, big.NewInt(10000))
	return Amount{Units: num.Int64(), Currency: a.Currency}, nil
}

// Format renders the amount with thousands separators and the currency's
// minor-unit digits, e.g. 250000 PEN -> "2,500.00".
func (a Amount) Format() string {
	info := currencies[a.Currency]
	neg := a.Units < 0
	u := uint64(a.Units)
	if neg {
		u = uint64(-(a.Units + 1)) + 1
	}
	pow := uint64(1)
	for i := 0; i < info.Exponent; i++ {
		pow *= 10
	}
	whole, frac := u/pow, u%pow
	ws := fmt.Sprintf("%d", whole)
	var parts []string
	for len(ws) > 3 {
		parts = append([]string{ws[len(ws)-3:]}, parts...)
		ws = ws[:len(ws)-3]
	}
	parts = append([]string{ws}, parts...)
	s := strings.Join(parts, ",")
	if info.Exponent > 0 {
		s = fmt.Sprintf("%s.%0*d", s, info.Exponent, frac)
	}
	if neg {
		s = "-" + s
	}
	return s
}

// String implements fmt.Stringer, e.g. "2,500.00 PEN".
func (a Amount) String() string { return a.Format() + " " + string(a.Currency) }

var decimalRe = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
var groupedRe = regexp.MustCompile(`^-?[0-9]{1,3}(,[0-9]{3})+(\.[0-9]+)?$`)

// Parse converts a decimal string such as "2500.00" or "-180.5" into minor
// units for the given currency. It rejects more decimal digits than the
// currency supports: user input must be exact, never silently rounded.
func Parse(s string, c Currency) (Amount, error) {
	info, ok := currencies[c]
	if !ok {
		return Amount{}, fmt.Errorf("unsupported currency %q", c)
	}
	s = strings.TrimSpace(s)
	if strings.Contains(s, ",") && !groupedRe.MatchString(s) {
		return Amount{}, fmt.Errorf("invalid amount grouping")
	}
	s = strings.ReplaceAll(s, ",", "")
	if !decimalRe.MatchString(s) {
		return Amount{}, fmt.Errorf("invalid amount %q", s)
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > info.Exponent {
		return Amount{}, fmt.Errorf("amount %q has more than %d decimal places", s, info.Exponent)
	}
	for len(frac) < info.Exponent {
		frac += "0"
	}
	digits := whole + frac
	if neg {
		digits = "-" + digits
	}
	units, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return Amount{}, fmt.Errorf("invalid amount %q", s)
	}
	return Amount{Units: units, Currency: c}, nil
}

// Rate computes dst/src as a display string with 4 decimal places using
// half-even rounding on exact rational arithmetic (spec I5). Returns "" when
// src is zero.
func Rate(dstUnits, srcUnits int64) string {
	if srcUnits == 0 {
		return ""
	}
	r := new(big.Rat).SetFrac(big.NewInt(dstUnits), big.NewInt(srcUnits))
	// FloatString rounds half-up on exact rationals; compute half-even manually.
	scaled := new(big.Rat).Mul(r, big.NewRat(10000, 1))
	floor := new(big.Int).Quo(scaled.Num(), scaled.Denom())
	rem := new(big.Rat).Sub(scaled, new(big.Rat).SetInt(floor))
	half := big.NewRat(1, 2)
	switch rem.Cmp(half) {
	case 1:
		floor.Add(floor, big.NewInt(1))
	case 0:
		if floor.Bit(0) == 1 { // odd -> round to even
			floor.Add(floor, big.NewInt(1))
		}
	}
	q := new(big.Rat).SetFrac(floor, big.NewInt(10000))
	return q.FloatString(4)
}
