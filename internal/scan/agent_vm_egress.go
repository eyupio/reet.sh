package scan

import (
	"context"
	"errors"
	"flag"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/eyupio/reet.sh/internal/vmegress"
)

// vmEgressConfig is the pipe the agent hands a fenced VM's proxy its configuration on: file 3. Tests replace it.
var vmEgressConfig = func() *os.File { return os.NewFile(3, "config") }

// runVMEgress is reet agent vm egress, a fenced VM's proxy on the host, started by vmhost beside QEMU. vmhost puts
// what it prints into errors, and its configuration holds real keys, so every error here is a fixed sentence.
func runVMEgress(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("agent vm egress", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	socket := f.String("socket", "", "")
	if f.Parse(args) != nil || *socket == "" || f.NArg() != 0 {
		return errors.New("usage: reet agent vm egress --socket PATH")
	}
	log, err := vmegress.OpenLog(filepath.Join(filepath.Dir(*socket), "egress.log"))
	if err != nil {
		return errors.New("the VM's proxy could not open its log")
	}
	defer log.Close()
	switch err := vmegress.RunHost(ctx, *socket, vmEgressConfig(), log); {
	case errors.Is(err, vmegress.ErrConfig):
		return errors.New("the VM's proxy could not read its configuration")
	case err != nil:
		return errors.New("the VM's proxy stopped")
	}
	return nil
}

// vmBridgePort is the guest's end of its channel to the VM's proxy, and vmBridgeWait how long the bridge waits for
// it to appear. Tests change both.
var (
	vmBridgePort = "/dev/virtio-ports/reet.1"
	vmBridgeWait = time.Minute
)

// runVMBridge is reet agent vm bridge, the HTTP proxy a fenced guest's programs use, carried to the host's proxy.
func runVMBridge(ctx context.Context, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: reet agent vm bridge")
	}
	// A VM started unfenced from a fenceable template has no port: the bridge has nothing to do, and is done.
	if !vmWaitFor(ctx, vmBridgeWait, func() error { _, err := os.Lstat(vmBridgePort); return err }) {
		return nil
	}
	return vmegress.Bridge(ctx, "127.0.0.1:3128", func() (net.Conn, error) {
		f, err := os.OpenFile(vmBridgePort, os.O_RDWR, 0)
		if err != nil {
			return nil, err
		}
		return portConn{f}, nil
	})
}

// portConn is the guest's serial port as a connection. A character device has no deadlines to keep, and no address.
type portConn struct{ *os.File }

var portAddr = &net.UnixAddr{Name: "reet.1", Net: "unix"}

func (portConn) LocalAddr() net.Addr              { return portAddr }
func (portConn) RemoteAddr() net.Addr             { return portAddr }
func (portConn) SetDeadline(time.Time) error      { return nil }
func (portConn) SetReadDeadline(time.Time) error  { return nil }
func (portConn) SetWriteDeadline(time.Time) error { return nil }
