package ledger_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"personal-wallet/server/internal/ledger"
	"personal-wallet/server/internal/money"
)

func TestBackendConversionAndCorrectiveReporting(t *testing.T) {
	s := service(t, ":memory:")
	if _, err := s.ConfigureTimezone("UTC"); err != nil {
		t.Fatal(err)
	}
	usd := transferAccount(t, s, "USD", "100000", "USD")
	pen := transferAccount(t, s, "PEN", "0", "PEN")
	in := ledger.ConversionInput{SourceAccountID: usd, DestinationAccountID: pen, SourceCurrency: "USD", DestinationCurrency: "PEN", SourceAmountMinor: "20000", DestinationAmountMinor: "74000", SourceFeeMinor: "200", EffectiveDate: "2026-01-02"}
	converted, err := s.Convert(in, "conversion")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{usd: "79800", pen: "74000"} {
		a, err := s.Account(id)
		if err != nil || a.BalanceMinor != want {
			t.Fatal(a, err)
		}
	}
	history, err := s.GlobalEvents(ledger.EventFilter{Kind: "conversion"})
	if err != nil || len(history) != 1 || len(history[0].Legs) != 3 || history[0].TransactionRate != "3.7000" || history[0].EffectiveRate != "3.6634" {
		t.Fatal(history, err)
	}
	_, err = s.Reverse(converted.EventID, ledger.CorrectionInput{Reason: "Registro equivocado", EffectiveDate: "2026-02-01"}, "reverse")
	if err != nil {
		t.Fatal(err)
	}
	report, err := s.Reports(ledger.EventFilter{From: "2026-02-01", To: "2026-02-28"})
	if err != nil || report.Currencies[1].BalanceMinor != "100000" || report.Currencies[1].CorrectiveFeeMinor != "-200" || report.Currencies[0].IncomeMinor != "0" {
		t.Fatal(report, err)
	}
	report, err = s.Reports(ledger.EventFilter{From: "2026-01-01", To: "2026-01-31"})
	if err != nil || report.Currencies[1].FeeMinor != "200" || report.Currencies[1].BalanceMinor != "79800" || report.Currencies[0].BalanceMinor != "74000" || report.Currencies[0].IncomeMinor != "0" {
		t.Fatal(report, err)
	}
}

