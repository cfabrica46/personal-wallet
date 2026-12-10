package ledger

import (
	"database/sql"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"personal-wallet/server/internal/money"
)

// Problem is a transport-independent, actionable application error.
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
	Status  int    `json:"-"`
}

func (e *Problem) Error() string { return e.Code }
func problem(status int, code, field, message string) error {
	return &Problem{code, message, field, status}
}

type Settings struct {
	Timezone *string `json:"timezone"`
	Today    *string `json:"today"`
}

func (s *Service) Settings() (Settings, error) {
	var zone sql.NullString
	if err := s.DB.QueryRow(`SELECT timezone FROM settings WHERE id=1`).Scan(&zone); err != nil {
		return Settings{}, err
	}
	out := Settings{}
	if zone.Valid {
		loc, err := time.LoadLocation(zone.String)
		if err != nil {
			return out, err
		}
		out.Timezone = &zone.String
		today := s.Now().In(loc).Format("2006-01-02")
		out.Today = &today
	}
	return out, nil
}

func (s *Service) ConfigureTimezone(zone string) (Settings, error) {
	if zone == "" || zone == "Local" {
		return Settings{}, problem(422, "invalid_timezone", "timezone", "Selecciona una timezone IANA válida.")
	}
	if _, err := time.LoadLocation(zone); err != nil {
		return Settings{}, problem(422, "invalid_timezone", "timezone", "Timezone no válida.")
	}
	err := s.InTx(func(tx *sql.Tx) error {
		var count int
		var current sql.NullString
		if err := tx.QueryRow(`SELECT timezone FROM settings WHERE id=1`).Scan(&current); err != nil {
			return err
		}
		if err := tx.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&count); err != nil {
			return err
		}
		if count > 0 && (!current.Valid || current.String != zone) {
			return problem(409, "timezone_locked", "timezone", "Cambiar timezone con historial está fuera de este recorrido.")
		}
		_, err := tx.Exec(`UPDATE settings SET timezone=? WHERE id=1`, zone)
		return err
	})
	if err != nil {
		return Settings{}, err
	}
	return s.Settings()
}

type CreateAccountInput struct {
	Name      string         `json:"name"`
	Currency  money.Currency `json:"currency"`
	Kind      string         `json:"kind"`
	Liquidity string         `json:"liquidity"`
	Opening   struct {
		AmountMinor   string `json:"amount_minor"`
		EffectiveDate string `json:"effective_date"`
	} `json:"opening"`
}
type CreatedAccount struct {
	AccountID      string `json:"account_id"`
	OpeningEventID string `json:"opening_event_id"`
}

var minorPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (s *Service) CreateAccount(in CreateAccountInput, key string) (CreatedAccount, error) {
	in.Name = strings.TrimSpace(in.Name)
	result, err := s.recordOnce(key, in, func(tx *sql.Tx, result *writeResult) error {
		if n := utf8.RuneCountInString(in.Name); n < 1 || n > 100 {
			return problem(422, "invalid_name", "name", "Usa entre 1 y 100 caracteres.")
		}
		if !money.Supported(in.Currency) {
			return problem(422, "unsupported_currency", "currency", "Moneda no soportada.")
		}
		if in.Kind != "checking" && in.Kind != "savings" && in.Kind != "cash" && in.Kind != "other" {
			return problem(422, "invalid_kind", "kind", "Clasificación no válida.")
		}
		if in.Liquidity != "liquid" && in.Liquidity != "reserved" {
			return problem(422, "invalid_liquidity", "liquidity", "Liquidez no válida.")
		}
		units, err := strconv.ParseInt(in.Opening.AmountMinor, 10, 64)
		if err != nil || !minorPattern.MatchString(in.Opening.AmountMinor) {
			return problem(422, "invalid_amount", "opening.amount_minor", "Importe fuera del contrato de minor units.")
		}
		date, err := time.Parse("2006-01-02", in.Opening.EffectiveDate)
		if err != nil || date.Format("2006-01-02") != in.Opening.EffectiveDate {
			return problem(422, "invalid_date", "opening.effective_date", "Usa una fecha YYYY-MM-DD válida.")
		}
		var zone sql.NullString
		if err := tx.QueryRow(`SELECT timezone FROM settings WHERE id=1`).Scan(&zone); err != nil {
			return err
		}
		if !zone.Valid {
			return problem(422, "timezone_required", "timezone", "Configura timezone antes de crear cuentas.")
		}
		loc, err := time.LoadLocation(zone.String)
		if err != nil {
			return err
		}
		if in.Opening.EffectiveDate > s.Now().In(loc).Format("2006-01-02") {
			return problem(422, "future_effective_date", "opening.effective_date", "La fecha no puede ser futura.")
		}
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM accounts WHERE name=?`, in.Name).Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return problem(409, "name_taken", "name", "Ya existe una cuenta con ese nombre.")
		}
		result.accountID, result.eventID = NewID("acc"), NewID("evt")
		now := s.Now().UTC().Format(time.RFC3339Nano)
		if _, err := tx.Exec(`INSERT INTO accounts (id,name,currency,kind,liquidity,created_at) VALUES (?,?,?,?,?,?)`, result.accountID, in.Name, in.Currency, in.Kind, in.Liquidity, now); err != nil {
			return err
		}
		// occurred_at is retained for compatibility. It is a date here, not an invented UTC instant.
		if _, err := tx.Exec(`INSERT INTO events (id,kind,occurred_at,created_at,description,idempotency_key,effective_date) VALUES (?,'opening',?,?,?, ?,?)`, result.eventID, in.Opening.EffectiveDate, now, "Saldo inicial", key, in.Opening.EffectiveDate); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO legs VALUES (?,?,?,?,?,'main')`, NewID("leg"), result.eventID, result.accountID, units, in.Currency); err != nil {
			return err
		}
		return nil
	})
	return CreatedAccount{result.accountID, result.eventID}, err
}

