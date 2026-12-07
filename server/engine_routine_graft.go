package server

import (
	"context"
	"log"
	"runtime/debug"
)

// runTaskRoutine launches one long-lived task goroutine under the task runtime's
// wait group, isolating a panic so a single stuck loop cannot take the process
// down. On panic it resets the task's running intents so the frontier is not left
// permanently claimed.
func (e *Engine) runTaskRoutine(rt *taskRuntime, t *Task, fn func(ctx context.Context)) {
	go func() {
		defer rt.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[engine] task %s resident goroutine panicked, isolated: %v\n%s", t.ID, r, debug.Stack())
				if t.Store != nil {
					if n, err := t.Store.ResetRunningIntents(); err != nil {
						log.Printf("[engine] task %s failed to reset running intents after panic: %v", t.ID, err)
					} else if n > 0 {
						log.Printf("[engine] task %s reset %d running intents after panic", t.ID, n)
					}
				}
			}
		}()
		fn(rt.ctx)
	}()
}
