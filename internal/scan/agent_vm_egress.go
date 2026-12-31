package scan

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/projectvars"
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
	switch err := vmegress.RunHost(ctx, *socket, vmEgressConfig(), log, vmegress.Keys{
		Fresh: vmFreshKey(), Var: vmVarNow, File: filepath.Join(filepath.Dir(*socket), vmKeysFile)}); {
	case errors.Is(err, vmegress.ErrConfig):
		return errors.New("the VM's proxy could not read its configuration")
	case err != nil:
		return errors.New("the VM's proxy stopped")
	}
	return nil
}

// vmKeysFile is, in a VM's folder, the keys services refuse from it now (vmegress.RefusedKey).
const vmKeysFile = "refused-keys.json"

// vmFreshKey gives a fenced VM's proxy the value a key has in the machine's settings now, so one set again reaches the
// VMs that are running: only while it goes where that proxy sends it, as its routes are fixed for its run. When GH_TOKEN is this machine's gh sign-in and GitHub refused it, gh is asked too, once a
// minute at most.
func vmFreshKey() func(settings string, k vmegress.Key, refused string) string {
	var mu sync.Mutex
	var asked time.Time
	return func(settings string, k vmegress.Key, refused string) string {
		name := k.Name
		now := func() (c agentConfig, ok bool) {
			c, err := loadAgentConfig(settings)
			if err != nil || c.VMs == nil || c.VMs.isPlain(name) {
				return c, false
			}
			routes, err := c.VMs.parsedRoutes(name)
			return c, err == nil && reflect.DeepEqual(routes, k.Routes)
		}
		c, ok := now()
		if !ok {
			return ""
		}
		if name == "GH_TOKEN" && refused != "" && refused == c.VMs.SignIns[name] {
			mu.Lock()
			defer mu.Unlock()
			// Another request may have asked while this one waited.
			if c, ok = now(); !ok {
				return ""
			}
			if v := c.VMs.SignIns[name]; v != refused || time.Since(asked) < time.Minute {
				return v
			}
			asked = time.Now()
			vmFreshGHLogin(settings, &c)
		}
		return c.VMs.SignIns[name]
	}
}

// vmVarNow gives a fenced VM's proxy the value a project's variable has in the folder beside the machine's settings now,
// while that is certainly the variable the VM was started with and still goes to the same sites.
func vmVarNow(settings string, k vmegress.Key) (string, bool) {
	v, err := projectvars.Beside(settings).Current(k.Project, k.Name)
	if err != nil || v.Real || v.ID != k.ID {
		return "", false
	}
	routes, err := parseRoutes(v.Name, v.Routes)
	if err != nil || !reflect.DeepEqual(routes, k.Routes) {
		return "", false
	}
	return v.Value, true
}

// vmRefusedKeys are the keys services refuse from the VM whose folder is dir, as its proxy last wrote.
func vmRefusedKeys(dir string) []vmegress.RefusedKey {
	var keys []vmegress.RefusedKey
	if b, err := os.ReadFile(filepath.Join(dir, vmKeysFile)); err == nil {
		json.Unmarshal(b, &keys)
	}
	slices.SortFunc(keys, func(a, b vmegress.RefusedKey) int { return strings.Compare(a.Key+" "+a.Host, b.Key+" "+b.Host) })
	return keys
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
