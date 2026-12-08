package ledger

import (
	"database/sql"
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

const accountQuery = `SELECT a.id,a.name,a.currency,a.kind,a.liquidity,a.archived,
	COALESCE(SUM(l.amount ORDER BY l.rowid),0)
	FROM accounts a LEFT JOIN legs l ON l.account_id=a.id`

func (s *Service) Accounts() ([]Account, error) {
	rows, err := s.DB.Query(accountQuery + ` GROUP BY a.id ORDER BY a.created_at,a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Name, &a.Currency, &a.Kind, &a.Liquidity, &a.Archived, &a.BalanceMinor); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (s *Service) Account(id string) (Account, error) {
	var a Account
	err := s.DB.QueryRow(accountQuery+` WHERE a.id=? GROUP BY a.id`, id).Scan(&a.ID, &a.Name, &a.Currency, &a.Kind, &a.Liquidity, &a.Archived, &a.BalanceMinor)
	if err == sql.ErrNoRows {
		return a, problem(404, "account_not_found", "", "Cuenta no encontrada.")
	}
	return a, err
}

type Event struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	EffectiveDate string `json:"effective_date"`
	CreatedAt     string `json:"created_at"`
	AmountMinor   string `json:"amount_minor"`
	Currency      string `json:"currency"`
	CategoryID    string `json:"category_id"`
	CategoryName  string `json:"category_name"`
	CycleID       string `json:"cycle_id"`
	CycleName     string `json:"cycle_name"`
}

func (s *Service) Events(id string) ([]Event, error) {
	if _, err := s.Account(id); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT e.id,e.kind,e.effective_date,e.created_at,CAST(l.amount AS TEXT),l.currency,COALESCE(e.category_id,''),COALESCE(c.name,''),COALESCE(ce.cycle_id,''),COALESCE(bc.name,'') FROM events e JOIN legs l ON l.event_id=e.id LEFT JOIN categories c ON c.id=e.category_id LEFT JOIN cycle_events ce ON ce.event_id=e.id LEFT JOIN budget_cycles bc ON bc.id=ce.cycle_id WHERE l.account_id=? ORDER BY e.effective_date,e.created_at,e.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Kind, &e.EffectiveDate, &e.CreatedAt, &e.AmountMinor, &e.Currency, &e.CategoryID, &e.CategoryName, &e.CycleID, &e.CycleName); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
