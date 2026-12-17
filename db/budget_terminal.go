package db

import "errors"

// FinalizeBudgetRun closes a task's accounting run once the task reached a
// terminal state. Before this, a terminal task kept its run "active" forever:
// owner lease kept renewing, held reservations stayed stuck and a revived task
// could never start. Every unresolved or ambiguous call is settled at its
// reserved token amount (a conservative upper bound, never zero) and one turn;
// in-flight tool executions are recorded as unknown rather than forgotten.
func (d *DB) FinalizeBudgetRun(taskID int64, runID string, ownerEpoch int64) error {
	if err := validateBudgetIdentity(taskID, runID); err != nil {
		return err
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var actualEpoch, spentTokens, spentTurns, heldTokens, heldTurns int64
	var leaseActive bool
	var state string
	if err := tx.QueryRow(`SELECT owner_epoch,COALESCE(owner_until > clock_timestamp(),false),state,
spent_tokens,spent_turns,held_tokens,held_turns
FROM task_budget_runs WHERE task_id=$1 AND run_id=$2 FOR UPDATE`, taskID, runID).
		Scan(&actualEpoch, &leaseActive, &state, &spentTokens, &spentTurns, &heldTokens, &heldTurns); err != nil {
		return err
	}
	if state == "closed" {
		return nil
	}
	if err := budgetOwnerValid(ownerEpoch, actualEpoch, leaseActive); err != nil {
		return err
	}
	type openCall struct {
		id       string
		reserved int64
	}
	rows, err := tx.Query(`SELECT call_id,reserved_tokens FROM task_budget_calls
WHERE task_id=$1 AND run_id=$2 AND state IN ('reserved','unknown') FOR UPDATE`, taskID, runID)
	if err != nil {
		return err
	}
	var calls []openCall
	for rows.Next() {
		var c openCall
		if err := rows.Scan(&c.id, &c.reserved); err != nil {
			rows.Close()
			return err
		}
		calls = append(calls, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, c := range calls {
		if heldTokens < c.reserved || heldTurns < 1 {
			return errors.New("budget journal held-count inconsistency during finalize")
		}
		spentTokens, err = budgetJournalAdd(spentTokens, c.reserved)
		if err != nil {
			return err
		}
		spentTurns, err = budgetJournalAdd(spentTurns, 1)
		if err != nil {
			return err
		}
		heldTokens -= c.reserved
		heldTurns--
		if _, err := tx.Exec(`UPDATE task_budget_calls SET state='settled',actual_tokens=$4,settled_at=now()
WHERE task_id=$1 AND run_id=$2 AND call_id=$3`, taskID, runID, c.id, c.reserved); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE tool_executions SET state='unknown',
error=CASE WHEN error='' THEN 'task reached a terminal state while the tool execution was still in flight' ELSE error END,
finished_at=COALESCE(finished_at,now())
WHERE task_id=$1 AND run_id=$2 AND state='running'`, taskID, runID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE task_budget_runs SET spent_tokens=$3,spent_turns=$4,
held_tokens=0,held_turns=0,state='closed',owner_until=NULL,updated_at=now()
WHERE task_id=$1 AND run_id=$2`, taskID, runID, spentTokens, spentTurns); err != nil {
		return err
	}
	return tx.Commit()
}
