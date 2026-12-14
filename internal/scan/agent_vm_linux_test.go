package scan

import (
	"context"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// A terminal keeps at most 4095 bytes of a line, so a longer value typed or
// pasted at the prompt would be stored cut short and never say so.
func TestAgentVMSignInTypedAtATerminalIsNeverStoredCutShort(t *testing.T) {
	for size, kept := range map[int]bool{100: true, 4094: true, 4095: false, 6000: false} {
		master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
		if err != nil {
			t.Skip(err)
		}
		defer master.Close()
		if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
			t.Skip(err)
		}
		n, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
		if err != nil {
			t.Skip(err)
		}
		terminal, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
		if err != nil {
			t.Skip(err)
		}
		defer terminal.Close()
		config, _ := vmMachine(t)
		old := vmSecretIn
		vmSecretIn = terminal
		go func() {
			time.Sleep(300 * time.Millisecond) // once the prompt has turned the echo off
			master.Write([]byte(strings.Repeat("k", size) + "\n"))
		}()
		out, err := vm(t, config, "signin", "set", "LONG")
		vmSecretIn = old
		_, values := loaded(t, config).VMs.signIns()
		stored := len(values)
		switch {
		case kept && (err != nil || stored != 1 || len(values["LONG"]) != size):
			t.Errorf("%d bytes typed: %v, %d stored", size, err, stored)
		case !kept && (err == nil || stored != 0 || !strings.Contains(err.Error(), "| reet agent vm signin set LONG")):
			t.Errorf("%d bytes typed: %v %q, %d stored", size, err, out, stored)
		}
	}
}

func TestAgentVMStartStopsWaitingAtCtrlCAndLeavesTheVMRunning(t *testing.T) {
	config, h := vmMachine(t)
	vmOK(t, config, "on")
	typed(t, "hidden-value")
	vmOK(t, config, "signin", "set", "A_KEY")
	handing(t, func(ctx context.Context) error {
		syscall.Kill(os.Getpid(), syscall.SIGINT)
		<-ctx.Done()
		return ctx.Err()
	})
	out := vmOK(t, config, "start", "a")
	vms, _ := h.List()
	if out != "Started a.\nStopped waiting. a is running without its sign-ins.\n" || len(vms) != 1 || !vms[0].Running {
		t.Fatalf("Ctrl-C while start waits: %q, %d VMs", out, len(vms))
	}
}
