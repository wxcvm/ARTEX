package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
)

const (
	taskOwnerLeaseTTL   = 2 * time.Minute
	taskOwnerRenewEvery = 30 * time.Second
)

type durableTaskOwner struct {
	store  *db.DB
	taskID int64
	runID  string
	epoch  int64
	ttl    time.Duration
	rt     *taskRuntime // runtime this owner belongs to; guards against a stale teardown deleting a revived owner

	mu       sync.Mutex
	released bool
}

func journalBudgetLimit(value int64) int64 {
	if value == agent.Unlimited {
		return 0
	}
	return value
}

// newIntentClaimToken mints a fresh 128-bit run ID for a durable budget epoch.
// The claim model in db owns per-intent tokens; this one keys the task's budget
// journal row, so it is generated here instead of in db.
func newIntentClaimToken() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate intent claim token: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// leaseLostCause names a cancel that propagates the durable-owner loss through
// the task runtime instead of a bare error, so a worker cancelled by it is
// classified as an infrastructure abort rather than a model failure.
func leaseLostCause(taskID string, err error) error {
	return agent.Causef("budget_lease_lost", "Durable budget owner lease lost",
		"task %s lost its durable budget owner lease: %v", taskID, err)
}

// acquireTaskOwner reuses the task's unclosed accounting epoch across process
// restarts. A fresh epoch is created only when none exists; changing a persisted
// cap or finding unresolved calls fails closed instead of resetting the budget.
func (e *Engine) acquireTaskOwner(t *Task) (*durableTaskOwner, error) {
	if e.m == nil || e.m.pg == nil {
		return nil, nil
	}
	if t == nil {
		return nil, errors.New("task is required for durable ownership")
	}
	taskID, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil || taskID <= 0 {
		return nil, fmt.Errorf("invalid task id %q for durable ownership", t.ID)
	}
	taskBudget, _ := agent.BudgetsFromEnv()
	tokenLimit, turnLimit := journalBudgetLimit(taskBudget.Tokens), journalBudgetLimit(taskBudget.Turns)

	run, err := e.m.pg.ReadUnclosedBudgetRun(taskID)
	if errors.Is(err, sql.ErrNoRows) {
		runID, tokenErr := newIntentClaimToken()
		if tokenErr != nil {
			return nil, tokenErr
		}
		run, err = e.m.pg.OpenBudgetRun(taskID, runID, tokenLimit, turnLimit)
		// A second process may have inserted the unique live epoch after our
		// initial read. Re-read that winner rather than minting another run ID.
		if err != nil {
			if existing, readErr := e.m.pg.ReadUnclosedBudgetRun(taskID); readErr == nil {
				run, err = existing, nil
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("read or open durable task run: %w", err)
	}
	if run.TokenLimit != tokenLimit || run.TurnLimit != turnLimit {
		return nil, fmt.Errorf("task %s durable budget limits differ from current configuration (stored tokens/turns=%d/%d, configured=%d/%d)",
			t.ID, run.TokenLimit, run.TurnLimit, tokenLimit, turnLimit)
	}
	if run.State != "active" && run.State != "recovery_required" {
		return nil, fmt.Errorf("task %s has an unresolved durable run (%s); recovery is required before execution", t.ID, run.State)
	}

	epoch, err := e.m.pg.AcquireBudgetOwner(taskID, run.RunID, taskOwnerLeaseTTL)
	if err != nil {
		return nil, fmt.Errorf("acquire durable task owner: %w", err)
	}
	// Takeover may have converted an in-flight reservation to UNKNOWN. Do not
	// dispatch under a new owner until that ambiguity has been explicitly resolved.
	after, err := e.m.pg.ReadBudgetRun(taskID, run.RunID)
	if err != nil {
		_ = e.m.pg.ReleaseBudgetOwner(taskID, run.RunID, epoch)
		return nil, fmt.Errorf("verify durable task run after ownership claim: %w", err)
	}
	if after.State == "recovery_required" {
		// A killed process or forced pause left budget reservations UNKNOWN.
		// Settle each at its reserved amount (never zero), release held
		// counts and let the task continue instead of failing forever.
		if rerr := e.m.pg.ReconcileBudgetRecovery(taskID, run.RunID, epoch); rerr != nil {
			_ = e.m.pg.ReleaseBudgetOwner(taskID, run.RunID, epoch)
			return nil, fmt.Errorf("reconcile durable task run recovery: %w", rerr)
		}
		log.Printf("[budget] task %s reconciled unresolved reservations at reserved cost; resuming", t.ID)
		after, err = e.m.pg.ReadBudgetRun(taskID, run.RunID)
		if err != nil {
			_ = e.m.pg.ReleaseBudgetOwner(taskID, run.RunID, epoch)
			return nil, fmt.Errorf("verify durable task run after recovery: %w", err)
		}
	}
	if after.State != "active" {
		_ = e.m.pg.ReleaseBudgetOwner(taskID, run.RunID, epoch)
		return nil, fmt.Errorf("task %s durable run entered %s during owner takeover; recovery is required", t.ID, after.State)
	}
	owner := &durableTaskOwner{
		store: e.m.pg, taskID: taskID, runID: run.RunID,
		epoch: epoch, ttl: taskOwnerLeaseTTL,
	}
	e.runtimeMu.Lock()
	owner.rt = e.runtimes[t.ID]
	e.runtimeMu.Unlock()
	return owner, nil
}

// ensureTaskOwner returns the process's existing durable owner for the task or
// acquires and registers one. Goal decomposition runs before Engine.Run, so it
// must already own the task when its journaled LLM call starts.
func (e *Engine) ensureTaskOwner(t *Task) (*durableTaskOwner, error) {
	if v, ok := e.taskOwners.Load(t.ID); ok {
		if owner, ok := v.(*durableTaskOwner); ok && owner != nil {
			return owner, nil
		}
	}
	owner, err := e.acquireTaskOwner(t)
	if err != nil {
		return nil, err
	}
	if owner != nil {
		e.taskOwners.Store(t.ID, owner)
	}
	return owner, nil
}

// retryTaskOwner waits for a lease left behind by a killed process to expire,
// then acquires it and starts the task. Only one retry loop runs per task.
func (e *Engine) retryTaskOwner(ctx context.Context, t *Task) {
	if t == nil {
		return
	}
	if _, loaded := e.ownerWait.LoadOrStore(t.ID, struct{}{}); loaded {
		return
	}
	go func() {
		defer e.ownerWait.Delete(t.ID)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			if e.IsDeleting(t.ID) || e.IsPaused(t.ID) || e.Started(t.ID) || e.m == nil {
				return
			}
			if _, ok := e.m.Task(t.ID); !ok {
				return
			}
			lc := t.lifecycleSnapshot()
			if lc.Paused || lc.Queued || isTerminalStatus(lc.Status) {
				return
			}
			if _, err := e.ensureTaskOwner(t); err != nil {
				if errors.Is(err, db.ErrBudgetOwnerActive) {
					continue
				}
				log.Printf("[engine] task %s owner retry stopped: %v", t.ID, err)
				return
			}
			log.Printf("[engine] task %s previous owner lease expired; starting runtime", t.ID)
			e.Run(ctx, t)
			return
		}
	}()
}

// startOwnerLeaseKeeper renews the lease until the returned stop function runs.
// It covers the gap between goal decomposition and Engine.Run's own renewer.
func (e *Engine) startOwnerLeaseKeeper(t *Task, owner *durableTaskOwner) func() {
	if owner == nil {
		return func() {}
	}
	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(taskOwnerRenewEvery)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if err := owner.renew(); err != nil {
					log.Printf("[engine] task %s lost durable execution lease during goal decomposition: %v", t.ID, err)
					return
				}
			}
		}
	}()
	return func() { once.Do(func() { close(done) }) }
}