func TestBackendTransferReversalPreservesFullyAllocatedWealth(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "10000")
	b := transferAccount(t, s, "B", "0", "PEN")
	f, err := s.CreateFund(ledger.FundInput{Name: "Reserva", Currency: "PEN", Purpose: "saving"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Allocate(ledger.AllocationInput{Destination: f, Currency: "PEN", Amount: "10000", Date: "2026-01-01"}, "allocate"); err != nil {
		t.Fatal(err)
	}
	e, err := s.Transfer(transfer(a, b, "10000"), "transfer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reverse(e.EventID, correction("2026-01-03"), "reverse"); err != nil {
		t.Fatal(err)
	}
	balanceIs(t, s, a, "10000")
	balanceIs(t, s, b, "0")
	w, err := s.Wallet("PEN")
	if err != nil || w.Physical != "10000" || w.Available != "0" {
		t.Fatal(w, err)
	}
	countIs(t, s, `SELECT COUNT(*) FROM allocation_entries`, 0)
}

func TestBackendConcurrentConversionAndIdenticalRetry(t *testing.T) {
	for _, sameKey := range []bool{false, true} {
		t.Run(fmt.Sprint(sameKey), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "synthetic.db")
			s := service(t, path)
			a := movementAccount(t, s, "101")
			b := transferAccount(t, s, "USD", "0", "USD")
			s2 := service(t, path)
			start := make(chan struct{})
			type outcome struct {
				r   ledger.RecordedMovement
				err error
			}
			results := make(chan outcome, 2)
			for i, handle := range []*ledger.Service{s, s2} {
				go func(i int, handle *ledger.Service) {
					<-start
					key := fmt.Sprintf("convert-%d", i)
					if sameKey {
						key = "convert"
					}
					r, err := handle.Convert(conversion(a, b), key)
					results <- outcome{r, err}
				}(i, handle)
			}
			close(start)
			one, two := <-results, <-results
			if sameKey {
				if one.err != nil || two.err != nil || one.r != two.r {
					t.Fatal(one, two)
				}
			} else {
				if one.err == nil && two.err == nil || one.err != nil && two.err != nil {
					t.Fatal(one, two)
				}
				if one.err != nil {
					requireProblem(t, one.err, "negative_close")
				}
				if two.err != nil {
					requireProblem(t, two.err, "negative_close")
				}
			}
			balanceIs(t, s, a, "0")
			balanceIs(t, s, b, "30")
			countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='conversion'`, 1)
		})
	}
}

func TestBackendMetadataAndAdjustmentReplayAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.db")
	s := service(t, path)
	a := movementAccount(t, s, "0")
	h, err := s.Events(a)
	if err != nil {
		t.Fatal(err)
	}
	adjust := ledger.OpeningAdjustmentInput{CorrectionInput: correction("2026-01-02"), Currency: "PEN", DeltaMinor: "100"}
	ar, err := s.AdjustOpening(h[0].ID, adjust, "adjust")
	if err != nil {
		t.Fatal(err)
	}
	meta := ledger.AccountUpdate{Name: "Cuenta renombrada", Kind: "other", Liquidity: "reserved"}
	version, err := s.UpdateAccount(a, meta, "edit")
	if err != nil {
		t.Fatal(err)
	}
	adjust.DeltaMinor = "-100"
	if _, err := s.AdjustOpening(h[0].ID, adjust, "empty"); err != nil {
		t.Fatal(err)
	}
	archived, err := s.ArchiveAccount(a, "archive")
	if err != nil {
		t.Fatal(err)
	}
	s.DB.Close()
	s = service(t, path)
	if v, err := s.UpdateAccount(a, meta, "edit"); err != nil || v != version {
		t.Fatal(v, err)
	}
	if v, err := s.ArchiveAccount(a, "archive"); err != nil || v != archived {
		t.Fatal(v, err)
	}
	adjust.DeltaMinor = "100"
	if v, err := s.AdjustOpening(h[0].ID, adjust, "adjust"); err != nil || v != ar {
		t.Fatal(v, err)
	}
	meta.Name = "Changed"
	_, err = s.UpdateAccount(a, meta, "edit")
	requireProblem(t, err, "idempotency_conflict")
	countIs(t, s, `SELECT COUNT(*) FROM account_metadata_versions`, 2)
	countIs(t, s, `SELECT COUNT(*) FROM opening_adjustments`, 2)
}

func conversion(from, to string) ledger.ConversionInput {
	return ledger.ConversionInput{SourceAccountID: from, DestinationAccountID: to, SourceCurrency: "PEN", DestinationCurrency: "USD", SourceAmountMinor: "100", DestinationAmountMinor: "30", SourceFeeMinor: "1", EffectiveDate: "2026-01-02"}
}
func correction(date string) ledger.CorrectionInput {
	return ledger.CorrectionInput{Reason: "Corrección sintética", EffectiveDate: date}
}
func balanceIs(t *testing.T, s *ledger.Service, id, want string) {
	t.Helper()
	a, err := s.Account(id)
	if err != nil || a.BalanceMinor != want {
		t.Fatalf("balance %+v want %s: %v", a, want, err)
	}
}
func countIs(t *testing.T, s *ledger.Service, query string, want int) {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(query).Scan(&n); err != nil || n != want {
		t.Fatalf("%s => %d want %d: %v", query, n, want, err)
	}
}

func TestBackendConversionValidationAndCoverage(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "10000")
	b := transferAccount(t, s, "USD", "0", "USD")
	in := conversion(a, b)
	for _, tc := range []struct {
		name, code string
		change     func(*ledger.ConversionInput)
	}{
		{"same", "currency_mismatch", func(in *ledger.ConversionInput) { in.DestinationAccountID = a; in.DestinationCurrency = "PEN" }},
		{"missing", "account_not_found", func(in *ledger.ConversionInput) { in.DestinationAccountID = "missing" }},
		{"currency", "currency_mismatch", func(in *ledger.ConversionInput) { in.SourceCurrency = "EUR" }},
		{"srczero", "invalid_amount", func(in *ledger.ConversionInput) { in.SourceAmountMinor = "0" }},
		{"dstzero", "invalid_amount", func(in *ledger.ConversionInput) { in.DestinationAmountMinor = "0" }},
		{"feeempty", "invalid_amount", func(in *ledger.ConversionInput) { in.SourceFeeMinor = "" }},
		{"feenegative", "invalid_amount", func(in *ledger.ConversionInput) { in.SourceFeeMinor = "-1" }},
		{"feefraction", "invalid_amount", func(in *ledger.ConversionInput) { in.SourceFeeMinor = "0.1" }},
		{"feecanonical", "invalid_amount", func(in *ledger.ConversionInput) { in.SourceFeeMinor = "00" }},
		{"overflow", "invalid_amount", func(in *ledger.ConversionInput) {
			in.SourceAmountMinor = "9223372036854775807"
			in.SourceFeeMinor = "1"
		}},
		{"dstoverflow", "invalid_amount", func(in *ledger.ConversionInput) { in.DestinationAmountMinor = "9223372036854775808" }},
		{"before", "invalid_date", func(in *ledger.ConversionInput) { in.EffectiveDate = "2025-12-31" }},
		{"future", "invalid_date", func(in *ledger.ConversionInput) { in.EffectiveDate = "2026-12-04" }},
		{"insufficientfee", "negative_close", func(in *ledger.ConversionInput) { in.SourceAmountMinor = "10000" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := in
			tc.change(&bad)
			_, err := s.Convert(bad, tc.name)
			requireProblem(t, err, tc.code)
		})
	}
	f, err := s.CreateFund(ledger.FundInput{Name: "Protegido", Currency: "PEN", Purpose: "saving"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Allocate(ledger.AllocationInput{Destination: f, Currency: "PEN", Amount: "10000", Date: "2026-01-01"}, "allocate"); err != nil {
		t.Fatal(err)
	}
	_, err = s.Convert(in, "assigned")
	requireProblem(t, err, "insufficient_unassigned")
	countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='conversion'`, 0)
	if _, err := s.Allocate(ledger.AllocationInput{Source: f, Currency: "PEN", Amount: "101", Date: "2026-01-02"}, "release"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Convert(in, "assigned"); err != nil {
		t.Fatal(err)
	}
	balanceIs(t, s, a, "9899")
	balanceIs(t, s, b, "30")
}

func TestBackendConversionBoundaryDatesRatesAndCloses(t *testing.T) {
	t.Run("fee exactly exhausts and zero fee", func(t *testing.T) {
		s := service(t, ":memory:")
		a := movementAccount(t, s, "101")
		b := transferAccount(t, s, "USD", "0", "USD")
		in := conversion(a, b)
		r, err := s.Convert(in, "convert")
		if err != nil {
			t.Fatal(err)
		}
		balanceIs(t, s, a, "0")
		events, err := s.Events(a)
		if err != nil || len(events) != 2 || events[1].AmountMinor != "-101" || len(events[1].Legs) != 3 {
			t.Fatal(events, err)
		}
		if _, err := s.Reverse(r.EventID, correction("2026-01-03"), "reverse"); err != nil {
			t.Fatal(err)
		}
		in.SourceAmountMinor = "101"
		in.SourceFeeMinor = "0"
		in.EffectiveDate = "2026-01-03"
		r, err = s.Convert(in, "zero")
		if err != nil {
			t.Fatal(err)
		}
		detail, err := s.EventDetail(r.EventID)
		if err != nil || len(detail.Legs) != 2 || detail.TransactionRate != detail.EffectiveRate {
			t.Fatal(detail, err)
		}
	})
	t.Run("both openings and Lima boundary", func(t *testing.T) {
		s := service(t, ":memory:")
		if _, err := s.ConfigureTimezone("America/Lima"); err != nil {
			t.Fatal(err)
		}
		a := transferAccount(t, s, "PEN", "101", "PEN")
		other := request()
		other.Name = "USD"
		other.Currency = "USD"
		other.Opening.AmountMinor = "0"
		other.Opening.EffectiveDate = "2026-01-03"
		b, err := s.CreateAccount(other, "usd")
		if err != nil {
			t.Fatal(err)
		}
		in := conversion(a, b.AccountID)
		_, err = s.Convert(in, "before-dst")
		requireProblem(t, err, "invalid_date")
		in.EffectiveDate = "2026-12-03" // Clock is Dec 3 UTC, still Dec 2 in Lima.
		_, err = s.Convert(in, "lima")
		requireProblem(t, err, "invalid_date")
		in.EffectiveDate = "2026-12-02"
		if _, err := s.Convert(in, "lima-valid"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("destination later overflow", func(t *testing.T) {
		s := service(t, ":memory:")
		a := movementAccount(t, s, "101")
		b := transferAccount(t, s, "USD", "0", "USD")
		later := movement("income", "9223372036854775807", "2026-01-03")
		later.Currency = "USD"
		if _, err := s.RecordMovement(b, later, "later"); err != nil {
			t.Fatal(err)
		}
		in := conversion(a, b)
		_, err := s.Convert(in, "overflow")
		requireProblem(t, err, "balance_overflow")
		balanceIs(t, s, a, "101")
	})
	t.Run("source later close", func(t *testing.T) {
		s := service(t, ":memory:")
		a := movementAccount(t, s, "10000")
		b := transferAccount(t, s, "USD", "0", "USD")
		if _, err := s.RecordMovement(a, movement("expense", "10000", "2026-01-03"), "spent"); err != nil {
			t.Fatal(err)
		}
		_, err := s.Convert(conversion(a, b), "convert")
		p := requireProblem(t, err, "negative_close")
		if !strings.Contains(p.Message, "2026-01-03") {
			t.Fatal(p)
		}
	})
	for _, tc := range []struct{ src, dst, want string }{{"32", "1", "0.0312"}, {"32", "3", "0.0938"}, {"3", "1", "0.3333"}, {"1", "9223372036854775807", "9223372036854775807.0000"}} {
		t.Run("rate-"+tc.src+"-"+tc.dst, func(t *testing.T) {
			s := service(t, ":memory:")
			a := movementAccount(t, s, tc.src)
			b := transferAccount(t, s, "USD", "0", "USD")
			in := conversion(a, b)
			in.SourceAmountMinor = tc.src
			in.DestinationAmountMinor = tc.dst
			in.SourceFeeMinor = "0"
			r, err := s.Convert(in, "convert")
			if err != nil {
				t.Fatal(err)
			}
			e, err := s.EventDetail(r.EventID)
			if err != nil || e.TransactionRate != tc.want {
				t.Fatal(e, err)
			}
		})
	}
}

func TestBackendReversalMirrorsLegacyAllocationAndRejectsNegativeFund(t *testing.T) {
	for _, released := range []bool{false, true} {
		t.Run(fmt.Sprint(released), func(t *testing.T) {
			s := service(t, ":memory:")
			a := movementAccount(t, s, "0")
			e, err := s.RecordMovement(a, movement("income", "100", "2026-01-02"), "income")
			if err != nil {
				t.Fatal(err)
			}
			f, err := s.CreateFund(ledger.FundInput{Name: "Ahorro", Currency: "PEN", Purpose: "saving"}, "fund")
			if err != nil {
				t.Fatal(err)
			}
			// Synthetic imported history; runtime income distribution is not enabled.
			if _, err := s.DB.Exec(`INSERT INTO allocation_entries(id,fund_id,account_id,amount,kind,event_id,occurred_at,created_at) VALUES('legacy',?,?,100,'income_distribution',?,'2026-01-02','2026-01-02')`, f, a, e.EventID); err != nil {
				t.Fatal(err)
			}
			if released {
				if _, err := s.Allocate(ledger.AllocationInput{Source: f, Currency: "PEN", Amount: "100", Date: "2026-01-03"}, "release"); err != nil {
					t.Fatal(err)
				}
			}
			_, err = s.Reverse(e.EventID, correction("2026-01-03"), "reverse")
			if released {
				requireProblem(t, err, "insufficient_fund")
				balanceIs(t, s, a, "100")
				countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='reversal'`, 0)
			} else {
				if err != nil {
					t.Fatal(err)
				}
				balanceIs(t, s, a, "0")
				w, err := s.Wallet("PEN")
				if err != nil || w.Available != "0" {
					t.Fatal(w, err)
				}
				for _, fund := range w.Funds {
					if fund.Balance != "0" {
						t.Fatal(fund)
					}
				}
			}
		})
	}
}

func TestBackendCorrectionPeriodsCategoriesAndFilters(t *testing.T) {
	for _, reverseDate := range []string{"2026-01-03", "2026-02-01"} {
		t.Run(reverseDate, func(t *testing.T) {
			s := service(t, ":memory:")
			a := movementAccount(t, s, "250000")
			c, err := s.CreateCategory(ledger.CategoryInput{Name: "Alimentos", Kind: "expense"}, "category")
			if err != nil {
				t.Fatal(err)
			}
			in := movement("expense", "10000", "2026-01-03")
			in.CategoryID = c
			e, err := s.RecordMovement(a, in, "expense")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.UpdateCategory(c, ledger.CategoryUpdate{Name: "Comida", Archived: true}, "archive-category"); err != nil {
				t.Fatal(err)
			}
			r, err := s.Reverse(e.EventID, correction(reverseDate), "reverse")
			if err != nil {
				t.Fatal(err)
			}
			balanceIs(t, s, a, "250000")
			for _, tc := range []struct{ month, want string }{{"2026-01", "10000"}, {"2026-02", "-10000"}} {
				if reverseDate == "2026-01-03" {
					tc.want = "0"
				}
				budget, err := s.MonthlyBudgets("PEN", tc.month)
				if err != nil || budget.Rows[0].ConsumedMinor != tc.want {
					t.Fatal(budget, err)
				}
				report, err := s.Reports(ledger.EventFilter{AccountID: a, CategoryID: c, From: tc.month + "-01", To: tc.month + "-28"})
				if err != nil || report.Currencies[0].NetExpenseMinor != tc.want {
					t.Fatal(report, err)
				}
			}
			history, err := s.GlobalEvents(ledger.EventFilter{AccountID: a, Kind: "reversal", CategoryID: c, From: reverseDate, To: reverseDate})
			if err != nil || len(history) != 1 || history[0].ID != r.EventID || history[0].ReversesEventID != e.EventID || history[0].CategoryName != "Comida" {
				t.Fatal(history, err)
			}
			original, err := s.EventDetail(e.EventID)
			if err != nil || original.ReversedByEventID != r.EventID {
				t.Fatal(original, err)
			}
			_, err = s.Reverse(e.EventID, correction(reverseDate), "second")
			requireProblem(t, err, "already_reversed")
			_, err = s.Reverse(r.EventID, correction(reverseDate), "reverse-reverse")
			requireProblem(t, err, "ineligible_reversal")
			replayed, err := s.Reverse(e.EventID, correction(reverseDate), "reverse")
			if err != nil || replayed != r {
				t.Fatal(replayed, err)
			}
			_, err = s.Reverse(e.EventID, correction("2026-03-01"), "reverse")
			requireProblem(t, err, "idempotency_conflict")
		})
	}
}

func TestBackendReverseFundAndCycleAttribution(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "10000")
	s.Now = func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }
	first, err := s.StartCycle(ledger.CycleInput{Name: "Primero"}, "first")
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.CreateCategory(ledger.CategoryInput{Name: "Servicios", Kind: "expense"}, "cat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetCalendar(ledger.CalendarInput{WeekStart: day(1), WeekendStart: day(5), WeekendEnd: day(0)}, "calendar"); err != nil {
		t.Fatal(err)
	}
	f, err := s.CreateFund(ledger.FundInput{Name: "Fondo", Currency: "PEN", Purpose: "monthly"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Allocate(ledger.AllocationInput{Destination: f, Currency: "PEN", Amount: "10000", Date: "2026-03-01"}, "allocate"); err != nil {
		t.Fatal(err)
	}
	in := movement("expense", "4000", "2026-03-01")
	in.CategoryID, in.FundID = c, f
	e, err := s.RecordMovement(a, in, "expense")
	if err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Date(2026, 4, 3, 12, 0, 0, 0, time.UTC) }
	second, err := s.StartCycle(ledger.CycleInput{Name: "Segundo", PreviousID: first}, "second")
	if err != nil {
		t.Fatal(err)
	}
	reversal, err := s.Reverse(e.EventID, correction("2026-04-03"), "reverse")
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Wallet("PEN")
	if err != nil || w.Available != "0" || w.Physical != "10000" {
		t.Fatal(w, err)
	}
	for _, fund := range w.Funds {
		if fund.ID == f && fund.Balance != "4000" || fund.Purpose == "surplus" && fund.Balance != "6000" {
			t.Fatal(fund)
		}
	}
	for _, tc := range []struct{ cycle, want string }{{first, "4000"}, {second, "-4000"}} {
		for _, kind := range []string{"cycle", "weekly", "weekend"} {
			q := ledger.PeriodQuery{CycleID: tc.cycle, Currency: "PEN", Kind: kind, ReferenceDate: "2026-04-03"}
			if tc.cycle == first {
				q.ReferenceDate = "2026-03-01"
			}
			report, err := s.PeriodBudgets(q)
			if err != nil || report.CycleTotalMinor != tc.want || report.Rows[0].ConsumedMinor != tc.want {
				t.Fatal(report, err)
			}
		}
	}
	d, err := s.EventDetail(reversal.EventID)
	if err != nil || d.CycleID != second {
		t.Fatal(d, err)
	}
}

func TestBackendCorrectionFailuresAreAtomic(t *testing.T) {
	t.Run("date reason and later account close", func(t *testing.T) {
		s := service(t, ":memory:")
		a := movementAccount(t, s, "0")
		e, err := s.RecordMovement(a, movement("income", "100", "2026-01-02"), "income")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.RecordMovement(a, movement("expense", "100", "2026-01-03"), "spent"); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			in   ledger.CorrectionInput
			code string
		}{
			{ledger.CorrectionInput{Reason: "", EffectiveDate: "2026-01-02"}, "invalid_reason"},
			{ledger.CorrectionInput{Reason: strings.Repeat("a", 501), EffectiveDate: "2026-01-02"}, "invalid_reason"},
			{correction("2026-01-01"), "invalid_date"}, {correction("2026-12-04"), "invalid_date"},
			{correction("2026-02-30"), "invalid_date"}, {correction("2026-01-02"), "negative_close"},
		} {
			_, err := s.Reverse(e.EventID, tc.in, "invalid")
			requireProblem(t, err, tc.code)
		}
		countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='reversal'`, 0)
	})
	t.Run("income assigned", func(t *testing.T) {
		s := service(t, ":memory:")
		a := movementAccount(t, s, "0")
		e, err := s.RecordMovement(a, movement("income", "100", "2026-01-02"), "income")
		if err != nil {
			t.Fatal(err)
		}
		f, err := s.CreateFund(ledger.FundInput{Name: "Ahorro", Currency: "PEN", Purpose: "saving"}, "fund")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Allocate(ledger.AllocationInput{Destination: f, Currency: "PEN", Amount: "100", Date: "2026-01-02"}, "allocate"); err != nil {
			t.Fatal(err)
		}
		_, err = s.Reverse(e.EventID, correction("2026-01-02"), "reverse")
		requireProblem(t, err, "insufficient_unassigned")
		if _, err := s.Allocate(ledger.AllocationInput{Source: f, Currency: "PEN", Amount: "100", Date: "2026-01-02"}, "release"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Reverse(e.EventID, correction("2026-01-02"), "reverse"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("expense reversal cannot invalidate later physical overflow", func(t *testing.T) {
		s := service(t, ":memory:")
		a := movementAccount(t, s, "9223372036854775807")
		e, err := s.RecordMovement(a, movement("expense", "1", "2026-01-02"), "expense")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.RecordMovement(a, movement("income", "1", "2026-01-03"), "income"); err != nil {
			t.Fatal(err)
		}
		_, err = s.Reverse(e.EventID, correction("2026-01-02"), "reverse")
		requireProblem(t, err, "balance_overflow")
		countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='reversal'`, 0)
	})
	for _, target := range []string{"legs", "allocation_entries", "idempotent_requests", "plan_payment_reversals"} {
		t.Run("rollback-"+target, func(t *testing.T) {
			s := service(t, ":memory:")
			a := movementAccount(t, s, "10000")
			f, err := s.CreateFund(ledger.FundInput{Name: "Ahorro", Currency: "PEN", Purpose: "saving"}, "fund")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Allocate(ledger.AllocationInput{Destination: f, Currency: "PEN", Amount: "5000", Date: "2026-01-01"}, "allocate"); err != nil {
				t.Fatal(err)
			}
			in := movement("expense", "1000", "2026-01-02")
			in.FundID = f
			e, err := s.RecordMovement(a, in, "expense")
			if err != nil {
				t.Fatal(err)
			}
			planID, err := s.CreatePlan(ledger.PlanInput{Kind: "commitment", Currency: "PEN", Description: "Servicio", AmountMinor: "2000", Date: "2026-01-02"}, "plan")
			if err != nil {
				t.Fatal(err)
			}
			plans, err := s.Plans()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.PayPlan(planID, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: plans[0].VersionID}, EventID: e.EventID}, "link"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.DB.Exec(`CREATE TRIGGER injected BEFORE INSERT ON ` + target + ` BEGIN SELECT RAISE(ABORT,'injected'); END`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Reverse(e.EventID, correction("2026-01-02"), "reverse"); err == nil {
				t.Fatal("injected failure accepted")
			}
			balanceIs(t, s, a, "9000")
			countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='reversal'`, 0)
			countIs(t, s, `SELECT COUNT(*) FROM plan_payment_reversals`, 0)
			countIs(t, s, `SELECT COUNT(*) FROM plan_versions`, 2)
			countIs(t, s, `SELECT COUNT(*) FROM idempotent_requests WHERE request_key='reverse'`, 0)
			if _, err := s.DB.Exec(`DROP TRIGGER injected`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Reverse(e.EventID, correction("2026-01-02"), "reverse"); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, target := range []string{"legs", "idempotent_requests"} {
		t.Run("conversion-rollback-"+target, func(t *testing.T) {
			s := service(t, ":memory:")
			a := movementAccount(t, s, "101")
			b := transferAccount(t, s, "USD", "0", "USD")
			condition := ""
			if target == "legs" {
				condition = " WHEN NEW.role='destination'"
			} // fail after source persisted in transaction
			if _, err := s.DB.Exec(`CREATE TRIGGER injected BEFORE INSERT ON ` + target + condition + ` BEGIN SELECT RAISE(ABORT,'injected'); END`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Convert(conversion(a, b), "convert"); err == nil {
				t.Fatal("injection accepted")
			}
			countIs(t, s, `SELECT COUNT(*) FROM events WHERE kind='conversion'`, 0)
			balanceIs(t, s, a, "101")
			balanceIs(t, s, b, "0")
			if _, err := s.DB.Exec(`DROP TRIGGER injected`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Convert(conversion(a, b), "convert"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBackendPartialPlanCorrectionAndClosedGuards(t *testing.T) {
	for _, state := range []string{"partial", "completed", "cancelled"} {
		t.Run(state, func(t *testing.T) {
			s := service(t, ":memory:")
			a := movementAccount(t, s, "10000")
			total := "2000"
			if state == "completed" {
				total = "1000"
			}
			pid, err := s.CreatePlan(ledger.PlanInput{Kind: "commitment", Currency: "PEN", Description: "Servicio", AmountMinor: total, Date: "2026-01-02"}, "plan")
			if err != nil {
				t.Fatal(err)
			}
			in := movement("expense", "1000", "2026-01-02")
			if _, err := s.PayPlan(pid, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: pid}, AccountID: a, Movement: &in}, "pay"); err != nil {
				t.Fatal(err)
			}
			plans, err := s.Plans()
			if err != nil {
				t.Fatal(err)
			}
			p := plans[0]
			event := p.Payments[0].EventID
			if state == "cancelled" {
				if _, err := s.CancelPlan(pid, ledger.PlanVersionInput{VersionID: p.VersionID}, "cancel"); err != nil {
					t.Fatal(err)
				}
			}
			r, err := s.Reverse(event, correction("2026-01-03"), "reverse")
			if state != "partial" {
				requireProblem(t, err, "plan_closed")
				balanceIs(t, s, a, "9000")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			plans, err = s.Plans()
			if err != nil {
				t.Fatal(err)
			}
			p2 := plans[0]
			if p2.ExecutedMinor != "0" || p2.RemainingMinor != "2000" || p2.Status != "pending" || p2.VersionID == p.VersionID || p2.Payments[0].ReversalEventID != r.EventID || p2.Versions[len(p2.Versions)-1].Action != "correction" {
				t.Fatal(p2)
			}
			_, err = s.PayPlan(pid, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: p.VersionID}, AccountID: a, Movement: &in}, "stale")
			requireProblem(t, err, "stale_plan")
			_, err = s.PayPlan(pid, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: p2.VersionID}, EventID: event}, "relink")
			requireProblem(t, err, "event_reversed")
			if _, err := s.PayPlan(pid, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: p2.VersionID}, AccountID: a, Movement: &in}, "pay-again"); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("never-linked reversed expense", func(t *testing.T) {
		s := service(t, ":memory:")
		a := movementAccount(t, s, "100")
		e, err := s.RecordMovement(a, movement("expense", "50", "2026-01-02"), "expense")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Reverse(e.EventID, correction("2026-01-02"), "reverse"); err != nil {
			t.Fatal(err)
		}
		pid, err := s.CreatePlan(ledger.PlanInput{Kind: "commitment", Currency: "PEN", Description: "Servicio", AmountMinor: "100", Date: "2026-01-02"}, "plan")
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.PayPlan(pid, ledger.PlanPaymentInput{PlanVersionInput: ledger.PlanVersionInput{VersionID: pid}, EventID: e.EventID}, "link")
		requireProblem(t, err, "event_reversed")
	})
}

func TestBackendIncomeCategoriesAccountLifecycleAndCutoff(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "0")
	category, err := s.CreateCategory(ledger.CategoryInput{Name: "Salario", Kind: "income"}, "income-cat")
	if err != nil {
		t.Fatal(err)
	}
	in := movement("income", "100", "2026-01-02")
	in.CategoryID = category
	e, err := s.RecordMovement(a, in, "income")
	if err != nil {
		t.Fatal(err)
	}
	wrong := in
	wrong.Kind = "expense"
	_, err = s.RecordMovement(a, wrong, "wrong")
	requireProblem(t, err, "category_kind_mismatch")
	update := ledger.AccountUpdate{Name: "Caja renombrada", Kind: "savings", Liquidity: "reserved"}
	if _, err := s.UpdateAccount(a, update, "rename"); err != nil {
		t.Fatal(err)
	}
	versions, err := s.AccountVersions(a)
	if err != nil || len(versions) != 1 || versions[0].Name != update.Name {
		t.Fatal(versions, err)
	}
	_, err = s.ArchiveAccount(a, "archive-positive")
	requireProblem(t, err, "nonzero_balance")
	if _, err := s.Reverse(e.EventID, correction("2026-02-01"), "reverse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ArchiveAccount(a, "archive"); err != nil {
		t.Fatal(err)
	}
	balanceIs(t, s, a, "0")
	report, err := s.Reports(ledger.EventFilter{From: "2026-01-01", To: "2026-01-31", CategoryID: category})
	if err != nil || report.Currencies[0].BalanceMinor != "100" || report.Currencies[0].IncomeMinor != "100" || len(report.Accounts) != 1 || !report.Accounts[0].Archived {
		t.Fatal(report, err)
	}
	report, err = s.Reports(ledger.EventFilter{From: "2026-02-01", To: "2026-02-28", CategoryID: category})
	if err != nil || report.Currencies[0].BalanceMinor != "0" || report.Currencies[0].CorrectiveIncomeMinor != "-100" || report.Currencies[0].IncomeMinor != "0" {
		t.Fatal(report, err)
	}
	if _, err := s.UpdateCategory(category, ledger.CategoryUpdate{Name: "Nómina", Archived: true}, "archive-cat"); err != nil {
		t.Fatal(err)
	}
	history, err := s.GlobalEvents(ledger.EventFilter{CategoryID: category})
	if err != nil || len(history) != 2 || history[0].CategoryName != "Nómina" {
		t.Fatal(history, err)
	}
	_, err = s.RecordMovement(a, in, "archived-income")
	requireProblem(t, err, "account_archived")
	_, err = s.UpdateAccount(a, update, "archived-edit")
	requireProblem(t, err, "account_archived")
	_, err = s.AdjustOpening(history[0].ID, ledger.OpeningAdjustmentInput{CorrectionInput: correction("2026-02-01"), Currency: "PEN", DeltaMinor: "1"}, "wrong-opening")
	requireProblem(t, err, "invalid_opening")
	countIs(t, s, `SELECT COUNT(*) FROM events`, 3)
}

func TestBackendArchivePendingReferencesAndMetadataValidation(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "0")
	b := transferAccount(t, s, "Other", "0", "PEN")
	for _, in := range []ledger.AccountUpdate{{Name: "", Kind: "cash", Liquidity: "liquid"}, {Name: "Valid", Kind: "invalid", Liquidity: "liquid"}, {Name: "Valid", Kind: "cash", Liquidity: "invalid"}, {Name: "Other", Kind: "cash", Liquidity: "liquid"}} {
		if _, err := s.UpdateAccount(a, in, "bad"); err == nil {
			t.Fatal("invalid metadata accepted")
		}
	}
	pid, err := s.CreatePlan(ledger.PlanInput{Kind: "expected_income", Currency: "PEN", Description: "Cobro", AmountMinor: "100", Date: "2026-01-02", AccountID: a}, "plan")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ArchiveAccount(a, "archive")
	requireProblem(t, err, "pending_references")
	if _, err := s.CancelPlan(pid, ledger.PlanVersionInput{VersionID: pid}, "cancel"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ArchiveAccount(a, "archive"); err != nil {
		t.Fatal(err)
	}
	_, err = s.Transfer(transfer(b, a, "1"), "transfer")
	requireProblem(t, err, "account_archived")
	_, err = s.CreatePlan(ledger.PlanInput{Kind: "expected_income", Currency: "PEN", Description: "Cobro", AmountMinor: "100", Date: "2026-01-02", AccountID: a}, "new-plan")
	requireProblem(t, err, "invalid_account")
	history, err := s.Events(a)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.AdjustOpening(history[0].ID, ledger.OpeningAdjustmentInput{CorrectionInput: correction("2026-01-02"), Currency: "PEN", DeltaMinor: "1"}, "adjust-archived")
	requireProblem(t, err, "account_archived")
	if _, err := s.DB.Exec(`INSERT INTO reconciliations(id,account_id,observed_balance,recorded_balance,observed_at,status,created_at)
		VALUES('legacy-reconciliation',?,0,0,'2026-01-02','open','2026-01-02')`, b); err != nil {
		t.Fatal(err)
	}
	_, err = s.ArchiveAccount(b, "open-reconciliation")
	requireProblem(t, err, "pending_references")
}

func TestBackendReportsExactTotalsEmptyAndInvalidFilters(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "9223372036854775807")
	transferAccount(t, s, "Other", "9223372036854775807", "PEN")
	report, err := s.Reports(ledger.EventFilter{To: "2026-01-01"})
	if err != nil || report.Currencies[0].BalanceMinor != "18446744073709551614" || report.Currencies[0].IncomeMinor != "0" {
		t.Fatal(report, err)
	}
	report, err = s.Reports(ledger.EventFilter{From: "2025-01-01", To: "2025-12-31"})
	if err != nil || report.Currencies[0].BalanceMinor != "0" || report.Currencies[1].BalanceMinor != "0" || report.EventCount != 0 || len(report.Accounts) != 0 || len(report.Categories) != 0 {
		t.Fatal(report, err)
	}
	for _, filter := range []ledger.EventFilter{{Kind: "refund"}, {From: "2026-02-30"}, {To: "0000-01-01"}, {From: "2026-02-01", To: "2026-01-01"}, {AccountID: "absent"}, {CategoryID: "absent"}} {
		if _, err := s.GlobalEvents(filter); err == nil {
			t.Fatal("invalid event filter accepted")
		}
		if _, err := s.Reports(filter); err == nil {
			t.Fatal("invalid report filter accepted")
		}
	}
	// Positive registration-order partial sums exceed int64; actual closes do not.
	e, err := s.RecordMovement(a, movement("expense", "1", "2026-01-02"), "expense")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reverse(e.EventID, correction("2026-01-02"), "reverse"); err != nil {
		t.Fatal(err)
	}
	balanceIs(t, s, a, "9223372036854775807")
	accounts, err := s.Accounts()
	if err != nil || len(accounts) != 2 {
		t.Fatal(accounts, err)
	}
}

func TestBackendDurableReplayAndConcurrentCorrections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.db")
	s := service(t, path)
	a := movementAccount(t, s, "101")
	b := transferAccount(t, s, "USD", "0", "USD")
	in := conversion(a, b)
	e, err := s.Convert(in, "convert")
	if err != nil {
		t.Fatal(err)
	}
	s2 := service(t, path)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i, handle := range []*ledger.Service{s, s2} {
		wg.Add(1)
		go func(i int, handle *ledger.Service) {
			defer wg.Done()
			<-start
			_, err := handle.Reverse(e.EventID, correction("2026-01-03"), fmt.Sprintf("reverse-%d", i))
			results <- err
		}(i, handle)
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else {
			requireProblem(t, err, "already_reversed")
		}
	}
	if successes != 1 {
		t.Fatal(successes)
	}
	var reverseKey string
	if err := s.DB.QueryRow(`SELECT idempotency_key FROM events WHERE kind='reversal'`).Scan(&reverseKey); err != nil {
		t.Fatal(err)
	}
	balanceIs(t, s, a, "101")
	balanceIs(t, s, b, "0")
	s.DB.Close()
	s2.DB.Close()
	reopened := service(t, path)
	replayed, err := reopened.Convert(in, "convert")
	if err != nil || replayed != e {
		t.Fatal(replayed, err)
	}
	if _, err := reopened.Reverse(e.EventID, correction("2026-01-03"), reverseKey); err != nil {
		t.Fatal(err)
	}
	in.SourceFeeMinor = "0"
	_, err = reopened.Convert(in, "convert")
	requireProblem(t, err, "idempotency_conflict")
	countIs(t, reopened, `SELECT COUNT(*) FROM events WHERE kind='conversion'`, 1)
	countIs(t, reopened, `SELECT COUNT(*) FROM events WHERE kind='reversal'`, 1)
}

func TestBackendMetadataAndOpeningAdjustmentAtomicResults(t *testing.T) {
	for _, operation := range []string{"edit", "archive", "adjust"} {
		t.Run(operation, func(t *testing.T) {
			s := service(t, ":memory:")
			a := movementAccount(t, s, "0")
			h, err := s.Events(a)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.DB.Exec(`CREATE TRIGGER injected BEFORE INSERT ON idempotent_requests BEGIN SELECT RAISE(ABORT,'injected'); END`); err != nil {
				t.Fatal(err)
			}
			switch operation {
			case "edit":
				_, err = s.UpdateAccount(a, ledger.AccountUpdate{Name: "Changed", Kind: "savings", Liquidity: "reserved"}, "failure")
			case "archive":
				_, err = s.ArchiveAccount(a, "failure")
			case "adjust":
				_, err = s.AdjustOpening(h[0].ID, ledger.OpeningAdjustmentInput{CorrectionInput: correction("2026-01-02"), Currency: "PEN", DeltaMinor: "1"}, "failure")
			}
			if err == nil {
				t.Fatal("injected failure accepted")
			}
			original, err := s.Account(a)
			if err != nil || original.Name != "Synthetic" || original.Archived || original.BalanceMinor != "0" {
				t.Fatal(original, err)
			}
			countIs(t, s, `SELECT COUNT(*) FROM opening_adjustments`, 0)
			countIs(t, s, `SELECT COUNT(*) FROM account_metadata_versions`, 0)
			countIs(t, s, `SELECT COUNT(*) FROM events`, 1)
		})
	}
}

func TestBackendConcurrentArchiveVersusNewReference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.db")
	s := service(t, path)
	a := movementAccount(t, s, "0")
	s2 := service(t, path)
	start := make(chan struct{})
	errs := make(chan error, 2)
	go func() { <-start; _, err := s.ArchiveAccount(a, "archive"); errs <- err }()
	go func() {
		<-start
		_, err := s2.CreatePlan(ledger.PlanInput{Kind: "expected_income", Currency: "PEN", Description: "Cobro", AmountMinor: "1", Date: "2026-01-02", AccountID: a}, "plan")
		errs <- err
	}()
	close(start)
	success := 0
	for range 2 {
		err := <-errs
		if err == nil {
			success++
		} else {
			if p, ok := err.(*ledger.Problem); !ok || (p.Code != "pending_references" && p.Code != "invalid_account") {
				t.Fatal(err)
			}
		}
	}
	if success != 1 {
		t.Fatalf("%d operations succeeded", success)
	}
	account, err := s.Account(a)
	if err != nil {
		t.Fatal(err)
	}
	plans, err := s.Plans()
	if err != nil {
		t.Fatal(err)
	}
	if account.Archived && len(plans) > 0 {
		t.Fatal("archived with pending reference")
	}
}

func TestBackendOpeningAdjustmentsAndOverallocatedReads(t *testing.T) {
	s := service(t, ":memory:")
	a := movementAccount(t, s, "10000")
	h, err := s.Events(a)
	if err != nil {
		t.Fatal(err)
	}
	opening := h[0].ID
	for _, tc := range []struct{ delta, date, reason, currency, code string }{
		{"0", "2026-01-02", "Motivo", "PEN", "invalid_amount"}, {"-0", "2026-01-02", "Motivo", "PEN", "invalid_amount"},
		{"+1", "2026-01-02", "Motivo", "PEN", "invalid_amount"}, {"01", "2026-01-02", "Motivo", "PEN", "invalid_amount"},
		{"1", "2026-01-02", " ", "PEN", "invalid_reason"}, {"1", "2025-12-31", "Motivo", "PEN", "invalid_date"},
		{"1", "2026-12-04", "Motivo", "PEN", "invalid_date"}, {"1", "2026-01-02", "Motivo", "USD", "currency_mismatch"},
		{"-10001", "2026-01-02", "Motivo", "PEN", "negative_close"},
		{"9223372036854775807", "2026-01-02", "Motivo", "PEN", "balance_overflow"},
	} {
		_, err := s.AdjustOpening(opening, ledger.OpeningAdjustmentInput{CorrectionInput: ledger.CorrectionInput{Reason: tc.reason, EffectiveDate: tc.date}, Currency: money.Currency(tc.currency), DeltaMinor: tc.delta}, "invalid")
		requireProblem(t, err, tc.code)
	}
	in := ledger.OpeningAdjustmentInput{CorrectionInput: correction("2026-01-01"), Currency: "PEN", DeltaMinor: "2000"}
	r, err := s.AdjustOpening(opening, in, "adjust")
	if err != nil {
		t.Fatal(err)
	}
	balanceIs(t, s, a, "12000")
	d, err := s.EventDetail(opening)
	if err != nil || len(d.AdjustmentEventIDs) != 1 || d.AdjustmentEventIDs[0] != r.EventID {
		t.Fatal(d, err)
	}
	_, err = s.Reverse(r.EventID, correction("2026-01-01"), "no")
	requireProblem(t, err, "ineligible_reversal")
	f, err := s.CreateFund(ledger.FundInput{Name: "Reserva", Currency: "PEN", Purpose: "saving"}, "fund")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Allocate(ledger.AllocationInput{Destination: f, Currency: "PEN", Amount: "12000", Date: "2026-01-01"}, "allocate"); err != nil {
		t.Fatal(err)
	}
	in.DeltaMinor = "-3000"
	r, err = s.AdjustOpening(opening, in, "negative")
	if err != nil {
		t.Fatal(err)
	}
	balanceIs(t, s, a, "9000")
	w, err := s.Wallet("PEN")
	if err != nil || !w.Overallocated || w.Available != "-3000" {
		t.Fatal(w, err)
	}
	l, err := s.Liquidity("PEN")
	if err != nil || !l.Overallocated || l.UnassignedMinor != "-3000" || l.AvailableMinor != "-3000" {
		t.Fatal(l, err)
	}
	report, err := s.Reports(ledger.EventFilter{})
	if err != nil || report.Currencies[0].AdjustmentMinor != "-1000" {
		t.Fatal(report, err)
	}
	if _, err := s.Allocate(ledger.AllocationInput{Source: f, Currency: "PEN", Amount: "3000", Date: "2026-01-01"}, "resolve"); err != nil {
		t.Fatal(err)
	}
	w, err = s.Wallet("PEN")
	if err != nil || w.Overallocated || w.Available != "0" {
		t.Fatal(w, err)
	}
	replay, err := s.AdjustOpening(opening, in, "negative")
	if err != nil || replay != r {
		t.Fatal(replay, err)
	}
}
