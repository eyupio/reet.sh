package vmegress

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"sync"
	"syscall"
	"time"
)

// Config is what the agent hands the egress process over a pipe. It holds real keys: never log it or quote it.
type Config struct {
	Rules  Rules
	CAs    []CA
	Listed []string
	// Controller is the controller's "host:port" from the machine's enrolment. Rules.Splice holds it and its relays.
	Controller string
	// Settings is the machine's own settings file, where a key set again while the VM runs is.
	Settings string
}

// Keys is how a VM's proxy follows the keys of the machine it is on. Fresh gives the value the settings file has now
// for a key (see Proxy.Fresh), Var what the folder beside it has for a project's variable (see Proxy.Var), and File is
// Proxy.KeysFile.
type Keys struct {
	Fresh func(settings string, k Key, refused string) string
	Var   func(settings string, k Key) (value string, ok bool)
	File  string
}

// ErrConfig is RunHost's error for a configuration it cannot read or use.
var ErrConfig = errors.New("the egress configuration could not be read")

// RunHost reads the config, closes it, and dials the unix socket QEMU listens on, serving each connection with a
// Proxy. When a connection ends or a dial fails it dials again, until ctx ends, or until QEMU, once reached, has gone.
func RunHost(ctx context.Context, socket string, config io.Reader, log io.Writer, keys Keys) error {
	return runHost(ctx, socket, config, log, keys, nil)
}

// runHost is RunHost with tune applied to the proxy, so tests can stand in for the network.
func runHost(ctx context.Context, socket string, config io.Reader, log io.Writer, keys Keys, tune func(*Proxy)) error {
	raw, err := io.ReadAll(config)
	if c, ok := config.(io.Closer); ok {
		c.Close()
	}
	var cfg Config
	// The input holds real keys, so neither error says anything of it.
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		return ErrConfig
	}
	listed := make([]netip.Addr, 0, len(cfg.Listed))
	for _, s := range cfg.Listed {
		a, err := netip.ParseAddr(s)
		if err != nil {
			return fmt.Errorf("%w: the listed address %s is not an address", ErrConfig, s)
		}
		listed = append(listed, a)
	}
	p := &Proxy{Rules: cfg.Rules, CAs: cfg.CAs, Log: log, KeysFile: keys.File}
	if keys.File != "" {
		os.Remove(keys.File) // the last run's
	}
	if keys.Fresh != nil && cfg.Settings != "" {
		p.Fresh = func(k Key, refused string) string { return keys.Fresh(cfg.Settings, k, refused) }
	}
	if keys.Var != nil && cfg.Settings != "" {
		p.Var = func(k Key) (string, bool) { return keys.Var(cfg.Settings, k) }
	}
	d := Dialer{Listed: listed}
	p.Rules.Splice, d.Private = d.Spliced(ctx, cfg.Controller, cfg.Rules.Splice, func(host string, port int, line string) {
		p.log(p.newStream(host, port, Refuse, line).line)
	})
	p.Dial = d.Dial
	if tune != nil {
		tune(p)
	}
	defer p.settle()
	reached := false
	for {
		c, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
		if err == nil {
			reached = true
			p.ServeConn(ctx, c) // returns once QEMU's end, or the guest's bridge, has gone
			c.Close()
		} else if reached && (errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)) {
			return nil // QEMU listens for as long as it runs, so it has gone: the keys go with it
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(200 * time.Millisecond):
		}
	}
}

const logCap = 1 << 20

type cappedLog struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

// OpenLog appends to the file at path. A write that would take it past 1 MiB first drops the oldest half.
func OpenLog(path string) (io.WriteCloser, error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &cappedLog{path: path, f: f, size: fi.Size()}, nil
}

func (l *cappedLog) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size+int64(len(b)) > logCap {
		if err := l.halve(); err != nil {
			return 0, err
		}
	}
	n, err := l.f.Write(b)
	l.size += int64(n)
	return n, err
}

// halve keeps the newest half of the file, starting at a line.
func (l *cappedLog) halve() error {
	old, err := os.ReadFile(l.path)
	if err != nil {
		return err
	}
	keep := old[max(len(old)-logCap/2, 0):]
	if i := bytes.IndexByte(keep, '\n'); i >= 0 {
		keep = keep[i+1:]
	}
	if err := l.f.Truncate(0); err != nil {
		return err
	}
	n, err := l.f.Write(keep) // O_APPEND writes at the new end
	l.size = int64(n)
	return err
}

func (l *cappedLog) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.f.Close()
}
