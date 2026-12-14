//go:build !linux

package vmhost

import "errors"

var errNotLinux = errors.New("VMs need Linux")

func (h *Host) Start(string) (VM, error) { return VM{}, errNotLinux }
func (h *Host) List() ([]VM, error)      { return nil, errNotLinux }
