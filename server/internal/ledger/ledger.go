// Package ledger implements the financial core: accounts, typed events with
// linked legs, funds and the allocation ledger (ADR-0002, spec §3–§4).
package ledger

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"personal-wallet/server/internal/money"
)

// Error is a domain error with a machine-readable code for API mapping.
type Error struct {
	Code string // validation | not_found | conflict | invariant
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func Errf(code, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}

const (
	CodeValidation = "validation"
	CodeNotFound   = "not_found"
	CodeConflict   = "conflict"
	CodeInvariant  = "invariant"
)

// Service owns all ledger operations. Every mutating method runs in a single
// SQL transaction so multi-leg events are atomic (I4).
type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func NewService(db *sql.DB) *Service {
	return &Service{DB: db, Now: func() time.Time { return time.Now().UTC() }}
}

func NewID(prefix string) string {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand failure is unrecoverable
	}
	return prefix + "_" + hex.EncodeToString(b)
}

// NormalizeDate accepts "2006-01-02" or RFC3339 and returns a UTC RFC3339
// timestamp. Empty input means "now".
func (s *Service) NormalizeDate(in string) (string, error) {
	if in == "" {
		return s.Now().Format(time.RFC3339), nil
	}
	if t, err := time.Parse("2006-01-02", in); err == nil {
		return t.UTC().Format(time.RFC3339), nil
	}
	if t, err := time.Parse(time.RFC3339, in); err == nil {
		return t.UTC().Format(time.RFC3339), nil
	}
	return "", Errf(CodeValidation, "invalid date %q (use YYYY-MM-DD or RFC3339)", in)
}

// InTx runs fn inside a transaction, committing on nil error.
func (s *Service) InTx(fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// --- balance primitives (always derived, never stored: I2) ---

// AccountBalance sums all legs of an account.
func AccountBalance(tx *sql.Tx, accountID string) (int64, error) {
	var v int64
	err := tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM legs WHERE account_id = ?`, accountID).Scan(&v)
	return v, err
}

// AccountAllocated sums all fund allocations held in an account.
func AccountAllocated(tx *sql.Tx, accountID string) (int64, error) {
	var v int64
	err := tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM allocation_entries WHERE account_id = ?`, accountID).Scan(&v)
	return v, err
}

// AccountUnassigned = balance − Σ allocations (derived, I2).
func AccountUnassigned(tx *sql.Tx, accountID string) (int64, error) {
	bal, err := AccountBalance(tx, accountID)
	if err != nil {
		return 0, err
	}
	alloc, err := AccountAllocated(tx, accountID)
	if err != nil {
		return 0, err
	}
	return bal - alloc, nil
}

// FundBalance sums a fund's allocation entries across accounts.
func FundBalance(tx *sql.Tx, fundID string) (int64, error) {
	var v int64
	err := tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM allocation_entries WHERE fund_id = ?`, fundID).Scan(&v)
	return v, err
}

// FundAllocatedIn sums a fund's allocation on one account.
func FundAllocatedIn(tx *sql.Tx, fundID, accountID string) (int64, error) {
	var v int64
	err := tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM allocation_entries WHERE fund_id = ? AND account_id = ?`, fundID, accountID).Scan(&v)
	return v, err
}

type accountRow struct {
	ID        string
	Name      string
	Currency  money.Currency
	Kind      string
	Liquidity string
	Archived  bool
}

func getAccount(tx *sql.Tx, id string) (*accountRow, error) {
	var a accountRow
	var archived int
	err := tx.QueryRow(`SELECT id, name, currency, kind, liquidity, archived FROM accounts WHERE id = ?`, id).
		Scan(&a.ID, &a.Name, &a.Currency, &a.Kind, &a.Liquidity, &archived)
	if err == sql.ErrNoRows {
		return nil, Errf(CodeNotFound, "account %s not found", id)
	}
	if err != nil {
		return nil, err
	}
	a.Archived = archived == 1
	return &a, nil
}

type fundRow struct {
	ID       string
	Name     string
	Currency money.Currency
	Archived bool
}

func getFund(tx *sql.Tx, id string) (*fundRow, error) {
	var f fundRow
	var archived int
	err := tx.QueryRow(`SELECT id, name, currency, archived FROM funds WHERE id = ?`, id).
		Scan(&f.ID, &f.Name, &f.Currency, &archived)
	if err == sql.ErrNoRows {
		return nil, Errf(CodeNotFound, "fund %s not found", id)
	}
	if err != nil {
		return nil, err
	}
	f.Archived = archived == 1
	return &f, nil
}
