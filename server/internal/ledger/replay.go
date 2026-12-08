package ledger

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
)

type writeResult struct {
	accountID       string
	eventID         string
	fundID          string
	entryID         string
	operationID     string
	categoryID      string
	budgetVersionID string
	planningID      string
}

// recordOnce checks the original result before any mutable business condition.
// The opening payload shape is unchanged so keys written before 0003 replay.
func (s *Service) recordOnce(key string, payload any, write func(*sql.Tx, *writeResult) error) (writeResult, error) {
	var result writeResult
	if !keyPattern.MatchString(key) {
		return result, problem(400, "invalid_idempotency_key", "", "Idempotency-Key es obligatorio (1–128 caracteres alfanuméricos, guion o underscore).")
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return result, err
	}
	digest := sha256.Sum256(body)
	hash := hex.EncodeToString(digest[:])
	err = s.InTx(func(tx *sql.Tx) error {
		var stored string
		err := tx.QueryRow(`SELECT payload_hash,COALESCE(account_id,''),COALESCE(event_id,''),COALESCE(fund_id,''),COALESCE(entry_id,''),COALESCE(operation_id,''),COALESCE(category_id,''),COALESCE(budget_version_id,''),COALESCE(planning_id,'')
			FROM idempotent_requests WHERE request_key=?`, key).
			Scan(&stored, &result.accountID, &result.eventID, &result.fundID, &result.entryID, &result.operationID, &result.categoryID, &result.budgetVersionID, &result.planningID)
		switch err {
		case nil:
			if stored != hash {
				return problem(409, "idempotency_conflict", "", "La key ya corresponde a otro contenido.")
			}
			return nil
		case sql.ErrNoRows:
			if err := write(tx, &result); err != nil {
				return err
			}
			_, err = tx.Exec(`INSERT INTO idempotent_requests(request_key,payload_hash,account_id,event_id,fund_id,entry_id,operation_id,category_id,budget_version_id,planning_id)
				VALUES(?,?,NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),NULLIF(?,''))`,
				key, hash, result.accountID, result.eventID, result.fundID, result.entryID, result.operationID, result.categoryID, result.budgetVersionID, result.planningID)
			return err
		default:
			return err
		}
	})
	if err != nil {
		return writeResult{}, err
	}
	return result, nil
}
