//go:build !linux

package vmhost

import (
	"errors"
	"time"
)

var errNotLinux = errors.New("VMs need Linux")

func (h *Host) Start(string) (VM, error)           { return VM{}, errNotLinux }
func (h *Host) List() ([]VM, error)                { return nil, errNotLinux }
func (h *Host) Stop(string, time.Duration) error   { return errNotLinux }
func (h *Host) StopAll(time.Duration) (int, error) { return 0, errNotLinux }
func (h *Host) Destroy(string) error               { return errNotLinux }
