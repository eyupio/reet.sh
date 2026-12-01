package api

import "time"

// setClock replaces the clock the jobs are timed by (tests).
func (c *repoClones) setClock(now func() time.Time) {
	c.mu.Lock()
	c.now = now
	c.mu.Unlock()
}
