package ledger

import (
	"database/sql"
	"math"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"personal-wallet/server/internal/money"
)

type Cycle struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	StartedAt string `json:"started_at"`
	EndDate   string `json:"end_date"`
}
type CycleInput struct {
	Name       string `json:"name"`
	PreviousID string `json:"previous_id"`
}

func readCycles(tx *sql.Tx) ([]Cycle, error) {
	rows, err := tx.Query(`SELECT c.id,c.name,c.start_date,c.started_at,COALESCE(n.start_date,'')
		FROM budget_cycles c LEFT JOIN budget_cycles n ON n.previous_id=c.id ORDER BY c.rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Cycle{}
	for rows.Next() {
		var c Cycle
		if err := rows.Scan(&c.ID, &c.Name, &c.StartDate, &c.StartedAt, &c.EndDate); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (s *Service) Cycles() ([]Cycle, error) {
	var out []Cycle
	err := s.InTx(func(tx *sql.Tx) error {
		var err error
		out, err = readCycles(tx)
		return err
	})
	return out, err
}
func planningWrite(tx *sql.Tx, r *writeResult) error {
	r.planningID = NewID("plan")
	_, err := tx.Exec(`INSERT INTO planning_writes(id) VALUES(?)`, r.planningID)
	return err
}
func (s *Service) StartCycle(in CycleInput, key string) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	payload := struct {
		Operation string
		CycleInput
	}{"start-cycle", in}
	r, err := s.recordOnce(key, payload, func(tx *sql.Tx, r *writeResult) error {
		if n := utf8.RuneCountInString(in.Name); n < 1 || n > 100 {
			return problem(422, "invalid_name", "name", "Usa un nombre de ciclo de 1 a 100 caracteres.")
		}
		cycles, err := readCycles(tx)
		if err != nil {
			return err
		}
		current := ""
		if len(cycles) > 0 {
			current = cycles[len(cycles)-1].ID
		}
		if current != in.PreviousID {
			return problem(409, "stale_cycle", "", "El ciclo activo cambió. Actualiza la consulta antes de abrir otro.")
		}
		today, err := walletToday(tx, s.Now())
		if err != nil {
			return err
		}
		if len(cycles) > 0 && today < cycles[len(cycles)-1].StartDate {
			return problem(409, "clock_before_cycle", "", "La fecha actual es anterior al ciclo activo. Revisa el reloj.")
		}
		// First opening freezes legacy calendar policy without rewriting earlier balances.
		wallets := []Wallet{}
		for _, currency := range []money.Currency{"PEN", "USD"} {
			w, err := projectWallet(tx, currency, today)
			if err != nil {
				return err
			}
			wallets = append(wallets, w)
		}
		if err := planningWrite(tx, r); err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO budget_cycles(id,name,start_date,started_at,previous_id) VALUES(?,?,?,?,NULLIF(?,''))`,
			r.planningID, in.Name, today, s.Now().UTC().Format(time.RFC3339Nano), in.PreviousID)
		if err != nil {
			return err
		}
		if current != "" {
			for _, w := range wallets {
				var surplus string
				for _, f := range w.Funds {
					if f.Purpose == "surplus" {
						surplus = f.ID
					}
				}
				for _, f := range w.Funds {
					if f.Purpose != "monthly" || f.Balance == "0" {
						continue
					}
					remaining, ok := new(big.Int).SetString(f.Balance, 10)
					if !ok || remaining.Sign() < 0 {
						return problem(409, "invalid_history", "", "Saldo virtual histórico inválido.")
					}
					maximum := big.NewInt(math.MaxInt64)
					for remaining.Sign() > 0 {
						amount := int64(math.MaxInt64)
						if remaining.Cmp(maximum) < 0 {
							amount = remaining.Int64()
						}
						id := NewID("op")
						if err := s.virtualEntry(tx, id, AllocationInput{Source: f.ID, Destination: surplus, Date: today}, amount, ""); err != nil {
							return err
						}
						if _, err := tx.Exec(`INSERT INTO cycle_rollovers(operation_id,cycle_id) VALUES(?,?)`, id, r.planningID); err != nil {
							return err
						}
						remaining.Sub(remaining, big.NewInt(amount))
					}
				}
			}
		}
		for _, currency := range []money.Currency{"PEN", "USD"} {
			if _, err := projectWallet(tx, currency, today); err != nil {
				return err
			}
		}
		return nil
	})
	return r.planningID, err
}

// Attribution is stored once, not inferred each time reports are read.
func attributeCycle(tx *sql.Tx, eventID, selected, date string) error {
	cycles, err := readCycles(tx)
	if err != nil {
		return err
	}
	if selected == "" {
		for _, c := range cycles {
			if c.StartDate <= date {
				selected = c.ID
			}
		}
	}
	if selected == "" {
		return nil
	} // legacy date preceding the first explicit cycle
	var chosen *Cycle
	for i := range cycles {
		if cycles[i].ID == selected {
			chosen = &cycles[i]
			break
		}
	}
	if chosen == nil || date < chosen.StartDate || (chosen.EndDate != "" && date > chosen.EndDate) {
		return problem(422, "invalid_cycle", "cycle_id", "Selecciona un ciclo cuyo intervalo incluya la fecha efectiva.")
	}
	_, err = tx.Exec(`INSERT INTO cycle_events(event_id,cycle_id) VALUES(?,?)`, eventID, selected)
	return err
}