type Account struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Currency     money.Currency `json:"currency"`
	Kind         string         `json:"kind"`
	Liquidity    string         `json:"liquidity"`
	Archived     bool           `json:"archived"`
	BalanceMinor string         `json:"balance_minor"`
}

func (s *Service) Accounts() ([]Account, error) {
	var out []Account
	err := s.InTx(func(tx *sql.Tx) error {
		var err error
		out, err = readAccounts(tx, "", "")
		return err
	})
	return out, err
}
func (s *Service) Account(id string) (Account, error) {
	var a Account
	err := s.InTx(func(tx *sql.Tx) error {
		out, err := readAccounts(tx, id, "")
		if err != nil {
			return err
		}
		if id == "" || len(out) == 0 {
			return problem(404, "account_not_found", "", "Cuenta no encontrada.")
		}
		a = out[0]
		return nil
	})
	return a, err
}

type Event struct {
	ID                    string     `json:"id"`
	Kind                  string     `json:"kind"`
	EffectiveDate         string     `json:"effective_date"`
	CreatedAt             string     `json:"created_at"`
	AmountMinor           string     `json:"amount_minor"`
	Currency              string     `json:"currency"`
	CategoryID            string     `json:"category_id"`
	CategoryName          string     `json:"category_name"`
	CycleID               string     `json:"cycle_id"`
	CycleName             string     `json:"cycle_name"`
	CounterpartyAccountID string     `json:"counterparty_account_id"`
	CounterpartyName      string     `json:"counterparty_name"`
	Legs                  []EventLeg `json:"legs"`
	Reason                string     `json:"reason"`
	ReversesEventID       string     `json:"reverses_event_id"`
	ReversedByEventID     string     `json:"reversed_by_event_id"`
	OpeningEventID        string     `json:"opening_event_id"`
	AdjustmentEventIDs    []string   `json:"adjustment_event_ids"`
	TransactionRate       string     `json:"transaction_rate,omitempty"`
	EffectiveRate         string     `json:"effective_rate,omitempty"`
	RateUnit              string     `json:"rate_unit,omitempty"`
}

func (s *Service) Events(id string) ([]Event, error) {
	if _, err := s.Account(id); err != nil {
		return nil, err
	}
	history, err := s.GlobalEvents(EventFilter{AccountID: id})
	if err != nil {
		return nil, err
	}
	out := []Event{}
	for _, v := range history {
		e := Event{
			ID: v.ID, Kind: v.Kind, EffectiveDate: v.EffectiveDate, CreatedAt: v.CreatedAt,
			CategoryID: v.CategoryID, CategoryName: v.CategoryName, CycleID: v.CycleID, CycleName: v.CycleName,
			Legs: v.Legs, Reason: v.Reason, ReversesEventID: v.ReversesEventID,
			ReversedByEventID: v.ReversedByEventID, OpeningEventID: v.OpeningEventID, AdjustmentEventIDs: v.AdjustmentEventIDs,
			TransactionRate: v.TransactionRate, EffectiveRate: v.EffectiveRate, RateUnit: v.RateUnit,
		}
		var amount big.Int
		for _, l := range v.Legs {
			if l.AccountID == id {
				n, _ := new(big.Int).SetString(l.AmountMinor, 10)
				amount.Add(&amount, n)
				e.Currency = string(l.Currency)
			} else {
				e.CounterpartyAccountID, e.CounterpartyName = l.AccountID, l.AccountName
			}
		}
		e.AmountMinor = amount.String()
		out = append(out, e)
	}
	return out, nil
}