func (o *durableTaskOwner) renew() error {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.released {
		return db.ErrBudgetLeaseLost
	}
	return o.store.RenewBudgetOwner(o.taskID, o.runID, o.epoch, o.ttl)
}

func (o *durableTaskOwner) release() error {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.released {
		return nil
	}
	err := o.store.ReleaseBudgetOwner(o.taskID, o.runID, o.epoch)
	if err == nil || errors.Is(err, db.ErrBudgetLeaseLost) || errors.Is(err, sql.ErrNoRows) {
		o.released = true
	}
	return err
}

// finalize closes the finished accounting epoch. Used when the task itself is
// terminal: unresolved reservations are settled at their reserved amount and
// the run becomes "closed" so a revival opens a fresh epoch. Falls back to
// release() when the lease was already lost.
func (o *durableTaskOwner) finalize() error {
	if o == nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.released {
		return nil
	}
	err := o.store.FinalizeBudgetRun(o.taskID, o.runID, o.epoch)
	if err == nil {
		o.released = true
		return nil
	}
	if errors.Is(err, db.ErrBudgetLeaseLost) || errors.Is(err, sql.ErrNoRows) {
		o.released = true
	}
	return err
}

// onTaskTerminal is called by the manager's terminal hook (non-blocking): once
// a task reaches done/failed/timeout its planner, workers, claim sweep and
// owner renewer must stop. Otherwise finished tasks kept renewing the owner
// lease forever, held reservations never released, and a revived task could
// not start.
func (e *Engine) onTaskTerminal(taskID string) {
	if e == nil {
		return
	}
	e.runtimeMu.Lock()
	rt := e.runtimes[taskID]
	e.runtimeMu.Unlock()
	if rt == nil {
		return
	}
	go e.teardownTerminalRuntime(taskID, rt)
}

