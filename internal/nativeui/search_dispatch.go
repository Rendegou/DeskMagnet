package nativeui

import (
	"sync"

	"deskmagnet/internal/search"
)

// Two active scans, one replaceable pending input. Never hold the lock while
// searching, posting or painting. Slots are returned even if a window closes
// and its posted callbacks are discarded.
type desktopQueue struct {
	mu      sync.Mutex
	running int
	pending func()
}

func (q *desktopQueue) submit(job func()) {
	q.mu.Lock()
	if q.running >= 2 {
		q.pending = job
		q.mu.Unlock()
		return
	}
	q.running++
	q.mu.Unlock()
	go func() {
		for job != nil {
			job()
			q.mu.Lock()
			job, q.pending = q.pending, nil
			if job == nil {
				q.running--
			}
			q.mu.Unlock()
		}
	}()
}

func (c *Controller) prepareDesktop(seq uint64, interactive bool,
	load func() []search.SearchResult, apply, drive func([]search.SearchResult)) {
	// Initial unfiltered grid and headless callers need their result immediately.
	if !interactive || c.uiCtx == nil {
		items := load()
		apply(items)
		if drive != nil {
			drive(items)
		}
		return
	}
	c.holding = true
	c.desktopJobs.submit(func() {
		if c.searchSeq.Load() != seq {
			return
		}
		items := load()
		if c.searchSeq.Load() != seq {
			return
		}
		c.Post(func() {
			if c.searchSeq.Load() == seq {
				apply(items)
			}
		})
		// Post the desktop result first, then start disk work without
		// waiting for another frame. Both consumers treat items as immutable.
		if drive != nil && c.searchSeq.Load() == seq {
			drive(items)
		}
	})
}

// Enter while input is pending belongs to that exact request, never the
// previously displayed row or a later query.
func (c *Controller) finishActivation(seq uint64) bool {
	if c.pendingActivation != seq {
		return false
	}
	c.pendingActivation = 0
	c.activateSelected()
	return true
}
