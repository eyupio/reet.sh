package softwarerun

// Driving reports whether the batch has a driver.
func (o *Orchestrator) Driving(uid int64, batchID string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, ok := o.runs[batchKey{uid, batchID}]
	return ok
}
