package ledger

import (
	"database/sql"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"
)

type AccountUpdate struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Liquidity string `json:"liquidity"`
}
type AccountMetadataVersion struct {
	ID string `json:"id"`
	AccountUpdate
	Archived  bool   `json:"archived"`
	CreatedAt string `json:"created_at"`
}

func (s *Service) UpdateAccount(id string, in AccountUpdate, key string) (string, error) {
	in.Name = strings.TrimSpace(in.Name)
	r, err := s.recordOnce(key, struct {
		Operation, ID string
		AccountUpdate
	}{"edit-account", id, in}, func(tx *sql.Tx, r *writeResult) error {
		if _, err := activeAccount(tx, id, "account_id"); err != nil {
			return err
		}
		if n := utf8.RuneCountInString(in.Name); n < 1 || n > 100 {
			return problem(422, "invalid_name", "name", "Usa entre 1 y 100 caracteres.")
		}
		if in.Kind != "checking" && in.Kind != "savings" && in.Kind != "cash" && in.Kind != "other" {
			return problem(422, "invalid_kind", "kind", "Clasificación no válida.")
		}
		if in.Liquidity != "liquid" && in.Liquidity != "reserved" {
			return problem(422, "invalid_liquidity", "liquidity", "Liquidez no válida.")
		}
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM accounts WHERE name=? AND id<>?`, in.Name, id).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return problem(409, "name_taken", "name", "Ya existe una cuenta con ese nombre.")
		}
		if _, err := tx.Exec(`UPDATE accounts SET name=?,kind=?,liquidity=? WHERE id=?`, in.Name, in.Kind, in.Liquidity, id); err != nil {
			return err
		}
		return s.accountMetadataSnapshot(tx, id, r)
	})
	return r.planningID, err
}

func (s *Service) ArchiveAccount(id, key string) (string, error) {
	r, err := s.recordOnce(key, struct{ Operation, ID string }{"archive-account", id}, func(tx *sql.Tx, r *writeResult) error {
		if _, err := activeAccount(tx, id, "account_id"); err != nil {
			return err
		}
		balances, err := accountBalances(tx, "", id)
		if err != nil {
			return err
		}
		if balances[id].Sign() != 0 {
			return problem(409, "nonzero_balance", "account_id", "La cuenta debe tener saldo cero antes de archivarla.")
		}
		rows, err := tx.Query(`SELECT DISTINCT plan_id FROM plan_versions WHERE account_id=?`, id)
		if err != nil {
			return err
		}
		ids := []string{}
		for rows.Next() {
			var planID string
			if err := rows.Scan(&planID); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, planID)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, planID := range ids {
			p, err := readPlan(tx, planID)
			if err != nil {
				return err
			}
			if p.AccountID == id && p.Status != "completed" && p.Status != "cancelled" {
				return problem(409, "pending_references", "account_id", "La cuenta tiene un plan pendiente.")
			}
		}
		var pending int
		if err := tx.QueryRow(`SELECT
			(SELECT COUNT(*) FROM expected_incomes WHERE account_id=? AND status='expected')+
			(SELECT COUNT(*) FROM reconciliations WHERE account_id=? AND status='open')`, id, id).Scan(&pending); err != nil {
			return err
		}
		if pending > 0 {
			return problem(409, "pending_references", "account_id", "La cuenta tiene una referencia pendiente anterior.")
		}
		if _, err := tx.Exec(`UPDATE accounts SET archived=1 WHERE id=?`, id); err != nil {
			return err
		}
		return s.accountMetadataSnapshot(tx, id, r)
	})
	return r.planningID, err
}

func (s *Service) accountMetadataSnapshot(tx *sql.Tx, id string, r *writeResult) error {
	if err := planningWrite(tx, r); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO account_metadata_versions(id,account_id,name,kind,liquidity,archived,created_at)
		SELECT ?,id,name,kind,liquidity,archived,? FROM accounts WHERE id=?`, r.planningID, s.Now().UTC().Format(time.RFC3339Nano), id)
	return err
}
func (s *Service) AccountVersions(id string) ([]AccountMetadataVersion, error) {
	if _, err := s.Account(id); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT id,name,kind,liquidity,archived,created_at FROM account_metadata_versions WHERE account_id=? ORDER BY sequence`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AccountMetadataVersion{}
	for rows.Next() {
		var v AccountMetadataVersion
		if err := rows.Scan(&v.ID, &v.Name, &v.Kind, &v.Liquidity, &v.Archived, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Account and currency totals may transiently exceed int64 while iterating
// history, even when every daily close is representable. Never use SQLite SUM.
func accountBalances(tx *sql.Tx, to, id string) (map[string]*big.Int, error) {
	rows, err := tx.Query(`SELECT a.id,COALESCE(l.amount,0) FROM accounts a
		LEFT JOIN legs l ON l.account_id=a.id AND (?='' OR l.event_id IN(SELECT id FROM events WHERE effective_date<=?))
		WHERE (?='' OR a.id=?) ORDER BY a.rowid,l.rowid`, to, to, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*big.Int{}
	for rows.Next() {
		var account string
		var n int64
		if err := rows.Scan(&account, &n); err != nil {
			return nil, err
		}
		if out[account] == nil {
			out[account] = new(big.Int)
		}
		out[account].Add(out[account], big.NewInt(n))
	}
	return out, rows.Err()
}

func readAccounts(tx *sql.Tx, id, to string) ([]Account, error) {
	balances, err := accountBalances(tx, to, id)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(`SELECT id,name,currency,kind,liquidity,archived FROM accounts a WHERE (?='' OR id=?)
		AND (?='' OR EXISTS(SELECT 1 FROM events e JOIN legs l ON l.event_id=e.id WHERE l.account_id=a.id AND e.kind='opening' AND e.effective_date<=?))
		ORDER BY created_at,id`, id, id, to, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Name, &a.Currency, &a.Kind, &a.Liquidity, &a.Archived); err != nil {
			return nil, err
		}
		a.BalanceMinor = balances[a.ID].String()
		out = append(out, a)
	}
	return out, rows.Err()
}
