//go:build darwin

package acpagent

// memoryBacked is false on a Mac: a VM's guest is Linux, and nothing else is handed a key.
func memoryBacked(string) bool { return false }
