//go:build !linux

package vmhost

import (
	"context"
	"errors"
	"time"
)

var errNotLinux = errors.New("VMs need Linux")

func (h *Host) Start(string) (VM, error)                   { return VM{}, errNotLinux }
func (h *Host) StartWith(string, StartOptions) (VM, error) { return VM{}, errNotLinux }

// A machine that is not Linux has no VMs, which is not a failure to list them.
func (h *Host) List() ([]VM, error)                           { return nil, nil }
func (h *Host) Running(string) (int, error)                   { return 0, nil }
func (h *Host) Stuck(string) bool                             { return false }
func (h *Host) Fakes(string) map[string]string                { return nil }
func (h *Host) VarsOf(string) (string, string, bool, error)   { return "", "", false, nil }
func (h *Host) TemplateID() string                            { return "" }
func (h *Host) Stop(string, time.Duration) error              { return errNotLinux }
func (h *Host) StopAll(time.Duration) (int, error)            { return 0, nil }
func (h *Host) Destroy(string) error                          { return errNotLinux }
func (h *Host) DestroyUnless(string, func() error) error      { return errNotLinux }
func (h *Host) Prepare(context.Context, PrepareOptions) error { return errNotLinux }
func (h *Host) GiveSignIns(context.Context, string, map[string]string) error {
	return errNotLinux
}
func (h *Host) Serve(context.Context, string, map[string]string, func() (Enrolment, error)) (Served, error) {
	return Served{}, errNotLinux
}

func systemdScope() []string { return nil }
