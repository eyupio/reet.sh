package api

// A host that is busy is asked once: no test waits for its turn unless it is about that.
func init() { vmBusyWait, vmBusyEvery = 0, 0 }