func (e *Engine) teardownTerminalRuntime(taskID string, rt *taskRuntime) {
	done := make(chan struct{})
	e.deleteMu.Lock()
	if e.runtimes[taskID] != rt || !isTerminalStatus(e.m.TaskStatus(taskID)) {
		e.deleteMu.Unlock()
		return
	}
	if _, busy := e.tearing.LoadOrStore(taskID, done); busy {
		e.deleteMu.Unlock()
		return
	}
	e.deleteMu.Unlock()
	defer func() {
		e.tearing.Delete(taskID)
		close(done)
	}()
	rt.cancel(agent.AbortTaskTerminal)
	e.cancelExec(taskID, agent.AbortTaskTerminal)
	rt.wg.Wait()

	e.deleteMu.Lock()
	defer e.deleteMu.Unlock()
	if e.runtimes[taskID] != rt {
		return
	}
	delete(e.runtimes, taskID)
	e.started.Delete(taskID)
	e.coordStarted.Delete(taskID)
	if v, ok := e.taskOwners.Load(taskID); ok {
		if o, _ := v.(*durableTaskOwner); o == nil || o.rt == rt {
			e.taskOwners.Delete(taskID)
		}
	}
	log.Printf("[engine] task %s runtime torn down; terminal budget run finalized", taskID)
}

// finalizeTerminalTaskBudget closes a budget epoch left active by a task that
// is already terminal (for example after a process restart). It waits for the
// previous owner's lease to expire, never touches a task that was revived.
func (e *Engine) finalizeTerminalTaskBudget(taskID string) {
	if e == nil || e.m == nil || e.m.pg == nil {
		return
	}
	id, err := strconv.ParseInt(taskID, 10, 64)
	if err != nil {
		return
	}
	for attempt := 0; attempt < 60; attempt++ {
		if _, alive := e.started.Load(taskID); alive || !isTerminalStatus(e.m.TaskStatus(taskID)) {
			return
		}
		run, err := e.m.pg.ReadUnclosedBudgetRun(id)
		if errors.Is(err, sql.ErrNoRows) {
			return
		}
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}
		epoch, err := e.m.pg.AcquireBudgetOwner(id, run.RunID, taskOwnerLeaseTTL)
		if err != nil {
			if errors.Is(err, db.ErrBudgetOwnerActive) {
				time.Sleep(5 * time.Second)
				continue
			}
			log.Printf("[budget] task %s terminal finalize cannot acquire owner: %v", taskID, err)
			return
		}
		if _, alive := e.started.Load(taskID); alive || !isTerminalStatus(e.m.TaskStatus(taskID)) {
			_ = e.m.pg.ReleaseBudgetOwner(id, run.RunID, epoch)
			return
		}
		if err := e.m.pg.FinalizeBudgetRun(id, run.RunID, epoch); err != nil {
			log.Printf("[budget] task %s terminal finalize failed: %v", taskID, err)
			return
		}
		log.Printf("[budget] task %s terminal budget run %s finalized and closed", taskID, run.RunID)
		return
	}
}

// maintainTaskOwner renews the database lease for the entire task runtime. On
// shutdown it waits for planner/worker/deadline routines to drain before release,
// so in-flight work is not quarantined merely because graceful shutdown began.
func (e *Engine) maintainTaskOwner(rt *taskRuntime, t *Task, owner *durableTaskOwner) {
	ticker := time.NewTicker(taskOwnerRenewEvery)
	defer ticker.Stop()
	lost := false

	for {
		select {
		case <-rt.ctx.Done():
			goto drain
		case <-ticker.C:
			if err := owner.renew(); err != nil {
				log.Printf("[engine] task %s lost durable execution lease: %v; cancelling local runtime", t.ID, err)
				lost = true
				rt.cancel(leaseLostCause(t.ID, err))
				e.cancelExec(t.ID, err)
				goto drain
			}
		}
	}

drain:
	drained := make(chan struct{})
	go func() {
		drainTaskRoutines(rt)
		close(drained)
	}()
	for {
		select {
		case <-drained:
			if !lost {
				var releaseErr error
				if e.m != nil && isTerminalStatus(e.m.TaskStatus(t.ID)) {
					releaseErr = owner.finalize()
				} else {
					releaseErr = owner.release()
				}
				if releaseErr != nil {
					log.Printf("[engine] task %s durable owner release failed: %v", t.ID, releaseErr)
				}
			}
			if v, ok := e.taskOwners.Load(t.ID); ok && v == owner {
				e.taskOwners.CompareAndDelete(t.ID, owner)
			}
			return
		case <-ticker.C:
			if !lost {
				if err := owner.renew(); err != nil {
					log.Printf("[engine] task %s lost durable execution lease while draining: %v", t.ID, err)
					lost = true
					rt.cancel(leaseLostCause(t.ID, err))
					e.cancelExec(t.ID, err)
				}
			}
		}
	}
}
